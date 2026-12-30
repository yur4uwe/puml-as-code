package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseSkinparamRoot(feed lineFeedWithTrivia, diagnostics *ast.DiagnosticList) (ast.Statement, error) {
	l := feed.EmitLine()
	keyword := l.Emit().Literal
	return parseSkinparamStatement(&l, keyword, feed, diagnostics)
}

func parseSkinparamTarget(l *stream.Line) (ast.Ident, *ast.Stereotype, error) {
	var tokens []tokenizer.Token
	var stereo *ast.Stereotype
	for {
		tok := l.Peek()
		adjacent := len(tokens) > 0 && areAdjacent(l.Prev(), tok)
		// A stereotype may be embedded in the key or follow it after whitespace.
		if len(tokens) > 0 && tok.Type == tokenizer.LANGLE && l.PeekAt(1).Type == tokenizer.LANGLE {
			if stereo != nil {
				return ast.Ident{}, nil, NewParserError(tok, "multiple stereotypes")
			}
			var err error
			stereo, err = tryParseStereotype(l)
			if err != nil {
				return ast.Ident{}, nil, err
			}
			if !adjacent {
				break
			}
			continue
		}
		if len(tokens) > 0 && (!adjacent || l.AssertAnyType(tokenizer.EOL, tokenizer.SEMICOLON, tokenizer.LBRACE, tokenizer.RBRACE)) {
			break
		}
		switch tok.Type {
		case tokenizer.DOT, tokenizer.UNDERSCORE, tokenizer.DASH, tokenizer.IDENTIFIER, tokenizer.NUMBER:
			tokens = append(tokens, l.Emit())
		default:
			if len(tokens) == 0 {
				return ast.Ident{}, nil, NewParserError(tok, "expected valid skinparam target name")
			}
			return ast.Ident{}, nil, NewParserError(tok, "unexpected token in stereotype target declaration")
		}
	}
	return ast.IdentFromTokens(tokens...), stereo, nil
}

// Settings and include paths may end in a semicolon, but cannot share a line.
func trimSkinparamTerminator(l *stream.Line) error {
	for i := l.Cursor; i < len(l.Tokens); i++ {
		switch l.Tokens[i].Type {
		case tokenizer.SEMICOLON:
			if i+1 < len(l.Tokens) {
				return NewParserError(l.Tokens[i+1], "unexpected trailing tokens")
			}
			l.Tokens = l.Tokens[:i]
		case tokenizer.RBRACE:
			return NewParserError(l.Tokens[i], "closing brace must start a new line")
		}
	}
	return nil
}

func parseSkinparamStatement(l *stream.Line, keyword string, feed lineFeedWithTrivia, diagnostics *ast.DiagnosticList) (ast.Statement, error) {
	if keyword == "" && l.AssertType(tokenizer.EXCLAMATION) {
		if l.Tokens[len(l.Tokens)-1].Type == tokenizer.SEMICOLON {
			l.Tokens = l.Tokens[:len(l.Tokens)-1]
		}
		return parseDirective(l)
	}

	var name ast.Ident
	var stereo *ast.Stereotype
	// Only the root keyword can introduce an anonymous block.
	if keyword == "" || !l.AssertType(tokenizer.LBRACE) {
		var err error
		name, stereo, err = parseSkinparamTarget(l)
		if err != nil {
			return nil, err
		}
	}

	opener, ok := l.TryConsumeType(tokenizer.LBRACE)
	if !ok {
		remainingToks := l.ConsumeUntilType(tokenizer.SEMICOLON, tokenizer.RBRACE)
		valueSpan, ok := tokenizer.TokenSliceSpan(remainingToks)
		if !ok {
			return nil, NewParserErrorAt(l.Peek().Span, "no skinparam value tokens present")
		}
		l.TryConsumeType(tokenizer.SEMICOLON)
		if !l.AssertEnd() {
			return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
		}
		return &ast.SkinparamSetting{
			Keyword:    keyword,
			Name:       name,
			Stereotype: stereo,
			Value:      feed.SliceInput(valueSpan.Start.Offset, valueSpan.End.Offset),
		}, nil
	}

	block := &ast.SkinparamBlock{
		Keyword:    keyword,
		Name:       name,
		Stereotype: stereo,
		LBrace:     opener.Span.Start,
	}

	closer, closed := l.TryConsumeType(tokenizer.RBRACE)
	if !l.AssertEnd() {
		return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
	}
	if closed { // special `skinparam class {}` case
		block.RBrace = closer.Span.Start
		return block, nil
	}

	block.TrailingTrivia = dumpTrivia(feed)

	for {
		next := feed.PeekLine()
		if next.IsEOF() || isEndMarker(&next) {
			diagnostics.RecordError(ast.NewUnclosedBlockError("skinparam", "}"), opener.Span, block)
			break
		}
		if next.AssertEnd() {
			feed.EmitLine()
			continue
		}
		if next.AssertType(tokenizer.RBRACE) {
			l := feed.EmitLine()
			block.RBrace = l.Emit().Span.Start
			if !l.AssertEnd() {
				return nil, NewParserError(l.Peek(), "unexpected trailing tokens")
			}
			break
		}

		leading := dumpTrivia(feed)
		l := feed.EmitLine()
		member, err := parseSkinparamStatement(&l, "", feed, diagnostics)
		span := tokenizer.SpanEnclosing(l.Tokens[0], feed.LastSemanticToken())
		trailing := dumpTrivia(feed)
		if err != nil {
			member = &ast.BadStatement{
				Diagnostic: diagnostics.RecordError(err, span, member),
			}
		}
		member.SetMetadata(span, leading, trailing)
		block.Statements = append(block.Statements, member)
	}
	return block, nil
}

func parseSkinparamBlockMembers(feed lineFeedWithTrivia, diagnostics *ast.DiagnosticList, block *ast.SkinparamBlock, opener tokenizer.SourceSpan) error {
	for {
		next := feed.PeekLine()
		if next.IsEOF() || isEndMarker(&next) {
			diagnostics.RecordError(ast.NewUnclosedBlockError("skinparam", "}"), opener, block)
			return nil
		}
		if next.AssertEnd() {
			feed.EmitLine()
			continue
		}
		if next.AssertType(tokenizer.RBRACE) {
			l := feed.EmitLine()
			block.RBrace = l.Emit().Span.Start
			if !l.AssertEnd() {
				return NewParserError(l.Peek(), "unexpected trailing tokens")
			}
			return nil
		}

		leading := dumpTrivia(feed)
		l := feed.EmitLine()
		member, err := parseSkinparamStatement(&l, "", feed, diagnostics)
		span := tokenizer.SpanEnclosing(l.Tokens[0], feed.LastSemanticToken())
		trailing := dumpTrivia(feed)
		if err != nil {
			bad := &ast.BadStatement{}
			bad.SetMetadata(span, leading, trailing)
			bad.Diagnostic = diagnostics.RecordError(err, span, bad)
			continue
		}
		member.SetMetadata(span, leading, trailing)
		block.Statements = append(block.Statements, member)
	}
}
