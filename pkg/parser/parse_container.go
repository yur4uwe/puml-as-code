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

func (p *Parser) parseContainerStyle() (*ast.ContainerStyle, tokenizer.SourceSpan, error) {
	p.stream.Emit() // #
	cntStyle := &ast.ContainerStyle{}

	tokenAfterHash := p.stream.PeekAt(0)
	if tokenAfterHash.Type != tokenizer.IDENTIFIER && tokenAfterHash.Type != tokenizer.NUMBER {
		return cntStyle, tokenAfterHash.Span, fmt.Errorf("unexpected token in style declaration: %s(%s)", tokenAfterHash.Type, tokenAfterHash.Literal)
	}

	// --- First item: may be a bare color (only valid here) ---
	switch tokenAfterHash.Literal {
	case "back", "line", "text":
	default:
		bg, err := parseColorExpr(p.stream)
		if err != nil {
			return cntStyle, p.stream.LastSemanticToken().Span, err
		}
		cntStyle.Background = bg

		if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); !ok {
			return cntStyle, tokenizer.SourceSpan{}, nil
		}
	}

	// --- Remaining items: strictly target:color pairs ---
	for {
		tok, ok := p.stream.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return cntStyle, tok.Span, fmt.Errorf("unexpected token describing container colorable target: %s(%s)", tok.Type, tok.Literal)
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
				return cntStyle, lineStyleTok.Span, fmt.Errorf("unexpected token describing line style: %s(%s)", lineStyleTok.Type, lineStyleTok.Literal)
			}

			ls, err := ast.LineStyleString(lineStyleTok.Literal)
			if err != nil {
				return cntStyle, lineStyleTok.Span, err
			}
			cntStyle.LineStyle = ls

			if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); ok {
				continue
			}
			// no semicolon — fall through to parse optional :color
		case "back", "text":
			targetKind = tok.Literal
		default:
			return cntStyle, tok.Span, fmt.Errorf("unexpected value for color target specifier: %s", tok.Literal)
		}

		if _, ok := p.stream.TryConsumeType(tokenizer.COLON); !ok {
			peekTok := p.stream.PeekAt(0)
			return cntStyle, peekTok.Span, errors.New("missing colon after specified color target")
		}

		expr, err := parseColorExpr(p.stream)
		if err != nil {
			return cntStyle, p.stream.LastSemanticToken().Span, err
		}

		switch targetKind {
		case "text":
			cntStyle.TextColor = expr
		case "line":
			cntStyle.LineColor = expr
		case "back":
			cntStyle.Background = expr
		}

		if _, ok := p.stream.TryConsumeType(tokenizer.SEMICOLON); !ok {
			break
		}
	}

	return cntStyle, tokenizer.SourceSpan{}, nil
}

func (p *Parser) parseContainer() (*ast.Container, error) {
	tok := p.stream.Emit()
	containerClass := keyword.Classify(tok.Literal)
	container := &ast.Container{
		Kind: mapKeywordToContainerKind(containerClass),
	}

	// Handle container name, alias, stereotype, color
	// Name rules:
	// - Name and alias must be a string or Identifier
	// - Name and alias CAN be of the same type
	// - if Name and alias are of the same type, alias is on the left
	// and Name is on the right of 'as' keyword

	if containerClass != keyword.Together {
		if err, _ := p.parseContainerHeader(container); err != nil {
			p.syncToLineOrBlockEnd()
			return nil, err
		}
	}

	lbraceTok, ok := p.stream.TryConsumeType(tokenizer.LBRACE)
	if !ok {
		return container, nil
	}
	container.LBrace = lbraceTok.Span.Start

	p.stream.EmitCommentToks()
	container.TrailingTrivia = p.dumpTrivia()
	if !p.atStatementEnd() {
		p.recordError(p.stream.PeekAt(0), container, "container statements must start on a new line")
	}

	unclosedBlockErr := ast.NewUnclosedBlockError(tok.Literal, "}")

	for {
		p.skipBlankLines()
		tok := p.stream.PeekAt(0)
		if tok.Type == tokenizer.EOF || isEndMarker(p.stream) {
			p.ast.RecordError(unclosedBlockErr, lbraceTok.Span, container)
			break
		}
		if tok.Type == tokenizer.RBRACE {
			break
		}
		mark := p.mark(tok)
		leading := p.dumpTrivia()
		stmt, err := p.parseContainerStatement()
		span := p.span(mark)
		if err != nil {
			bad := &ast.BadStatement{}
			bad.Diagnostic = p.ast.RecordError(err, span, bad)
			stmt = bad
		}
		p.stream.EmitCommentToks()
		stmt.SetMetadata(span, leading, p.dumpTrivia())
		container.Statements = append(container.Statements, stmt)
		if err == nil {
			p.recoverTrailingTokens(&container.Statements)
		}
		// A detached statement may already have consumed the misplaced closer.
		if last := p.stream.LastSemanticToken(); last.Type == tokenizer.RBRACE {
			inline, ok := stmt.(*ast.InlineMember)
			if err != nil || (ok && inline.Member == nil) {
				container.RBrace = last.Span.Start
				return container, nil
			}
		}
		if p.stream.AssertType(tokenizer.RBRACE) {
			p.recordError(p.stream.PeekAt(0), container, "closing brace must start a new line")
		}
	}

	if rbraceTok, ok := p.stream.TryConsumeType(tokenizer.RBRACE); ok {
		container.RBrace = rbraceTok.Span.Start
	}

	return container, nil
}

