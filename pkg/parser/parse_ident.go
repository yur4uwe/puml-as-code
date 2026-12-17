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
	next := p.stream.PeekTokenAt(offset)
	for areAdjacent(prev, next) {
		count, ok := p.stream.MatchPackageSeparatorAt(offset)
		if !ok {
			break
		}
		part := p.stream.PeekTokenAt(offset + count)
		if part.Type != tokenizer.IDENTIFIER || !areAdjacent(p.stream.PeekTokenAt(offset+count-1), part) {
			break
		}
		switch part.Literal {
		case "left", "right", "up", "down":
			p.recordWarningf(part, nil, "%q has no effect on relationship", part.Literal)
		}
		offset += count + 1
		prev, next = part, p.stream.PeekTokenAt(offset)
	}

	switch {
	case isRelStartArrow(next):
		return p.parseRelationship(p.stream.Emit())
	case next.Type == tokenizer.COLON:
		if p.stream.PeekTokenAt(offset+1).Type == tokenizer.COLON {
			return p.parseRelationship(p.stream.Emit())
		}
		return p.parseInlineMember(p.stream.Emit())
	case offset > 1:
		if next.Type != tokenizer.STRING {
			return nil, identError(prev, next, "expected relationship arrow or ':' after qualified target")
		}
		return p.parseRelationship(p.stream.Emit())
	case next.Type == tokenizer.STRING:
		// Distinguish multiplicity from a quoted declaration with generics,
		// a stereotype or a color.
		after := p.stream.PeekTokenAt(offset + 1)
		switch after.Type {
		case tokenizer.LANGLE:
			tok := p.stream.PeekTokenAt(offset + 2)
			switch tok.Type {
			case tokenizer.PIPE, tokenizer.DOT, tokenizer.DASH:
				return p.parseRelationship(p.stream.Emit())
			case tokenizer.LANGLE, tokenizer.IDENTIFIER:
				return nil, nil
			default:
				return nil, identError(after, tok, "must be either relationship continuation or generic identifier")
			}
		case tokenizer.HASH:
			tok := p.stream.PeekTokenAt(offset + 2)
			if tok.Type == tokenizer.DASH || tok.Type == tokenizer.DOT {
				return p.parseRelationship(p.stream.Emit())
			}
		default:
			if isRelStartArrow(after) {
				return p.parseRelationship(p.stream.Emit())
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
