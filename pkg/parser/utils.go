package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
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

func (p *Parser) tryParseColor() string {
	if !p.stream.AssertType(tokenizer.HASH) {
		return ""
	}
	tokens := p.stream.ConsumeUntilType(tokenizer.NEWLINE, tokenizer.COLON, tokenizer.LBRACE)
	return p.stream.SliceInputEnclosingTokens(tokens...)
}

type tokenCursor interface {
	PeekTokenAt(int) tokenizer.Token
	Emit() tokenizer.Token
}

func matchPackageSeparatorAt(c tokenCursor, separator string, prev tokenizer.Token, offset int) int {
	n := 0
	for separator != "" {
		tok := c.PeekTokenAt(offset + n)
		switch tok.Type {
		case tokenizer.EOF, tokenizer.NEWLINE, tokenizer.EOL:
			return 0
		}
		if !areAdjacent(prev, tok) || !strings.HasPrefix(separator, tok.Literal) {
			return 0
		}
		separator = separator[len(tok.Literal):]
		prev = tok
		n++
	}
	return n
}

// matchQualifiedPartAt counts the separator and following identifier in semantic tokens.
func matchQualifiedPartAt(c tokenCursor, separator string, prev tokenizer.Token, offset int) int {
	n := matchPackageSeparatorAt(c, separator, prev, offset)
	if n == 0 {
		return 0
	}
	part := c.PeekTokenAt(offset + n)
	if part.Type != tokenizer.IDENTIFIER || !areAdjacent(c.PeekTokenAt(offset+n-1), part) {
		return 0
	}
	return n + 1
}

func parseQualifiedName(c tokenCursor, separator string) ast.TargetRef {
	var ref ast.TargetRef
	prev := c.Emit()
	for {
		n := matchQualifiedPartAt(c, separator, prev, 0)
		if n == 0 {
			break
		}
		ref.PackagePath = append(ref.PackagePath, ast.IdentFromToken(prev))
		for range n {
			prev = c.Emit()
		}
	}
	ref.Name = ast.IdentFromToken(prev)
	return ref
}

func (p *Parser) parseTargetRef() (ast.TargetRef, error) {
	// If encountering a () we in the case where package separator is '::' and encountered method reference
	ref := parseQualifiedName(p.stream, p.separator)

	if p.stream.AssertType(tokenizer.LPAREN) {
		lparenTok := p.stream.Emit() // consume (
		memberRef := &ast.MemberRef{
			Name: ref.Name,
		}
		paramToks := p.stream.ConsumeUntilType(tokenizer.RPAREN, tokenizer.NEWLINE)
		rparenTok, ok := p.stream.TryConsumeType(tokenizer.RPAREN)
		if !ok {
			return ref, NewParserError(p.stream.PeekTokenAt(0), "Expected ')' closing method signature in target ref")
		}
		sig := make([]tokenizer.Token, 0, len(paramToks)+2)
		sig = append(sig, lparenTok)
		sig = append(sig, paramToks...)
		sig = append(sig, rparenTok)
		memberRef.Signature = sig
		if len(ref.PackagePath) > 0 {
			ref.Name = ref.PackagePath[len(ref.PackagePath)-1]
			ref.PackagePath = ref.PackagePath[:len(ref.PackagePath)-1]
		}
		ref.Member = memberRef
	}

	if p.stream.AssertTypeSeq(tokenizer.COLON, tokenizer.COLON) {
		p.stream.Emit() // consume first :
		p.stream.Emit() // consume second :

		if !p.stream.AssertAnyType(tokenizer.STRING, tokenizer.IDENTIFIER) {
			return ref, NewParserError(p.stream.PeekTokenAt(0), "Expected member identifier or string after '::'")
		}
		tok := p.stream.Emit()
		memberRef := &ast.MemberRef{Name: ast.IdentFromToken(tok)}
		if tok.Type == tokenizer.IDENTIFIER {
			if lparenTok, ok := p.stream.TryConsumeType(tokenizer.LPAREN); ok {
				paramToks := p.stream.ConsumeUntilType(tokenizer.RPAREN, tokenizer.NEWLINE)
				rparenTok, ok := p.stream.TryConsumeType(tokenizer.RPAREN)
				if !ok {
					return ref, NewParserError(p.stream.PeekTokenAt(0), "Expected ')' closing method signature in target ref")
				}
				sig := make([]tokenizer.Token, 0, len(paramToks)+2)
				sig = append(sig, lparenTok)
				sig = append(sig, paramToks...)
				sig = append(sig, rparenTok)
				memberRef.Signature = sig
			}
		}
		ref.Member = memberRef
	}

	return ref, nil
}
