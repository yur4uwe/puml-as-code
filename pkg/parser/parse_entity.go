package parser

import (
	"errors"
	"fmt"
	"log"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func parseEntityStyle(l *stream.Line) (*ast.EntityStyle, error) {
	entStyle := &ast.EntityStyle{}
	entStyle.Span.Start = l.Emit().Span.Start // #
	defer func() { entStyle.Span.End = l.Prev().Span.End }()

	tokenAfterHash := l.Peek()
	if tokenAfterHash.Type != tokenizer.IDENTIFIER && tokenAfterHash.Type != tokenizer.NUMBER {
		goto trailingLine
	}

	// First item: bare background color without a target
	switch tokenAfterHash.Literal {
	case "back", "header", "line", "text":
	default:
		bg, err := parseColorExpr(l)
		if err != nil {
			return nil, err
		}
		entStyle.Background = bg
		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			goto trailingLine
		}
	}

	// Remaining items: strictly target:color pairs
	for {
		tok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return nil, fmt.Errorf("unexpected token describing entity colorable target: %s(%s)", tok.Type, tok.Literal)
		}

		targetKind := ""
		switch tok.Literal {
		case "line":
			targetKind = tok.Literal
			if _, ok = l.TryConsumeType(tokenizer.DOT); !ok {
				break // no dot — fall through to colon:color
			}

			lineStyleTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
			if !ok {
				return nil, fmt.Errorf("unexpected token describing line style: %s(%s)", lineStyleTok.Type, lineStyleTok.Literal)
			}

			ls, err := ast.LineStyleString(lineStyleTok.Literal)
			if err != nil {
				return nil, err
			}
			entStyle.LineStyle = ls

			if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); ok {
				continue
			}
			// no semicolon — fall through to parse optional :color
		case "back", "header", "text":
			targetKind = tok.Literal
		default:
			return nil, fmt.Errorf("unexpected value for color target specifier: %s", tok.Literal)
		}

		if _, ok := l.TryConsumeType(tokenizer.COLON); !ok {
			return nil, errors.New("missing colon after specified color target")
		}

		expr, err := parseColorExpr(l)
		if err != nil {
			return nil, err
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

		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			break
		}
	}

trailingLine:
	// Trailing ##[lineStyle]lineColor after #color or composite styles
	if l.AssertType(tokenizer.HASH) && l.PeekAt(1).Type == tokenizer.HASH {
		l.Emit() // consume first #
	}

	if _, ok := l.TryConsumeType(tokenizer.HASH); ok {
		if _, ok := l.TryConsumeType(tokenizer.LBRACKET); ok {
			lineStyleTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
			if !ok {
				return nil, fmt.Errorf("unexpected token describing line style: %s(%s)", lineStyleTok.Type, lineStyleTok.Literal)
			}

			ls, err := ast.LineStyleString(lineStyleTok.Literal)
			if err != nil {
				return nil, err
			}
			entStyle.LineStyle = ls

			if _, ok := l.TryConsumeType(tokenizer.RBRACKET); !ok {
				peekTok := l.Peek()
				return nil, fmt.Errorf("unexpected token in line style syntax: %s(%s)", peekTok.Type, peekTok.Literal)
			}
		}

		lineColorTok := l.Peek()
		if lineColorTok.Type != tokenizer.IDENTIFIER && lineColorTok.Type != tokenizer.NUMBER {
			return nil, fmt.Errorf("unexpected token describing line color: %s(%s)", lineColorTok.Type, lineColorTok.Literal)
		}

		entStyle.LineColor = ast.FromToken(l.Emit())
		return entStyle, nil
	}

	switch tokenAfterHash.Type {
	case tokenizer.IDENTIFIER, tokenizer.NUMBER, tokenizer.HASH:
	default:
		return nil, fmt.Errorf("unexpected token in style declaration: %s(%s)", tokenAfterHash.Type, tokenAfterHash.Literal)
	}

	return entStyle, nil
}

