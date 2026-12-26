package parser

import (
	"fmt"
	"slices"
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func (p *Parser) isStartMarker() bool {
	if !p.stream.AssertType(tokenizer.AT) {
		return false
	}
	tok := p.stream.PeekAt(1)
	if tok.Type != tokenizer.IDENTIFIER {
		return false
	}
	return strings.HasPrefix(tok.Literal, "start")
}

func isEndMarker(ts *stream.TokenStream) bool {
	return isEndMarkerAt(ts, 0)
}

func isEndMarkerAt(ts *stream.TokenStream, i int) bool {
	if ts.PeekAt(i).Type != tokenizer.AT {
		return false
	}
	tok := ts.PeekAt(i + 1)
	if tok.Type != tokenizer.IDENTIFIER {
		return false
	}
	return strings.HasPrefix(tok.Literal, "end")
}

var possibleBounds = []string{
	"uml",
	"gantt",
	"mindmap",
	"def",
}

// readStartBound reads the starting diagram bound (@startuml(id=...){<options>})
func readStartBound(l *Line) (*ast.DiagramBound, error) {
	if _, ok := l.TryConsumeType(tokenizer.AT); !ok {
		return nil, fmt.Errorf("expected @ at diagram bounds start, got %s", l.Peek().Type)
	}

	tok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		return nil, fmt.Errorf("expected identifier at diagram bounds, got %s", l.Peek().Type)
	}
	bndLit := tok.Literal
	if !strings.HasPrefix(bndLit, "start") {
		return nil, fmt.Errorf("invalid bounding marker for diagram, expected something that starts with 'start'")
	}

	diag := &ast.DiagramBound{
		IsStart: true,
	}

	// It must find it
	typ, _ := strings.CutPrefix(bndLit, "start")
	if !slices.Contains(possibleBounds, typ) {
		return nil, fmt.Errorf("invalid starting marker for diagram, expected one of %s, got %s", possibleBounds, typ)
	}
	diag.Type = typ

	if !l.AssertType(tokenizer.LPAREN) && !l.AssertType(tokenizer.LBRACE) {
		diag.TrailingName = l.StringifyRemaining()
		diag.SetMetadata(l.Span, nil, l.Trailing)
		return diag, nil
	}

	readKvp := func(blockOpener, blockTerminator tokenizer.TokenType) (ast.BoundOption, error) {
		keyTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return ast.BoundOption{}, fmt.Errorf("expected a key")
		}
		if _, ok := l.TryConsumeType(tokenizer.EQUALS); !ok {
			return ast.BoundOption{}, fmt.Errorf("expected = after key")
		}
		opt := ast.BoundOption{
			Key: keyTok.Literal,
		}

		toks := []tokenizer.Token{}
		depth := 0
	collectorLoop:
		for {
			switch l.Peek().Type {
			case blockOpener:
				depth++
			case blockTerminator:
				if depth == 0 {
					break collectorLoop
				}
				depth--
			case tokenizer.COMMA:
				if depth == 0 {
					break collectorLoop
				}
			case tokenizer.EOF, tokenizer.NEWLINE:
				// prevent infinite loops on unclosed input
				break collectorLoop
			}
			toks = append(toks, l.Emit())
		}
		opt.Value = l.SliceInputEnclosingTokens(toks...)
		return opt, nil
	}

	if _, consumed := l.TryConsumeType(tokenizer.LPAREN); consumed {
		seenParams := make(map[string]bool)
		for !l.AssertAnyType(tokenizer.RPAREN, tokenizer.EOF, tokenizer.NEWLINE) {
			param, err := readKvp(tokenizer.LPAREN, tokenizer.RPAREN)
			if err != nil {
				return nil, err
			}
			if seenParams[param.Key] {
				return nil, fmt.Errorf("duplicate key in diagram bounds: %s", param.Key)
			}
			seenParams[param.Key] = true
			if param.Key == "id" {
				diag.ID = param.Value
			}
			diag.Params = append(diag.Params, param)

			if _, ok := l.TryConsumeType(tokenizer.COMMA); !ok {
				break
			}
		}
		if _, ok := l.TryConsumeType(tokenizer.RPAREN); !ok {
			return nil, fmt.Errorf("expected closing parenthesis in diagram bounds")
		}
	}

	if !l.AssertType(tokenizer.LBRACE) {
		diag.TrailingName = l.StringifyRemaining()
		diag.SetMetadata(l.Span, nil, l.Trailing)
		return diag, nil
	}

	if _, consumed := l.TryConsumeType(tokenizer.LBRACE); consumed {
		tokens := l.ConsumeUntilType(tokenizer.EOF, tokenizer.NEWLINE, tokenizer.COMMA, tokenizer.RBRACE)
		if l.AssertAnyType(tokenizer.EOF, tokenizer.NEWLINE) {
			return nil, fmt.Errorf("unexpected EOF or newline")
		}
		tools := &ast.BoundToolOptions{
			File: l.SliceInputEnclosingTokens(tokens...),
		}

		if l.PeekAt(2).Type != tokenizer.EQUALS {
			l.TryConsumeType(tokenizer.COMMA)
			captionTokens := l.ConsumeUntilType(tokenizer.EOF, tokenizer.NEWLINE, tokenizer.COMMA, tokenizer.RBRACE)
			if l.AssertAnyType(tokenizer.EOF, tokenizer.NEWLINE) {
				return nil, fmt.Errorf("unexpected EOF or newline")
			}
			tools.Caption = l.SliceInputEnclosingTokens(captionTokens...)
		}

		seenOpts := make(map[string]bool)
		for l.AssertType(tokenizer.COMMA) {
			l.TryConsumeType(tokenizer.COMMA)
			opt, err := readKvp(tokenizer.LBRACE, tokenizer.RBRACE)
			if err != nil {
				return nil, err
			}
			if seenOpts[opt.Key] {
				return nil, fmt.Errorf("duplicate key in diagram bounds: %s", opt.Key)
			}
			seenOpts[opt.Key] = true
			tools.Options = append(tools.Options, opt)
		}

		if _, ok := l.TryConsumeType(tokenizer.RBRACE); !ok {
			return nil, fmt.Errorf("expected } at end of diagram bounds options")
		}
		diag.Tools = tools
	}

	if l.AssertType(tokenizer.LPAREN) {
		return nil, fmt.Errorf("possibly incorrect order of tools and id")
	}

	if !l.AssertType(tokenizer.EOL) {
		return nil, fmt.Errorf("expected newline after diagram bounds, got: %s", l.Peek().Type)
	}

	diag.SetMetadata(l.Span, nil, l.Trailing)
	return diag, nil
}

func readEndBounds(l *Line) (*ast.DiagramBound, error) {
	if _, ok := l.TryConsumeType(tokenizer.AT); !ok {
		return nil, fmt.Errorf("expected @ at diagram bounds start, got %s", l.Peek().Type)
	}

	bnd := &ast.DiagramBound{
		IsStart: false,
	}

	identTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		tok := l.Peek()
		return nil, NewParserErrorf(tok, "expected identifier at diagram bounds, got %s", tok.Type)
	}

	t, ok := strings.CutPrefix(identTok.Literal, "end")
	if !ok || t == "" {
		return nil, NewParserErrorf(identTok, "invalid ending marker for diagram, expected something that starts with 'end...', got %s", identTok.Literal)
	}

	bnd.Type = t
	return bnd, nil
}
