package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func (p *Parser) routeEntityMember(tok tokenizer.Token) ast.Member {
	leadingTrivia := p.dumpTrivia()

	memberMark := p.mark(tok)
	member, err := p.parseEntityMember()
	if err == nil {
		if member == nil {
			return nil
		}
		p.stream.EmitCommentToks()
		member.SetMetadata(p.span(memberMark), leadingTrivia, p.dumpTrivia())
		return member
	}

	span := p.span(memberMark)

	diagst := &ast.Diagnostic{
		ID:      len(p.ast.Diagnostics),
		Message: err.Error(),
		Span:    span,
		Err:     err,
	}

	p.stream.EmitCommentToks()
	badMember := &ast.BadMember{
		Diagnostic: diagst,
		BaseNode: ast.BaseNode{
			NodeSpan:       span,
			LeadingTrivia:  leadingTrivia,
			TrailingTrivia: p.dumpTrivia(),
		},
	}

	diagst.Node = badMember
	p.ast.RecordDiagnostic(diagst)
	return badMember
}

func (p *Parser) parseEntityMember() (member ast.Member, err error) {
	defer p.syncOnError(&err)
	if sep, err := p.tryReadClassSeparator(); err != stream.ErrStartMarkerNotFound {
		return sep, err
	}
	tok := p.stream.PeekTokenAt(0)
	switch tok.Type {
	case tokenizer.DASH, tokenizer.TILDE, tokenizer.HASH, tokenizer.PLUS, tokenizer.IDENTIFIER, tokenizer.LBRACE:
		return p.parseFieldOrMethod()
	default:
		return nil, NewParserError(tok, "Unexpected token in entity body")
	}
}

func (p *Parser) parseFieldOrMethod() (ast.Member, error) {
	entryTok := p.stream.PeekTokenAt(0)
	vis := ast.VisibilityUnknown
	canEncounterVisibility := true
	mustBeField := false
	mustBeMethod := false
	containsLParen := false
	var mods []string = nil

	entry := make([]tokenizer.Token, 0, 10)

outer:
	for {
		mod, err := p.tryReadModifier()
		if err == nil {
			switch mod {
			case "method":
				mustBeMethod = true
			case "field":
				mustBeField = true
			}
			mods = append(mods, mod)
			continue
		} else if err != stream.ErrStartMarkerNotFound {
			return nil, err
		}

		if p.atStatementEnd() {
			break outer
		}

		tok := p.stream.Emit()
		switch tok.Type {
		case tokenizer.HASH, tokenizer.PLUS, tokenizer.DASH, tokenizer.TILDE:
			if canEncounterVisibility {
				vis = mapTokenToVisibility(tok.Type)
				canEncounterVisibility = false
				continue
			}
			entry = append(entry, tok)
		case tokenizer.LPAREN:
			containsLParen = true
			fallthrough
		default:
			entry = append(entry, tok)
		}
	}

	if mustBeField && mustBeMethod {
		return nil, NewParserError(entryTok, "Cannot be field and method at the same time")
	}

	isMethod := mustBeMethod || (!mustBeField && containsLParen)

	if isMethod {
		method, err := p.Dialect.ParseMethod(entry)
		if err != nil {
			return nil, err
		}
		return &ast.MethodDeclaration{
			Visibility: vis,
			Modifiers:  mods,
			Method:     method,
		}, nil
	} else {
		field, err := p.Dialect.ParseField(entry)
		if err != nil {
			return nil, err
		}
		return &ast.FieldDeclaration{
			Visibility: vis,
			Modifiers:  mods,
			Field:      field,
		}, nil
	}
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

	entryTok := p.stream.PeekTokenAt(0)
	memberMark := p.mark(entryTok)
	member, err := p.parseFieldOrMethod()
	if err != nil {
		p.ast.RecordError(
			err, p.span(memberMark), im,
		)
		p.syncToLineOrBlockEnd()
		return im, nil
	}
	p.stream.EmitCommentToks()
	member.SetMetadata(p.span(memberMark), p.dumpTrivia(), p.dumpTrivia())
	im.Member = member

	return im, nil
}
