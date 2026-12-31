package parser

import (
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func consumeStatementEnd(ts *stream.TokenStream) error {
	ts.EmitCommentToks()
	if _, ok := ts.TryConsumeType(tokenizer.NEWLINE); ok || ts.AssertType(tokenizer.EOF) {
		return nil
	}
	if ts.AssertType(tokenizer.RBRACE) {
		return NewParserError(ts.PeekAt(0), "closing brace must start a new line")
	}
	span := ts.PeekAt(0).Span
	if !isEndMarker(ts) {
		syncToLineOrBlockEnd(ts)
		span.End = ts.LastSemanticToken().Span.End
	}
	return NewParserErrorAt(span, "unexpected trailing tokens")
}

func syncToLineOrBlockEnd(ts *stream.TokenStream) {
	for !ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF, tokenizer.RBRACE) && !isEndMarker(ts) {
		ts.Emit()
	}
	ts.EmitCommentToks()
	ts.TryConsumeType(tokenizer.NEWLINE)
}
