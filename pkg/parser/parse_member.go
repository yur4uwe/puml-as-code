package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseFieldOrMethod(l *Line, d dialect.Dialect) (ast.Member, error) {
	start := l.Peek()
	vis := ast.VisibilityUnknown
	var mods []string
	var field, method, hasParen bool
	entry := make([]tokenizer.Token, 0, l.Remaining())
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

func (p *Parser) parseInlineMember() (ast.Statement, error) {
	targetRef := p.parseQualifiedName()
	im := &ast.InlineMember{
		Target: targetRef,
	}

	if _, ok := p.stream.TryConsumeType(tokenizer.COLON); !ok {
		nextTok := p.stream.PeekTokenAt(0)
		p.recordError(nextTok, im, "Expected ':' after entity identifier for inline member declaration")
		p.syncToLineOrBlockEnd()
		return im, nil
	}

	l := p.readLine()
	member, err := parseFieldOrMethod(&l, p.Dialect)
	if err != nil {
		p.ast.RecordError(err, l.Span, im)
		return im, nil
	}
	member.SetMetadata(l.Span, p.dumpTrivia(), p.dumpTrivia())
	im.Member = member

	return im, nil
}
