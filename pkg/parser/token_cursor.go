package parser

import (
	"strings"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

type tokenCursor interface {
	PeekAt(int) tokenizer.Token
	Emit() tokenizer.Token
}

func matchPackageSeparatorAt(c tokenCursor, separator string, prev tokenizer.Token, offset int) int {
	n := 0
	for separator != "" {
		tok := c.PeekAt(offset + n)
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
	part := c.PeekAt(offset + n)
	if part.Type != tokenizer.IDENTIFIER || !areAdjacent(c.PeekAt(offset+n-1), part) {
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

func parseTargetRef(c tokenCursor, separator string) (ast.TargetRef, error) {
	ref := parseQualifiedName(c, separator)
	if c.PeekAt(0).Type == tokenizer.COLON && c.PeekAt(1).Type == tokenizer.COLON {
		c.Emit()
		c.Emit()
		tok := c.PeekAt(0)
		if tok.Type != tokenizer.IDENTIFIER && tok.Type != tokenizer.STRING {
			return ast.TargetRef{}, NewParserError(tok, "Expected member identifier or string after '::'")
		}
		ref.Member = &ast.MemberRef{Name: ast.IdentFromToken(c.Emit())}
		if tok.Type == tokenizer.STRING {
			return ref, nil
		}
	}
	if c.PeekAt(0).Type != tokenizer.LPAREN {
		return ref, nil
	}
	if ref.Member == nil {
		// With :: as the package separator the method was parsed as the last name.
		ref.Member = &ast.MemberRef{Name: ref.Name}
		if n := len(ref.PackagePath); n > 0 {
			ref.Name = ref.PackagePath[n-1]
			ref.PackagePath = ref.PackagePath[:n-1]
		}
	}
	for {
		tok := c.PeekAt(0)
		switch tok.Type {
		case tokenizer.NEWLINE, tokenizer.EOL, tokenizer.EOF:
			return ast.TargetRef{}, NewParserError(tok, "Expected ')' closing method signature in target ref")
		}
		ref.Member.Signature = append(ref.Member.Signature, c.Emit())
		if tok.Type == tokenizer.RPAREN {
			return ref, nil
		}
	}
}
