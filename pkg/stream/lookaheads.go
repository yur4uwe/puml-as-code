package stream

import "yur4uwe/pac/pkg/tokenizer"

// ConsumeUntil consumes tokens until it encounters one of the specified target tokens or tokenizer.EOF.
// Returns the slice of consumed tokens.
// NOTE: The terminator token itself is NOT consumed and NOT included in the returned slice;
// it remains at the head of the stream for callers to assert (e.g. via ts.Assert / ts.AssertType).
func (ts *TokenStream) ConsumeUntil(targets ...tokenizer.Token) []tokenizer.Token {
	var consumed []tokenizer.Token
	for !ts.AssertAny(targets...) && !ts.AssertType(tokenizer.EOF) {
		consumed = append(consumed, ts.Emit())
	}
	return consumed
}

// ConsumeUntilType consumes tokens until it encounters one of the specified token types or tokenizer.EOF.
// Returns the slice of consumed tokens.
// NOTE: The terminator token itself is NOT consumed and NOT included in the returned slice;
// it remains at the head of the stream for callers to assert (e.g. via ts.Assert / ts.AssertType).
func (ts *TokenStream) ConsumeUntilType(targetTypes ...tokenizer.TokenType) []tokenizer.Token {
	var consumed []tokenizer.Token
	for !ts.AssertAnyType(targetTypes...) && !ts.AssertType(tokenizer.EOF) {
		consumed = append(consumed, ts.Emit())
	}
	return consumed
}