func setAliasAndName(l *stream.Line, separator string, ent *ast.Entity) error {
	nameOrAlias := l.Peek()
	switch nameOrAlias.Type {
	case tokenizer.STRING:
		if !ent.Alias.IsZero() {
			return NewParserError(nameOrAlias, "entity alias already set")
		}
		ent.Alias = ast.IdentFromToken(l.Emit())
		return nil
	case tokenizer.IDENTIFIER:
		if !ent.Identifier.Name.IsZero() {
			return NewParserError(nameOrAlias, "entity name already set")
		}
		targetRef, err := parseTargetRef(l, separator)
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

// parseEntityHeader leaves the opening brace for parseEntity.
func parseEntityHeader(l *stream.Line, separator string) (*ast.Entity, error) {
	vis := mapTokenToVisibility(l.Peek().Type)
	if vis != ast.VisibilityUnknown {
		l.Emit()
	}
	kw := keyword.Classify(l.Emit().Literal)
	// The existing grammar accepts a second "class" after any entity keyword.
	if l.AssertKW(keyword.Class) {
		l.Emit()
	}
	ent := &ast.Entity{Kind: mapKeywordToEntityKind(kw), Visibility: vis}
	if err := setAliasAndName(l, separator, ent); err != nil {
		return nil, err
	}

	if l.AssertKW(keyword.Alias) {
		l.Emit()
		if err := setAliasAndName(l, separator, ent); err != nil {
			return nil, err
		}
	}

	if ent.Identifier.Name.IsZero() {
		// If no identifier is set, use the alias
		ent.Identifier = ast.TargetRef{Name: ent.Alias}
		ent.Alias = ast.Ident{}
	}

	gen, err := tryReadGeneric(l)
	if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
		return nil, err
	}
	ent.Generic = gen

	preTags, err := tryReadTags(l)
	if err != nil {
		return nil, err
	}

	stereo, err := tryParseStereotype(l)
	if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
		return nil, err
	}
	ent.Stereotype = stereo

	postTags, err := tryReadTags(l)
	if err != nil {
		return nil, err
	}

	if len(preTags) > 0 {
		if len(postTags) > 0 {
			log.Printf("warning: tags %v after stereotype on entity %q are ignored in favor of pre-stereotype tags %v\n", postTags, ent.Identifier.EntityName(), preTags)
		}
		ent.Tags = preTags
	} else if len(postTags) > 0 {
		ent.Tags = postTags
	}

	if l.AssertType(tokenizer.HASH) {
		style, err := parseEntityStyle(l)
		if err != nil {
			return nil, err
		}
		ent.Style = style
	}

	return ent, nil
}

func parseEntity(feed lineFeedWithTrivia, separator string, d dialect.Dialect, diagnostics *ast.DiagnosticList) (*ast.Entity, error) {
	l := feed.EmitLine()
	ent, err := parseEntityHeader(&l, separator)
	if err != nil {
		return nil, err
	}

	if l.AssertEnd() {
		return ent, nil
	}

	opener, ok := l.TryConsumeType(tokenizer.LBRACE)
	if !ok {
		span, _ := tokenizer.TokenSliceSpan(l.Tokens[l.Cursor:])
		err = NewParserErrorAt(span, "unexpected trailing tokens")
		return nil, err
	}
	ent.LBrace = opener.Span.Start

	if closer, ok := l.TryConsumeType(tokenizer.RBRACE); ok {
		if !l.AssertEnd() {
			span, _ := tokenizer.TokenSliceSpan(l.Tokens[l.Cursor:])
			return nil, NewParserErrorAt(span, "unexpected trailing tokens")
		}
		ent.RBrace = closer.Span.Start
		return ent, nil
	}

	if !l.AssertEnd() {
		err = NewParserError(l.PeekAt(0), "entity members must start on a new line")
		return nil, err
	}

	ent.TrailingTrivia = dumpTrivia(feed)

	for {
		nextMemberLine := feed.PeekLine()
		if nextMemberLine.IsEOF() || isEndMarker(&nextMemberLine) {
			diagnostics.RecordError(ast.NewUnclosedBlockError("class", "}"), opener.Span, ent)
			if bad := firstTrailingBadMember(ent.Members); bad != nil {
				diagnostics.RecordDiagnostic(&ast.Diagnostic{
					Severity: ast.SeverityHint,
					Span:     bad.Span(),
					Message:  "did you mean to close the block before this line?",
					Node:     bad,
				})
			}
			return ent, nil
		} else if nextMemberLine.AssertType(tokenizer.RBRACE) {
			break
		}

		if nextMemberLine.AssertEnd() { // empty non-EOF line
			feed.EmitLine()
			continue
		}

		leading := dumpTrivia(feed)
		memberLine := feed.EmitLine()

		span, _ := tokenizer.TokenSliceSpan(memberLine.Tokens)
		var member ast.Member
		if sep := tryInterpretClassSeparator(memberLine); sep != nil {
			member = sep
		} else {
			var err error
			member, err = parseFieldOrMethod(&memberLine, d)
			if err != nil {
				bad := &ast.BadMember{}
				bad.Diagnostic = diagnostics.RecordError(err, span, bad)
				member = bad
			}
		}

		member.SetMetadata(span, leading, dumpTrivia(feed))
		ent.Members = append(ent.Members, member)
	}

	l = feed.EmitLine()
	ent.RBrace = l.Emit().Span.Start
	if !l.AssertEnd() {
		span, _ := tokenizer.TokenSliceSpan(l.Tokens[l.Cursor:])
		return nil, NewParserErrorAt(span, "unexpected trailing tokens")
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
