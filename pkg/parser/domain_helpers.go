package parser

import (
	"errors"
	"fmt"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func tryParseStereotype(c tokenCursor) (*ast.Stereotype, error) {
	if c.PeekAt(0).Type != tokenizer.LANGLE || c.PeekAt(1).Type != tokenizer.LANGLE {
		return nil, stream.ErrStartMarkerNotFound
	}
	first := c.Emit()
	c.Emit()
	var toks []tokenizer.Token
	for c.PeekAt(0).Type != tokenizer.RANGLE || c.PeekAt(1).Type != tokenizer.RANGLE {
		switch c.PeekAt(0).Type {
		case tokenizer.EOL, tokenizer.NEWLINE, tokenizer.EOF, tokenizer.LBRACE:
			return nil, stream.ErrUnexpectedEOF
		}
		toks = append(toks, c.Emit())
	}
	c.Emit()
	span := tokenizer.SpanEnclosing(first, c.Emit())

	stereo := &ast.Stereotype{
		Value:    ast.MergeTokensIntoIdent(toks...),
		FullSpan: span,
	}

	// Check for Spot Stereotype
	if len(toks) < 3 || toks[0].Type != tokenizer.LPAREN {
		return stereo, nil
	}

	openingParenTok := toks[0]
	var closingParenTok tokenizer.Token

	// We discard the opening and closing parentheses
	// to get the closest syntax to the raw identifier
	spotToks := make([]tokenizer.Token, 0, len(toks))
	nonSpotToks := make([]tokenizer.Token, 0, len(toks))
	inSpot := true
	for i := 1; i < len(toks); i++ {
		if toks[i].Type == tokenizer.RPAREN {
			closingParenTok = toks[i]
			inSpot = false
			continue
		}
		if inSpot {
			spotToks = append(spotToks, toks[i])
		} else {
			nonSpotToks = append(nonSpotToks, toks[i])
		}
	}

	// Must have encountered a closing ')' and at least one spot token
	if inSpot || len(spotToks) == 0 {
		return stereo, nil
	}

	newValue := ast.MergeTokensIntoIdent(nonSpotToks...)
	spotSpan := tokenizer.SourceSpan{
		Start: openingParenTok.Span.Start,
		End:   closingParenTok.Span.End,
	}

	spotRuneTok := spotToks[0]
	spotRunes := []rune(spotRuneTok.Literal)
	if spotRuneTok.Type != tokenizer.IDENTIFIER || len(spotRunes) != 1 {
		return stereo, nil
	}

	spotRune := spotRunes[0]

	if len(spotToks) == 1 {
		stereo.Value = newValue
		stereo.SpotSpan = spotSpan
		stereo.SpotRune = spotRune
		return stereo, nil
	}

	if spotToks[1].Type != tokenizer.COMMA {
		return stereo, nil
	}

	color, err := parseStereotypeSpotColor(spotToks[2:])
	if err != nil {
		return nil, WrapParserError(spotToks[2], err)
	}

	spotStereo := &ast.Stereotype{
		Value:     newValue,
		SpotRune:  rune(spotRune),
		SpotSpan:  spotSpan,
		SpotColor: color,
		FullSpan:  span,
	}

	return spotStereo, nil
}

func parseStereotypeSpotColor(toks []tokenizer.Token) (*ast.ColorRef, error) {
	if len(toks) == 0 {
		return nil, errors.New("expected color, received no tokens")
	}

	first := toks[0]
	switch first.Type {
	case tokenizer.IDENTIFIER, tokenizer.NUMBER:
		if len(toks) > 1 {
			return nil, fmt.Errorf("unexpected token after color: %s", toks[1].Literal)
		}
		return &ast.ColorRef{
			Literal:   first.Literal,
			ColorSpan: first.Span,
		}, nil
	case tokenizer.HASH:
		if len(toks) < 2 {
			return nil, errors.New("expected color after '#")
		} else if len(toks) > 2 {
			return nil, fmt.Errorf("unexpected token after color: %s", toks[2].Literal)
		}
		second := toks[1]
		if second.Type != tokenizer.IDENTIFIER && second.Type != tokenizer.NUMBER {
			return nil, fmt.Errorf("unexpected token after '#' for stereotype spot color: %s(%s)", second.Type, second.Literal)
		}
		fullSpan := tokenizer.SpanEnclosing(first, second)
		return &ast.ColorRef{
			Literal:   second.Literal,
			ColorSpan: fullSpan,
		}, nil
	default:
		return nil, fmt.Errorf("unexpected token in spot syntax: %s(%s)", first.Type, first.Literal)
	}
}

func parseColorExpr(c tokenCursor) (ast.ColorExpr, error) {
	tok := c.PeekAt(0)
	if tok.Type != tokenizer.IDENTIFIER && tok.Type != tokenizer.NUMBER {
		return nil, NewParserErrorf(tok, "unexpected token describing target color: %s(%s)", tok.Type, tok.Literal)
	}

	startCol := ast.FromToken(c.Emit())
	switch c.PeekAt(0).Type {
	case tokenizer.SLASH, tokenizer.BACKSLASH, tokenizer.PIPE, tokenizer.DASH:
	default:
		return startCol, nil
	}

	gradType := ast.FromTokType(c.Emit().Type)
	endTok := c.PeekAt(0)
	if endTok.Type != tokenizer.IDENTIFIER && endTok.Type != tokenizer.NUMBER {
		return nil, NewParserErrorf(endTok, "unexpected token describing target gradient end color: %s(%s)", endTok.Type, endTok.Literal)
	}

	return &ast.GradientColor{
		Start:     startCol,
		End:       ast.FromToken(c.Emit()),
		Direction: gradType,
	}, nil
}

func tryReadGeneric(l *stream.Line) (string, error) {
	if !l.AssertType(tokenizer.LANGLE) || l.PeekAt(1).Type == tokenizer.LANGLE {
		return "", stream.ErrStartMarkerNotFound
	}
	l.Emit()
	toks := l.ConsumeUntilType(tokenizer.RANGLE, tokenizer.LBRACE)
	if _, ok := l.TryConsumeType(tokenizer.RANGLE); !ok {
		return "", stream.ErrUnexpectedEOF
	}
	return l.SliceInputEnclosingTokens(toks...), nil
}

func tryReadModifier(l *stream.Line) (string, error) {
	if _, ok := l.TryConsumeType(tokenizer.LBRACE); !ok {
		return "", stream.ErrStartMarkerNotFound
	}
	toks := l.ConsumeUntilType(tokenizer.RBRACE)
	if _, ok := l.TryConsumeType(tokenizer.RBRACE); !ok {
		return "", stream.ErrUnexpectedEOF
	}
	return l.SliceInputEnclosingTokens(toks...), nil
}

func tryInterpretClassSeparator(l stream.Line) *ast.ClassSeparator {
	var sepChar rune
	sepTok := l.Peek()
	sepTokType := sepTok.Type
	switch sepTokType {
	case tokenizer.DASH:
		sepChar = '-'
	case tokenizer.DOT:
		sepChar = '.'
	case tokenizer.EQUALS:
		sepChar = '='
	case tokenizer.UNDERSCORE:
		sepChar = '_'
	default:
		return nil
	}

	toks := l.Tokens[l.Cursor:]
	if len(toks) < 2 {
		return nil
	}

	// Only matching pairs delimit the label. Surplus markers belong to it.
	// right is not len(toks)-1 because input slicing requires exclusive end
	left, right := 0, len(toks)
	for left < right && toks[left].Type == sepTokType && toks[right-1].Type == sepTokType {
		left++
		right--
	}
	if left >= right {
		return &ast.ClassSeparator{Type: sepChar, TypeCount: len(toks)}
	}
	if left < 2 {
		return nil
	}

	return &ast.ClassSeparator{
		Type:      sepChar,
		TypeCount: 2 * left,
		Label:     l.SliceInputEnclosingTokens(toks[left:right]...),
	}
}

func tryReadTags(c tokenCursor) ([]string, error) {
	var tags []string
	for c.PeekAt(0).Type == tokenizer.DOLLAR {
		dollarTok := c.Emit()
		if c.PeekAt(0).Type != tokenizer.IDENTIFIER {
			return nil, NewParserError(dollarTok, "expected identifier after '$' for tag")
		}
		tags = append(tags, c.Emit().Literal)
	}
	return tags, nil
}

type mark struct {
	start tokenizer.Token
}

func (p *Parser) mark(tok tokenizer.Token) mark {
	return mark{
		start: tok,
	}
}

func (p *Parser) span(m mark) tokenizer.SourceSpan {
	return tokenizer.SpanEnclosing(m.start, p.stream.LastSemanticToken())
}

func (p *Parser) spanTo(m mark, endTok tokenizer.Token) tokenizer.SourceSpan {
	return tokenizer.SpanEnclosing(m.start, endTok)
}
