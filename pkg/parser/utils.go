package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
)

func (p *Parser) dumpTrivia() []ast.Comment {
	return dumpTrivia(p.stream)
}

// dumpTrivia drains collected comments in source order, retaining delimiters
// and spans. The caller decides which node and which side they belong to.
func dumpTrivia(ts *stream.TokenStream) []ast.Comment {
	toks := ts.DumpCollectedTrivia()
	if len(toks) == 0 {
		return nil
	}
	comments := make([]ast.Comment, len(toks))
	for i, tok := range toks {
		comments[i] = ast.Comment{
			Text: ts.SliceInput(tok.Span.Start.Offset, tok.Span.End.Offset),
			Span: tok.Span,
		}
	}
	return comments
}
