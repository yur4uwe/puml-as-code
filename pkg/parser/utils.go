package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
)

func (p *Parser) dumpTrivia() []ast.Comment {
	toks := p.stream.DumpCollectedTrivia()
	if len(toks) == 0 {
		return nil
	}
	comments := make([]ast.Comment, len(toks))
	for i, tok := range toks {
		comments[i] = ast.Comment{
			Text: p.stream.SliceInput(tok.Span.Start.Offset, tok.Span.End.Offset),
			Span: tok.Span,
		}
	}
	return comments
}
