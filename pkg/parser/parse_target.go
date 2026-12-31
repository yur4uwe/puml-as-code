package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func matchPackageSeparatorAt(l *stream.Line, separator string, prev tokenizer.Token, offset int) int {
	n := 0
	for separator != "" {
		tok := l.PeekAt(offset + n)
		if tok.Type == tokenizer.EOL || tok.Type == tokenizer.EOF {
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
func matchQualifiedPartAt(l *stream.Line, separator string, prev tokenizer.Token, offset int) int {
	n := matchPackageSeparatorAt(l, separator, prev, offset)
	if n == 0 {
		return 0
	}
	part := l.PeekAt(offset + n)
	if part.Type != tokenizer.IDENTIFIER || !areAdjacent(l.PeekAt(offset+n-1), part) {
		return 0
	}
	return n + 1
}

func parseQualifiedName(l *stream.Line, separator string) ast.TargetRef {
	var ref ast.TargetRef
	prev := l.Emit()
	for {
		n := matchQualifiedPartAt(l, separator, prev, 0)
		if n == 0 {
			break
		}
		ref.PackagePath = append(ref.PackagePath, ast.IdentFromToken(prev))
		for range n {
			prev = l.Emit()
		}
	}
	ref.Name = ast.IdentFromToken(prev)
	return ref
}

func parseTargetRef(l *stream.Line, separator string) (ast.TargetRef, error) {
	ref := parseQualifiedName(l, separator)
	if l.AssertType(tokenizer.COLON) && l.PeekAt(1).Type == tokenizer.COLON {
		l.Emit()
		l.Emit()
		tok := l.Peek()
		if tok.Type != tokenizer.IDENTIFIER && tok.Type != tokenizer.STRING {
			return ast.TargetRef{}, NewParserError(tok, "Expected member identifier or string after '::'")
		}
		ref.Member = &ast.MemberRef{Name: ast.IdentFromToken(l.Emit())}
		if tok.Type == tokenizer.STRING {
			return ref, nil
		}
	}
	if !l.AssertType(tokenizer.LPAREN) {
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
	for !l.AssertEnd() {
		tok := l.Emit()
		ref.Member.Signature = append(ref.Member.Signature, tok)
		if tok.Type == tokenizer.RPAREN {
			return ref, nil
		}
	}
	return ast.TargetRef{}, NewParserError(l.Peek(), "Expected ')' closing method signature in target ref")
}
