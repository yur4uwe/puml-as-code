package parser

import (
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

// disambiguateIdent leaves the first token pending when delegating to keyword parsing.
func (p *Parser) disambiguateIdent() (ast.Statement, error) {
	prev := p.stream.PeekTokenAt(0)
	offset := 1
	var directions []tokenizer.Token
	for {
		n := matchQualifiedPartAt(p.stream, p.separator, prev, offset)
		if n == 0 {
			break
		}
		offset += n
		prev = p.stream.PeekTokenAt(offset - 1)
		switch prev.Literal {
		case "left", "right", "up", "down":
			directions = append(directions, prev)
		}
	}
	next := p.stream.PeekTokenAt(offset)
	if next.Type == tokenizer.COLON && p.stream.PeekTokenAt(offset+1).Type != tokenizer.COLON {
		im := parseInlineMember(p.readLine(), p.separator, p.Dialect, &p.ast.Diagnostics)
		if im.Member != nil {
			im.Member.SetMetadata(im.Member.Span(), p.dumpTrivia(), nil)
		}
		return im, nil
	}
	// A qualified target without a single colon commits to relationship syntax.
	for _, dir := range directions {
		p.recordWarningf(dir, nil, "%q has no effect on relationship", dir.Literal)
	}
	if offset == 1 {
		switch next.Type {
		case tokenizer.LANGLE:
			if p.stream.PeekTokenAt(2).Type == tokenizer.LANGLE {
				return nil, nil // hide <<stereotype>>
			}
		case tokenizer.DOT:
			if p.stream.PeekTokenAt(2).Type == tokenizer.NUMBER {
				return nil, nil // scale .5
			}
		}
	}
	switch {
	case isRelStartArrow(next), next.Type == tokenizer.COLON:
		return p.parseRelationship()
	case offset > 1:
		if next.Type != tokenizer.STRING {
			p.syncToLineOrBlockEnd()
			return nil, identError(prev, next, "expected relationship arrow or ':' after qualified target")
		}
		return p.parseRelationship()
	case next.Type == tokenizer.STRING:
		// Distinguish multiplicity from a quoted declaration with generics,
		// a stereotype or a color.
		after := p.stream.PeekTokenAt(offset + 1)
		switch after.Type {
		case tokenizer.LANGLE:
			tok := p.stream.PeekTokenAt(offset + 2)
			switch tok.Type {
			case tokenizer.PIPE, tokenizer.DOT, tokenizer.DASH:
				return p.parseRelationship()
			case tokenizer.LANGLE, tokenizer.IDENTIFIER:
				return nil, nil
			default:
				p.syncToLineOrBlockEnd()
				return nil, identError(after, tok, "must be either relationship continuation or generic identifier")
			}
		case tokenizer.HASH:
			tok := p.stream.PeekTokenAt(offset + 2)
			if tok.Type == tokenizer.DASH || tok.Type == tokenizer.DOT {
				return p.parseRelationship()
			}
		default:
			if isRelStartArrow(after) {
				return p.parseRelationship()
			}
		}
	}
	return nil, nil
}

// At line end, keep the detached line's diagnostic position before trailing trivia.
func identError(prev, next tokenizer.Token, message string) error {
	if next.Type == tokenizer.NEWLINE || next.Type == tokenizer.EOF {
		return NewParserErrorAt(tokenizer.SourceSpan{Start: prev.Span.End, End: prev.Span.End}, message)
	}
	return NewParserError(next, message)
}
