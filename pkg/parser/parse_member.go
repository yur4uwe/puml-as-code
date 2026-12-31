package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseFieldOrMethod(l *stream.Line, d dialect.Dialect) (ast.Member, error) {
	start := l.Peek()
	vis := ast.VisibilityUnknown
	var mods []string
	var field, method, hasParen bool
	entry := make([]tokenizer.Token, 0, len(l.Tokens)-l.Cursor)
	for !l.AssertEnd() {
		if l.AssertType(tokenizer.RBRACE) {
			return nil, NewParserError(l.Peek(), "closing brace must start a new line")
		}
		mod, err := tryReadModifier(l)
		if err == nil {
			mods = append(mods, mod)
			field = field || mod == "field"
			method = method || mod == "method"
			continue
		}
		if err != stream.ErrStartMarkerNotFound {
			return nil, err
		}
		tok := l.Emit()
		if vis == ast.VisibilityUnknown {
			vis = mapTokenToVisibility(tok.Type)
			if vis != ast.VisibilityUnknown {
				continue
			}
		}
		hasParen = hasParen || tok.Type == tokenizer.LPAREN
		entry = append(entry, tok)
	}

	if field && method {
		return nil, NewParserError(start, "Cannot be field and method at the same time")
	}
	if method || (!field && hasParen) {
		m, err := d.ParseMethod(entry)
		if err != nil {
			return nil, err
		}
		return &ast.MethodDeclaration{Visibility: vis, Modifiers: mods, Method: m}, nil
	}
	f, err := d.ParseField(entry)
	if err != nil {
		return nil, err
	}
	return &ast.FieldDeclaration{Visibility: vis, Modifiers: mods, Field: f}, nil
}

func parseInlineMember(l stream.Line, separator string, d dialect.Dialect, diagnostics *ast.DiagnosticList) *ast.InlineMember {
	im := &ast.InlineMember{Target: parseQualifiedName(&l, separator)}
	if _, ok := l.TryConsumeType(tokenizer.COLON); !ok {
		next := l.Peek()
		diagnostics.RecordError(NewParserError(next, "Expected ':' after entity identifier for inline member declaration"), next.Span, im)
		return im
	}

	span := tokenizer.SourceSpan{Start: l.Peek().Span.Start, End: l.Tokens[len(l.Tokens)-1].EndPos()}
	member, err := parseFieldOrMethod(&l, d)
	if err != nil {
		diagnostics.RecordError(err, span, im)
		return im
	}
	member.SetMetadata(span, nil, nil)
	im.Member = member
	return im
}
