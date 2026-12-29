package parser

import (
	"errors"
	"fmt"
	"log"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func (p *Parser) parseEntityStyle() (*ast.EntityStyle, tokenizer.SourceSpan, error) {
	p.stream.Emit() // #
	entStyle := &ast.EntityStyle{}

	tokenAfterHash := p.stream.PeekAt(0)
	if tokenAfterHash.Type != tokenizer.IDENTIFIER && tokenAfterHash.Type != tokenizer.NUMBER {
		goto trailingLine
	}

	// First item: bare background color without a target
	switch tokenAfterHash.Literal {
	case "back", "header", "line", "text":
	default:
		bg, err := parseColorExpr(p.stream)
		if err != nil {
			return entStyle, p.stream.LastSemanticToken().Span, err
		}
		entStyle.Background = bg
		if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); !ok {
			goto trailingLine
		}
	}

	// Remaining items: strictly target:color pairs
	for {
		tok, ok := p.stream.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return entStyle, tok.Span, fmt.Errorf("unexpected token describing entity colorable target: %s(%s)", tok.Type, tok.Literal)
		}

		targetKind := ""
		switch tok.Literal {
		case "line":
			targetKind = tok.Literal
			if _, ok = p.stream.TryConsumeType(tokenizer.DOT); !ok {
				break // no dot — fall through to colon:color
			}

			lineStyleTok, ok := p.stream.TryConsumeType(tokenizer.IDENTIFIER)
			if !ok {
				return entStyle, lineStyleTok.Span, fmt.Errorf("unexpected token describing line style: %s(%s)", lineStyleTok.Type, lineStyleTok.Literal)
			}

			ls, err := ast.LineStyleString(lineStyleTok.Literal)
			if err != nil {
				return entStyle, lineStyleTok.Span, err
			}
			entStyle.LineStyle = ls

			if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); ok {
				continue
			}
			// no semicolon — fall through to parse optional :color
		case "back", "header", "text":
			targetKind = tok.Literal
		default:
			return entStyle, tok.Span, fmt.Errorf("unexpected value for color target specifier: %s", tok.Literal)
		}

		if _, ok := p.stream.TryConsumeType(tokenizer.COLON); !ok {
			peekTok := p.stream.PeekAt(0)
			return entStyle, peekTok.Span, errors.New("missing colon after specified color target")
		}

		expr, err := parseColorExpr(p.stream)
		if err != nil {
			return entStyle, p.stream.LastSemanticToken().Span, err
		}

		switch targetKind {
		case "header":
			entStyle.Header = expr
		case "text":
			entStyle.TextColor = expr
		case "line":
			entStyle.LineColor = expr
		case "back":
			entStyle.Background = expr
		}

		if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); !ok {
			break
		}
	}

trailingLine:
	// Trailing ##[lineStyle]lineColor after #color or composite styles
	if p.stream.AssertTypeSeq(tokenizer.HASH, tokenizer.HASH) {
		p.stream.Emit() // consume first #
	}

	if _, ok := p.stream.TryConsumeType(tokenizer.HASH); ok {
		if _, ok := p.stream.TryConsumeType(tokenizer.LBRACKET); ok {
			lineStyleTok, ok := p.stream.TryConsumeType(tokenizer.IDENTIFIER)
			if !ok {
				return entStyle, lineStyleTok.Span, fmt.Errorf("unexpected token describing line style: %s(%s)", lineStyleTok.Type, lineStyleTok.Literal)
			}

			ls, err := ast.LineStyleString(lineStyleTok.Literal)
			if err != nil {
				return entStyle, lineStyleTok.Span, err
			}
			entStyle.LineStyle = ls

			if _, ok := p.stream.TryConsumeType(tokenizer.RBRACKET); !ok {
				peekTok := p.stream.PeekAt(0)
				return entStyle, peekTok.Span, fmt.Errorf("unexpected token in line style syntax: %s(%s)", peekTok.Type, peekTok.Literal)
			}
		}

		lineColorTok := p.stream.PeekAt(0)
		if lineColorTok.Type != tokenizer.IDENTIFIER && lineColorTok.Type != tokenizer.NUMBER {
			return entStyle, lineColorTok.Span, fmt.Errorf("unexpected token describing line color: %s(%s)", lineColorTok.Type, lineColorTok.Literal)
		}

		entStyle.LineColor = ast.FromToken(p.stream.Emit())
		return entStyle, tokenizer.SourceSpan{}, nil
	}

	switch tokenAfterHash.Type {
	case tokenizer.IDENTIFIER, tokenizer.NUMBER, tokenizer.HASH:
	default:
		return entStyle, tokenAfterHash.Span, fmt.Errorf("unexpected token in style declaration: %s(%s)", tokenAfterHash.Type, tokenAfterHash.Literal)
	}

	return entStyle, tokenizer.SourceSpan{}, nil
}

func (p *Parser) setAliasAndName(ent *ast.Entity) error {
	nameOrAlias := p.stream.PeekAt(0)
	switch nameOrAlias.Type {
	case tokenizer.STRING:
		if !ent.Alias.IsZero() {
			return NewParserError(nameOrAlias, "entity alias already set")
		}
		ent.Alias = ast.IdentFromToken(p.stream.Emit())
		return nil
	case tokenizer.IDENTIFIER:
		if !ent.Identifier.Name.IsZero() {
			return NewParserError(nameOrAlias, "entity name already set")
		}
		targetRef, err := parseTargetRef(p.stream, p.separator)
		if err != nil {
			return err
		}
		if targetRef.Member != nil {
			return NewParserErrorAtIdent(targetRef.Name, "entity name contains unexpected member")
		}
		ent.Identifier = targetRef
		return nil
	default:
		return NewParserError(nameOrAlias, "expected token for entity identifier or alias")
	}
}

