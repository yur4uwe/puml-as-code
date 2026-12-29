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

func (p *Parser) syncToBlockStart() []tokenizer.Token {
	var consumed []tokenizer.Token
	for !p.stream.AssertAnyType(
		tokenizer.NEWLINE,
		tokenizer.EOF,
		tokenizer.LBRACE,
	) && !isEndMarker(p.stream) {
		consumed = append(consumed, p.stream.Emit())
	}
	return consumed
}

func (p *Parser) syncToNoteBody() []tokenizer.Token {
	var consumed []tokenizer.Token
	for !p.stream.AssertAnyType(
		tokenizer.NEWLINE,
		tokenizer.EOF,
	) && !isEndMarker(p.stream) {
		if p.stream.AssertType(tokenizer.COLON) && p.stream.PeekAt(1).Type != tokenizer.COLON {
			break
		}
		consumed = append(consumed, p.stream.Emit())
	}
	return consumed
}

// Stream statements own recovery. Leave closing markers for the enclosing loop.
func (p *Parser) syncOnError(err *error) {
	if *err != nil {
		syncToLineOrBlockEnd(p.stream)
	}
}
