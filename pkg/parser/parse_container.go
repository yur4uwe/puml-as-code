package parser

import (
	"errors"
	"fmt"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func parseContainerStyle(l *stream.Line) (*ast.ContainerStyle, error) {
	l.Emit() // #
	cntStyle := &ast.ContainerStyle{}

	tokenAfterHash := l.Peek()
	if tokenAfterHash.Type != tokenizer.IDENTIFIER && tokenAfterHash.Type != tokenizer.NUMBER {
		return nil, fmt.Errorf("unexpected token in style declaration: %s(%s)", tokenAfterHash.Type, tokenAfterHash.Literal)
	}

	// --- First item: may be a bare color (only valid here) ---
	switch tokenAfterHash.Literal {
	case "back", "line", "text":
	default:
		bg, err := parseColorExpr(l)
		if err != nil {
			return nil, err
		}
		cntStyle.Background = bg

		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			return cntStyle, nil
		}
	}

	// --- Remaining items: strictly target:color pairs ---
	for {
		tok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return nil, fmt.Errorf("unexpected token describing container colorable target: %s(%s)", tok.Type, tok.Literal)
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
			cntStyle.LineStyle = ls

			if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); ok {
				continue
			}
			// no semicolon — fall through to parse optional :color
		case "back", "text":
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
		case "text":
			cntStyle.TextColor = expr
		case "line":
			cntStyle.LineColor = expr
		case "back":
			cntStyle.Background = expr
		}

		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			break
		}
	}

	return cntStyle, nil
}

func parseContainer(feed lineFeedWithTrivia, ctx parsingContext) (*ast.Container, error) {
	l := feed.EmitLine()
	keywordToken := l.Peek()
	container, err := parseContainerHeader(&l, ctx.separator, ctx.diagnostics)
	if err != nil {
		return nil, err
	}

	if l.AssertEnd() {
		return container, nil
	}
	lbraceTok, ok := l.TryConsumeType(tokenizer.LBRACE)
	if !ok {
		return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
	}
	container.LBrace = lbraceTok.Span.Start

	if !l.AssertEnd() && !l.AssertType(tokenizer.RBRACE) {
		err := NewParserError(l.Peek(), "container statements must start on a new line")
		ctx.diagnostics.RecordError(err, l.Peek().Span, container)
	}

	container.TrailingTrivia = dumpTrivia(feed)
	for !l.AssertType(tokenizer.RBRACE) {
		next := feed.PeekLine()
		if next.IsEOF() || isEndMarker(&next) {
			err := ast.NewUnclosedBlockError(keywordToken.Literal, "}")
			ctx.diagnostics.RecordError(err, lbraceTok.Span, container)
			return container, nil
		}
		if next.AssertType(tokenizer.RBRACE) {
			l = feed.EmitLine()
			break
		}
		if next.AssertEnd() {
			feed.EmitLine()
			continue
		}

		leading := dumpTrivia(feed)
		stmt, err := parseContainerStatement(feed, ctx)
		span := tokenizer.SourceSpan{
			Start: next.Peek().Span.Start,
			End:   feed.LastSemanticTokenEnd(),
		}
		if err != nil {
			stmt = badStatement(err, span, ctx.diagnostics)
		}
		stmt.SetMetadata(span, leading, dumpTrivia(feed))
		container.Statements = append(container.Statements, stmt)
	}

	container.RBrace = l.Emit().Span.Start
	if !l.AssertEnd() {
		return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
	}

	return container, nil
}

func parseContainerHeader(l *stream.Line, separator string, diagnostics *ast.DiagnosticList) (*ast.Container, error) {
	containerClass := keyword.Classify(l.Emit().Literal)
	cntr := &ast.Container{
		Kind: mapKeywordToContainerKind(containerClass),
	}
	if containerClass == keyword.Together {
		return cntr, nil
	}
	var err error
	cntr.Alias, cntr.Identifier, err = parseContainerIdentAndAlias(l, separator)
	if err != nil {
		return nil, err
	}
	preTags, err := tryReadTags(l)
	if err != nil {
		return nil, err
	}
	cntr.Stereotype, err = tryParseStereotype(l)
	if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
		return nil, err
	}
	tagsStartTok := l.Peek()
	postTags, err := tryReadTags(l)
	if err != nil {
		return nil, err
	}
	span := tokenizer.SpanEnclosing(tagsStartTok, l.Prev())
	if len(preTags) > 0 {
		if len(postTags) > 0 {
			err := fmt.Errorf("tags %v after stereotype on container %q are ignored in favor of pre-stereotype tags %v\n", postTags, cntr.Identifier.EntityName(), preTags)
			diagnostics.RecordMessage(ast.SeverityWarning, err, span, cntr)
		}
		cntr.Tags = preTags
	} else if len(postTags) > 0 {
		cntr.Tags = postTags
	}

	if l.AssertType(tokenizer.HASH) {
		startTok := l.Peek()
		style, err := parseContainerStyle(l)
		if err != nil {
			return nil, err
		}
		style.Span = tokenizer.SpanEnclosing(startTok, l.Prev())
		cntr.Style = style
	}

	return cntr, nil
}

// parseContainerIdentAndAlias parses the container name and alias.
//
// Returns:
// - Alias (Ident)
// - Identifier (TargetRef)
// - error
func parseContainerIdentAndAlias(l *stream.Line, separator string) (ast.Ident, ast.TargetRef, error) {
	firstTok := l.Peek()
	var (
		lhsIdent    ast.Ident
		lhsTarget   ast.TargetRef
		lhsIsTarget bool
	)

	switch firstTok.Type {
	case tokenizer.STRING:
		lhsIdent = ast.IdentFromToken(l.Emit())
	case tokenizer.IDENTIFIER:
		lhsTarget = parseQualifiedName(l, separator)
		lhsIsTarget = true
	default:
		return ast.Ident{}, ast.TargetRef{}, NewParserError(firstTok, "Expected identifier or string for container name")
	}

	if !l.AssertKW(keyword.Alias) {
		if lhsIsTarget {
			return ast.Ident{}, lhsTarget, nil
		}
		return ast.Ident{}, ast.TargetRef{Name: lhsIdent}, nil
	}

	l.Emit()
	secondTok := l.Peek()
	var (
		rhsIdent    ast.Ident
		rhsTarget   ast.TargetRef
		rhsIsTarget bool
	)

	switch secondTok.Type {
	case tokenizer.STRING:
		rhsIdent = ast.IdentFromToken(l.Emit())
	case tokenizer.IDENTIFIER:
		rhsTarget = parseQualifiedName(l, separator)
		rhsIsTarget = true
	default:
		return ast.Ident{}, ast.TargetRef{}, NewParserError(secondTok, "Expected identifier or string for container alias")
	}

	if lhsIsTarget && !rhsIsTarget {
		return rhsIdent, lhsTarget, nil
	}
	if !lhsIsTarget && rhsIsTarget {
		return lhsIdent, rhsTarget, nil
	}
	if lhsIsTarget && rhsIsTarget {
		// When both are identifiers, alias is on the left, identifier is on the right
		return lhsTarget.Name, rhsTarget, nil
	}
	// When both are strings
	return lhsIdent, ast.TargetRef{Name: rhsIdent}, nil
}
