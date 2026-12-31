package parser

import (
	"fmt"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func areAdjacent(prev, curr tokenizer.Token) bool {
	return prev.Span.End.Offset == curr.Span.Start.Offset
}

func isRelStartArrow(tok tokenizer.Token) bool {
	switch tok.Type {
	case tokenizer.IDENTIFIER:
		return tok.Literal == "o" || tok.Literal == "x"
	case tokenizer.DOT, tokenizer.DASH, tokenizer.LANGLE, tokenizer.RBRACE,
		tokenizer.LPAREN, tokenizer.ASTERISK, tokenizer.CARET, tokenizer.HASH,
		tokenizer.PLUS:
		return true
	default:
		return false
	}
}

// disambiguateIdent looks at stream to decide which statement is currently pending and dispatches accordingly
func disambiguateIdent(feed lineFeedWithTrivia, ctx parsingContext) (ast.Statement, error) {
	l := feed.PeekLine()
	prev := l.Peek()
	offset := 1
	var directions []tokenizer.Token
	for {
		n := matchQualifiedPartAt(&l, ctx.separator, prev, offset)
		if n == 0 {
			break
		}
		offset += n
		prev = l.PeekAt(offset - 1)
		switch prev.Literal {
		case "left", "right", "up", "down":
			directions = append(directions, prev)
		}
	}
	next := l.PeekAt(offset)
	if next.Type == tokenizer.COLON && l.PeekAt(offset+1).Type != tokenizer.COLON {
		im := parseInlineMember(feed.EmitLine(), ctx.separator, ctx.dialect, ctx.diagnostics)
		if im.Member != nil {
			im.Member.SetMetadata(im.Member.Span(), dumpTrivia(feed), nil)
		}
		return im, nil
	}
	// A qualified target without a single colon commits to relationship syntax.
	for _, dir := range directions {
		err := fmt.Errorf("%q has no effect on relationship", dir.Literal)
		ctx.diagnostics.RecordMessage(ast.SeverityInfo, err, dir.Span, nil)
	}
	if offset == 1 {
		switch next.Type {
		case tokenizer.LANGLE:
			if l.PeekAt(2).Type == tokenizer.LANGLE {
				return nil, nil // hide <<stereotype>>
			}
		case tokenizer.DOT:
			if l.PeekAt(2).Type == tokenizer.NUMBER {
				return nil, nil // scale .5
			}
		}
	}
	switch {
	case isRelStartArrow(next), next.Type == tokenizer.COLON:
		// The arrow or member reference commits to a relationship.
	case offset > 1:
		if next.Type != tokenizer.STRING {
			feed.EmitLine()
			return nil, NewParserError(next, "expected relationship arrow or ':' after qualified target")
		}
	case next.Type == tokenizer.STRING:
		// Distinguish multiplicity from a quoted declaration with generics,
		// a stereotype or a color.
		after := l.PeekAt(offset + 1)
		switch after.Type {
		case tokenizer.LANGLE:
			tok := l.PeekAt(offset + 2)
			switch tok.Type {
			case tokenizer.PIPE, tokenizer.DOT, tokenizer.DASH:
			case tokenizer.LANGLE, tokenizer.IDENTIFIER:
				return nil, nil
			default:
				feed.EmitLine()
				return nil, NewParserError(tok, "must be either relationship continuation or generic identifier")
			}
		case tokenizer.HASH:
			tok := l.PeekAt(offset + 2)
			if tok.Type != tokenizer.DASH && tok.Type != tokenizer.DOT {
				return nil, nil
			}
		default:
			if !isRelStartArrow(after) {
				return nil, nil
			}
		}
	default:
		return nil, nil
	}
	l = feed.EmitLine()
	return parseRelationship(&l, ctx.separator, ctx.diagnostics)
}
