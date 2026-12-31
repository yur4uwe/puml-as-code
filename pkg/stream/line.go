package stream

import (
	"slices"

	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

// PeekLine returns the next line without consuming tokens or collecting trivia.
// The span starts at the first raw token, excluding leading whitespace.
// At EOF it returns the zero Line.
func (ts *TokenStream) PeekLine() Line {
	tok := ts.PeekRawTokenAt(0)
	if tok.Type == tokenizer.EOF {
		return Line{}
	}
	start := tok.Span.Start
	var toks []tokenizer.Token
	for i := 1; tok.Type != tokenizer.NEWLINE && tok.Type != tokenizer.EOF; i++ {
		if tok.Type != tokenizer.COMMENT {
			toks = append(toks, tok)
		}
		tok = ts.PeekRawTokenAt(i)
	}
	return Line{
		Span:   tokenizer.SourceSpan{Start: start, End: tok.Span.End},
		Tokens: toks,
		Raw:    ts.SliceInput(start.Offset, tok.Span.End.Offset),
	}
}

// EmitLine consumes through the next NEWLINE, including it in the source span
// but not Tokens. A final unterminated line is emitted once.
// At EOF it returns the zero Line without consuming EOF.
func (ts *TokenStream) EmitLine() Line {
	l := ts.PeekLine()
	if l.IsEOF() {
		return l
	}
	for range l.Tokens {
		ts.Emit()
	}
	ts.EmitCommentToks()
	ts.TryConsumeType(tokenizer.NEWLINE)
	return l
}

// Line is a detached cursor over non-comment tokens. Source slices may still
// contain comments. The caller attaches trivia to AST nodes separately.
type Line struct {
	Span   tokenizer.SourceSpan
	Raw    string
	Tokens []tokenizer.Token
	Cursor int
}

// IsEOF reports whether PeekLine or EmitLine reached EOF.
// Blank and comment-only lines still have a source span.
func (l Line) IsEOF() bool {
	return l.Span.IsZero()
}

// LineFromTokens detaches a syntax fragment bounded by its first and last tokens.
func (ts *TokenStream) LineFromTokens(toks []tokenizer.Token) Line {
	span, _ := tokenizer.TokenSliceSpan(toks)
	return Line{
		Tokens: toks,
		Span:   span,
		Raw:    ts.SliceInput(span.Start.Offset, span.End.Offset),
	}
}

func (l *Line) AssertEnd() bool {
	return l.Cursor >= len(l.Tokens)
}

// PeekAt returns the idx-th token from the current cursor.
// Returns EOF if the line is empty, or EOL at the line terminator for out-of-range indexes.
func (l *Line) PeekAt(idx int) tokenizer.Token {
	if len(l.Tokens) == 0 {
		return tokenizer.Token{Type: tokenizer.EOF}
	}
	target := l.Cursor + idx
	if target < 0 || target >= len(l.Tokens) {
		end := l.Tokens[len(l.Tokens)-1].EndPos()
		return tokenizer.Token{Type: tokenizer.EOL, Span: tokenizer.SourceSpan{
			Start: end, End: end,
		}}
	}
	return l.Tokens[target]
}

func (l *Line) Peek() tokenizer.Token {
	return l.PeekAt(0)
}

func (l *Line) Emit() tokenizer.Token {
	tok := l.PeekAt(0)
	if !l.AssertEnd() {
		l.Cursor++
	}
	return tok
}

func (l *Line) Prev() tokenizer.Token {
	if l.Cursor <= 0 || l.Cursor > len(l.Tokens) {
		return tokenizer.Token{}
	}
	return l.Tokens[l.Cursor-1]
}

func (l *Line) AssertType(targetType tokenizer.TokenType) bool {
	return l.PeekAt(0).Type == targetType
}

func (l *Line) AssertAnyType(targetTypes ...tokenizer.TokenType) bool {
	return slices.Contains(targetTypes, l.Peek().Type)
}

func (l *Line) AssertKW(kw keyword.KeywordKind) bool {
	return keyword.Classify(l.PeekAt(0).Literal) == kw
}

func (l *Line) TryConsumeIdent(target string) (tokenizer.Token, bool) {
	if l.Peek().Literal == target {
		return l.Emit(), true
	}
	return l.Peek(), false
}

func (l *Line) TryConsumeType(targetType tokenizer.TokenType) (tokenizer.Token, bool) {
	if l.AssertType(targetType) {
		return l.Emit(), true
	}
	return l.Peek(), false
}

func (l *Line) ConsumeUntilType(targetTypes ...tokenizer.TokenType) []tokenizer.Token {
	start := l.Cursor
	for !l.AssertEnd() && !l.AssertAnyType(targetTypes...) {
		l.Cursor++
	}
	return l.Tokens[start:l.Cursor:l.Cursor]
}

func (l *Line) SliceInputEnclosingTokens(toks ...tokenizer.Token) string {
	span, ok := tokenizer.TokenSliceSpan(toks)
	if !ok {
		return ""
	}
	start := int(span.Start.Offset) - int(l.Span.Start.Offset)
	end := int(span.End.Offset) - int(l.Span.Start.Offset)
	if start < 0 || end > len(l.Raw) || start > end {
		return ""
	}
	return l.Raw[start:end]
}

func (l *Line) ConsumeRemainingText() string {
	text := l.SliceInputEnclosingTokens(l.Tokens[l.Cursor:]...)
	l.Cursor = len(l.Tokens)
	return text
}
