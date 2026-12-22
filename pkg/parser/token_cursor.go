package parser

import (
	"strings"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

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
