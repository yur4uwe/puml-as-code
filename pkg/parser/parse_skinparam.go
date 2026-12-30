package parser

import (
	"errors"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseSkinparamRoot(ts *stream.TokenStream, diagnostics *ast.DiagnosticList) (ast.Statement, error) {
	stmt, err := parseSkinparamStatement(ts, diagnostics, true)
	if err != nil {
		return nil, err
	}
	if block, ok := stmt.(*ast.SkinparamBlock); ok && !block.IsClosed() {
		return block, nil
	}
	if err := consumeStatementEnd(ts); err != nil {
		return nil, err
	}
	return stmt, nil
}

func parseSkinparamTarget(ts *stream.TokenStream) ([]tokenizer.Token, *ast.Stereotype, error) {
	firstTok := ts.Emit()
	var tokens []tokenizer.Token
	var stereo *ast.Stereotype

	switch firstTok.Type {
	case tokenizer.DOT, tokenizer.UNDERSCORE, tokenizer.DASH, tokenizer.IDENTIFIER,
		tokenizer.NUMBER:
		tokens = append(tokens, firstTok)
	default:
		return nil, nil, NewParserError(firstTok, "expected valid skinparam target name")
	}
	prevTokEnd := firstTok.EndOffset()

	// Collect contiguous key tokens (e.g. "class.BackgroundColor")
	for {
		nextTok := ts.PeekAt(0)
		if nextTok.Span.Start.Offset != prevTokEnd {
			break
		}
		switch nextTok.Type {
		case tokenizer.NEWLINE, tokenizer.SEMICOLON, tokenizer.EOF, tokenizer.LBRACE, tokenizer.RBRACE:
			return tokens, stereo, nil
		case tokenizer.DOT, tokenizer.UNDERSCORE, tokenizer.DASH, tokenizer.IDENTIFIER, tokenizer.NUMBER:
			tokens = append(tokens, ts.Emit())
			prevTokEnd = nextTok.EndOffset()
		case tokenizer.LANGLE:
			if stereo != nil {
				return tokens, stereo, NewParserError(nextTok, "multiple stereotypes")
			}
			var err error
			stereo, err = tryParseStereotype(ts)
			if errors.Is(err, stream.ErrStartMarkerNotFound) {
				return tokens, stereo, NewParserError(nextTok, "unexpected token in stereotype target declaration")
			}
			if err != nil {
				return tokens, stereo, err
			}
			prevTokEnd = stereo.FullSpan.End.Offset
		default:
			return tokens, stereo, NewParserError(nextTok, "unexpected token in stereotype target declaration")
		}
	}

	if stereo != nil && ts.AssertTypeSeq(tokenizer.LANGLE, tokenizer.LANGLE) {
		return tokens, stereo, NewParserError(ts.PeekAt(0), "multiple stereotypes")
	}
	if stereo == nil {
		var err error
		stereo, err = tryParseStereotype(ts)
		if err != nil && !errors.Is(err, stream.ErrStartMarkerNotFound) {
			return tokens, nil, err
		}
	}

	return tokens, stereo, nil
}

func parseSkinparamStatement(ts *stream.TokenStream, diagnostics *ast.DiagnosticList, isRoot bool) (ast.Statement, error) {
	var keyword string

	if isRoot {
		keyword = ts.Emit().Literal

		// Check for anonymous block: `skinparam { ... }`
		if lbraceTok, ok := ts.TryConsumeType(tokenizer.LBRACE); ok {
			ts.EmitCommentToks()
			trailingTrivia := dumpTrivia(ts)
			block := &ast.SkinparamBlock{
				BaseNode: ast.BaseNode{
					TrailingTrivia: trailingTrivia,
				},
				Keyword: keyword,
				LBrace:  lbraceTok.Span.Start,
			}
			parseSkinparamBlockMembers(ts, diagnostics, block)
			return block, nil
		}
	}
	targetTokens, stereo, err := parseSkinparamTarget(ts)
	if err != nil {
		syncToLineOrBlockEnd(ts)
		return nil, err
	}

	if lbraceTok, ok := ts.TryConsumeType(tokenizer.LBRACE); ok {
		ts.EmitCommentToks()
		trailingTrivia := dumpTrivia(ts)
		block := &ast.SkinparamBlock{
			BaseNode: ast.BaseNode{
				TrailingTrivia: trailingTrivia,
			},
			Keyword:    keyword,
			Name:       ast.IdentFromTokens(targetTokens...),
			Stereotype: stereo,
			LBrace:     lbraceTok.Span.Start,
		}
		parseSkinparamBlockMembers(ts, diagnostics, block)
		return block, nil
	}

	toks := ts.ConsumeUntilType(tokenizer.NEWLINE, tokenizer.SEMICOLON, tokenizer.RBRACE)
	value := ts.SliceInputEnclosingTokens(toks...)
	ts.TryConsumeType(tokenizer.SEMICOLON)
	return &ast.SkinparamSetting{
		Keyword:    keyword,
		Name:       ast.IdentFromTokens(targetTokens...),
		Value:      value,
		Stereotype: stereo,
	}, nil
}

func parseSkinparamBlockMembers(ts *stream.TokenStream, diagnostics *ast.DiagnosticList, block *ast.SkinparamBlock) {
	lbraceSpan := tokenizer.SourceSpan{
		Start: block.LBrace,
		End:   tokenizer.Pos{Offset: block.LBrace.Offset + 1, Line: block.LBrace.Line, Col: block.LBrace.Col + 1},
	}
	unclosedErr := ast.NewUnclosedBlockError("skinparam", "}")

	for {
		if isEndMarker(ts) || ts.AssertType(tokenizer.EOF) {
			diagnostics.RecordError(unclosedErr, lbraceSpan, block)
			break
		}
		if ts.AssertType(tokenizer.RBRACE) {
			break
		}

		if ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.SEMICOLON) {
			ts.Emit()
			continue
		}

		tok := ts.PeekAt(0)
		leadingTrivia := dumpTrivia(ts)

		var member ast.Statement
		var err error
		if tok.Type == tokenizer.EXCLAMATION {
			l := ts.LineFromTokens(ts.ConsumeUntilType(tokenizer.NEWLINE, tokenizer.SEMICOLON, tokenizer.RBRACE))
			member, err = parseDirective(&l)
		} else {
			member, err = parseSkinparamStatement(ts, diagnostics, false)
		}
		if err != nil {
			diagnostics.RecordError(err, tok.Span, nil)
			continue
		}
		ts.EmitCommentToks()
		member.SetMetadata(tokenizer.SpanEnclosing(tok, ts.LastSemanticToken()), leadingTrivia, dumpTrivia(ts))
		block.Statements = append(block.Statements, member)
	}

	if rbraceTok, ok := ts.TryConsumeType(tokenizer.RBRACE); ok {
		block.RBrace = rbraceTok.Span.Start
		ts.EmitCommentToks()
		trailing := dumpTrivia(ts)
		if len(trailing) > 0 {
			block.TrailingTrivia = append(block.TrailingTrivia, trailing...)
		}
	}
}
