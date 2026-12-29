package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func isStyleTagEnd(ts *stream.TokenStream) bool {
	return isStyleTagEndAt(ts, 0)
}

func isStyleTagEndAt(ts *stream.TokenStream, i int) bool {
	return ts.PeekAt(i).Type == tokenizer.LANGLE && ts.PeekAt(i+1).Type == tokenizer.SLASH &&
		ts.PeekAt(i+2).Type == tokenizer.IDENTIFIER && ts.PeekAt(i+2).Literal == "style" &&
		ts.PeekAt(i+3).Type == tokenizer.RANGLE
}

func parseStyleBlock(ts *stream.TokenStream, diagnostics *ast.DiagnosticList) (*ast.StyleBlock, error) {
	// The dispatcher matched <style> without consuming it.
	open := ts.Emit()
	ts.Emit()
	rangle := ts.Emit()
	block := &ast.StyleBlock{RAngle: rangle.Span.Start}
	for {
		switch {
		case ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.SEMICOLON):
			ts.Emit()
		case isStyleTagEnd(ts):
			block.LAngle = ts.Emit().Span.Start
			ts.Emit()
			ts.Emit()
			ts.Emit()
			if err := consumeStatementEnd(ts); err != nil {
				return nil, err
			}
			return block, nil
		case ts.AssertType(tokenizer.EOF) || isEndMarker(ts):
			return nil, ParserError{Err: ast.NewUnclosedBlockError("<style>", "</style>"), Span: tokenizer.SpanEnclosing(open, rangle)}
		default:
			block.Statements = append(block.Statements, parseStyleStatement(ts, diagnostics, false))
		}
	}
}

func parseStyleRule(ts *stream.TokenStream, diagnostics *ast.DiagnosticList) (*ast.StyleRule, error) {
	selectors, err := parseStyleSelectors(ts)
	if err != nil {
		return nil, err
	}
	rule := &ast.StyleRule{Selectors: selectors, LBrace: ts.Emit().Span.Start}
	ts.EmitCommentToks()
	rule.TrailingTrivia = dumpTrivia(ts)
	for {
		switch {
		case ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.SEMICOLON):
			ts.Emit()
		case ts.AssertType(tokenizer.RBRACE):
			rule.RBrace = ts.Emit().Span.Start
			return rule, nil
		case ts.AssertType(tokenizer.EOF) || isEndMarker(ts) || isStyleTagEnd(ts):
			return nil, ast.NewUnclosedBlockError("style rule", "}")
		default:
			rule.Statements = append(rule.Statements, parseStyleStatement(ts, diagnostics, true))
		}
	}
}

func parseStyleStatement(ts *stream.TokenStream, diagnostics *ast.DiagnosticList, inRule bool) ast.Statement {
	start := ts.PeekAt(0)
	leading := dumpTrivia(ts)
	var stmt ast.Statement
	var err error
	switch {
	case start.Type == tokenizer.EXCLAMATION:
		var toks []tokenizer.Token
		for !atStyleStatementEnd(ts) {
			toks = append(toks, ts.Emit())
		}
		line := ts.LineFromTokens(toks)
		stmt, err = parseDirective(&line)
	case isStyleRule(ts):
		stmt, err = parseStyleRule(ts, diagnostics)
	case !inRule:
		err = NewParserError(ts.Emit(), "undefined declaration")
	case start.Type == tokenizer.IDENTIFIER:
		stmt, err = parseStyleDeclaration(ts)
	default:
		err = NewParserError(ts.Emit(), "expected style property name or rule selector")
	}
	if err != nil {
		for !atStyleStatementEnd(ts) {
			ts.Emit()
		}
		ts.TryConsumeType(tokenizer.SEMICOLON)
	}
	span := tokenizer.SpanEnclosing(start, ts.LastSemanticToken())
	if err != nil {
		bad := &ast.BadStatement{}
		bad.Diagnostic = diagnostics.RecordError(err, span, bad)
		stmt = bad
	}
	ts.EmitCommentToks()
	stmt.SetMetadata(span, leading, dumpTrivia(ts))
	return stmt
}

func atStyleStatementEnd(ts *stream.TokenStream) bool {
	return isStyleBoundary(ts, ts.PeekAt(0).Type, 0)
}

func isStyleBoundary(ts *stream.TokenStream, typ tokenizer.TokenType, i int) bool {
	switch typ {
	case tokenizer.SEMICOLON, tokenizer.NEWLINE, tokenizer.RBRACE, tokenizer.EOF:
		return true
	case tokenizer.LANGLE:
		return isStyleTagEndAt(ts, i)
	case tokenizer.AT:
		return isEndMarkerAt(ts, i)
	}
	return false
}

func isStyleRule(ts *stream.TokenStream) bool {
	// Scan raw tokens once, keeping a semantic offset for marker lookahead.
	for raw, i := 0, 0; ; raw++ {
		typ := ts.PeekRawTokenAt(raw).Type
		if typ == tokenizer.COMMENT {
			continue
		}
		if typ == tokenizer.LBRACE {
			return true
		}
		if isStyleBoundary(ts, typ, i) {
			return false
		}
		i++
	}
}

// isStyleRule has already located the opening brace.
func parseStyleSelectors(ts *stream.TokenStream) ([]string, error) {
	var selectors []string
	var selector strings.Builder
	for !ts.AssertType(tokenizer.LBRACE) {
		tok := ts.Emit()
		if tok.Type != tokenizer.COMMA {
			selector.WriteString(tok.Literal)
			continue
		}
		if selector.Len() == 0 {
			return nil, NewParserError(tok, "empty selector in style rule")
		}
		selectors = append(selectors, selector.String())
		selector.Reset()
	}
	if selector.Len() == 0 {
		return nil, NewParserError(ts.PeekAt(0), "empty selector in style rule")
	}
	return append(selectors, selector.String()), nil
}

func parseStyleDeclaration(ts *stream.TokenStream) (*ast.StyleDeclaration, error) {
	property := ts.Emit()
	ts.TryConsumeType(tokenizer.COLON)
	if atStyleStatementEnd(ts) {
		pos := ts.LastSemanticToken().Span.End
		return nil, NewParserErrorAt(tokenizer.SourceSpan{Start: pos, End: pos}, "expected value after style declaration")
	}
	first := ts.Emit()
	for !atStyleStatementEnd(ts) {
		ts.Emit()
	}
	value := ts.SliceInputEnclosingTokens(first, ts.LastSemanticToken())
	ts.TryConsumeType(tokenizer.SEMICOLON)
	return &ast.StyleDeclaration{Property: property.Literal, Value: value}, nil
}