func (p *Parser) parseEntityHeader(ent *ast.Entity) error {
	// Unexpectedly, class and other entity definitions have very strict syntax:
	// class <entity name> as <entity alias> <generics> <stereotype> <styles> <body>

	if err := p.setAliasAndName(ent); err != nil {
		return err
	}

	if _, hasAlias := p.stream.TryConsumeKW(keyword.Alias); hasAlias {
		if err := p.setAliasAndName(ent); err != nil {
			return err
		}
	}

	if ent.Identifier.Name.IsZero() {
		// If no identifier is set, use the alias
		ent.Identifier = ast.TargetRef{Name: ent.Alias}
		ent.Alias = ast.Ident{}
	}

	if !p.stream.AssertTypeSeq(tokenizer.LANGLE, tokenizer.LANGLE) {
		gen, _, err := p.tryReadGeneric()
		if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
			return err
		}
		ent.Generic = gen
	}

	preTags, _, err := p.tryReadTags()
	if err != nil {
		return err
	}

	stereo, _, err := p.tryParseStereotype()
	if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
		return err
	}
	ent.Stereotype = stereo

	postTags, _, err := p.tryReadTags()
	if err != nil {
		return err
	}

	if len(preTags) > 0 {
		if len(postTags) > 0 {
			log.Printf("warning: tags %v after stereotype on entity %q are ignored in favor of pre-stereotype tags %v\n", postTags, ent.Identifier.EntityName(), preTags)
		}
		ent.Tags = preTags
	} else if len(postTags) > 0 {
		ent.Tags = postTags
	}

	if p.stream.AssertType(tokenizer.HASH) {
		mark := p.mark(p.stream.PeekAt(0))
		style, _, err := p.parseEntityStyle()
		if err != nil {
			return err
		}
		style.Span = p.span(mark)
		ent.Style = style
	}

	return nil
}

func (p *Parser) parseEntity() (*ast.Entity, error) {
	vis := mapTokenToVisibility(p.stream.PeekAt(0).Type)
	if vis != ast.VisibilityUnknown {
		p.stream.Emit()
	}
	ent := &ast.Entity{Kind: p.mapTokenToEntityKind(p.stream.Emit()), Visibility: vis}
	if err := p.parseEntityHeader(ent); err != nil {
		syncToLineOrBlockEnd(p.stream)
		return nil, err
	}
	lbraceTok, ok := p.stream.TryConsumeType(tokenizer.LBRACE)
	if !ok {
		if err := consumeStatementEnd(p.stream); err != nil {
			return nil, err
		}
		return ent, nil
	}

	ent.LBrace = lbraceTok.Span.Start

	p.stream.EmitCommentToks()
	ent.TrailingTrivia = p.dumpTrivia()
	if !p.stream.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF, tokenizer.RBRACE) {
		p.recordError(p.stream.PeekAt(0), ent, "entity members must start on a new line")
	}

	unclosedBlockErr := ast.NewUnclosedBlockError("class", "}")

	// We are inside a body
	for {
		p.skipBlankLines()

		if p.stream.AssertType(tokenizer.EOF) || isEndMarker(p.stream) {
			// place unclosed block diagnostic on the opener of the block
			p.ast.RecordError(unclosedBlockErr, lbraceTok.Span, ent)
			if first := firstTrailingBadMember(ent.Members); first != nil {
				p.ast.RecordDiagnostic(&ast.Diagnostic{
					Severity: ast.SeverityHint,
					Span:     first.Span(),
					Message:  "did you mean to close the block before this line?",
					Node:     first,
				})
			}
			break
		} else if p.stream.AssertType(tokenizer.RBRACE) {
			break
		}

		leading := p.dumpTrivia()
		l, _ := p.stream.EmitLine()
		span, _ := tokenizer.TokenSliceSpan(l.Tokens)
		var member ast.Member
		if sep := tryInterpretClassSeparator(l); sep != nil {
			member = sep
		} else {
			var err error
			member, err = parseFieldOrMethod(&l, p.Dialect)
			if err != nil {
				bad := &ast.BadMember{}
				bad.Diagnostic = p.ast.RecordError(err, span, bad)
				member = bad
			}
		}
		member.SetMetadata(span, leading, p.dumpTrivia())
		ent.Members = append(ent.Members, member)
		// Recover at a misplaced closing brace already consumed by EmitLine.
		if l.AssertType(tokenizer.RBRACE) {
			ent.RBrace = l.Emit().Span.Start
			if !l.AssertEnd() {
				return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
			}
			return ent, nil
		}
	}

	rbraceTok, ok := p.stream.TryConsumeType(tokenizer.RBRACE)
	if !ok {
		return ent, nil
	}
	ent.RBrace = rbraceTok.Span.Start
	if err := consumeStatementEnd(p.stream); err != nil {
		return nil, err
	}

	return ent, nil
}

func firstTrailingBadMember(members []ast.Member) *ast.BadMember {
	for i, member := range members {
		if bad, ok := member.(*ast.BadMember); ok {
			for _, trailing := range members[i+1:] {
				if _, ok := trailing.(*ast.BadMember); !ok {
					return nil
				}
			}
			return bad
		}
	}
	return nil
}