func (p *Parser) parseContainerHeader(cntr *ast.Container) (error, tokenizer.SourceSpan) {
	var err error
	var span tokenizer.SourceSpan
	cntr.Alias, cntr.Identifier, err = p.parseContainerIdentAndAlias()
	if err != nil {
		if perr, ok := err.(parserError); ok {
			span = perr.Tok.Span
		}
		return err, span
	}
	var preTags []string
	preTags, span, err = p.tryReadTags()
	if err != nil {
		return err, span
	}
	cntr.Stereotype, span, err = p.tryParseStereotype()
	if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
		return err, span
	}
	var postTags []string
	postTags, span, err = p.tryReadTags()
	if err != nil {
		return err, span
	}
	if len(preTags) > 0 {
		if len(postTags) > 0 {
			log.Printf("warning: tags %v after stereotype on container %q are ignored in favor of pre-stereotype tags %v\n", postTags, cntr.Identifier.EntityName(), preTags)
		}
		cntr.Tags = preTags
	} else if len(postTags) > 0 {
		cntr.Tags = postTags
	}

	if p.stream.AssertType(tokenizer.HASH) {
		mark := p.mark(p.stream.PeekAt(0))
		style, errSpan, err := p.parseContainerStyle()
		if err != nil {
			return err, errSpan
		}
		style.Span = p.span(mark)
		cntr.Style = style
	}

	if !p.stream.AssertAnyType(tokenizer.LBRACE, tokenizer.NEWLINE, tokenizer.EOF) && !isEndMarker(p.stream) {
		nextTok := p.stream.PeekAt(0)
		return NewParserError(nextTok, "unexpected token after container declaration"), nextTok.Span
	}

	return nil, span
}

// parseContainerIdentAndAlias parses the container name and alias.
//
// Returns:
// - Alias (Ident)
// - Identifier (TargetRef)
// - error
func (p *Parser) parseContainerIdentAndAlias() (ast.Ident, ast.TargetRef, error) {
	firstTok := p.stream.PeekAt(0)
	var (
		lhsIdent    ast.Ident
		lhsTarget   ast.TargetRef
		lhsIsTarget bool
		err         error
	)

	switch firstTok.Type {
	case tokenizer.STRING:
		lhsIdent = ast.IdentFromToken(p.stream.Emit())
	case tokenizer.IDENTIFIER:
		lhsTarget, err = parseTargetRef(p.stream, p.separator)
		if err != nil {
			return ast.Ident{}, ast.TargetRef{}, err
		}
		if lhsTarget.Member != nil {
			return ast.Ident{}, ast.TargetRef{}, NewParserErrorAtIdent(lhsTarget.Name, "container name contains unexpected member")
		}
		lhsIsTarget = true
	default:
		return ast.Ident{}, ast.TargetRef{}, NewParserError(firstTok, "Expected identifier or string for container name")
	}

	if _, ok := p.stream.TryConsumeKW(keyword.Alias); !ok {
		if lhsIsTarget {
			return ast.Ident{}, lhsTarget, nil
		}
		return ast.Ident{}, ast.TargetRef{Name: lhsIdent}, nil
	}

	secondTok := p.stream.PeekAt(0)
	var (
		rhsIdent    ast.Ident
		rhsTarget   ast.TargetRef
		rhsIsTarget bool
	)

	switch secondTok.Type {
	case tokenizer.STRING:
		rhsIdent = ast.IdentFromToken(p.stream.Emit())
	case tokenizer.IDENTIFIER:
		rhsTarget, err = parseTargetRef(p.stream, p.separator)
		if err != nil {
			return ast.Ident{}, ast.TargetRef{}, err
		}
		if rhsTarget.Member != nil {
			return ast.Ident{}, ast.TargetRef{}, NewParserErrorAtIdent(rhsTarget.Name, "container alias contains unexpected member")
		}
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
