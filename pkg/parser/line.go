package parser

import (
	"slices"
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

type LineFeed interface {
	EmitNonEmptyLine() Line
	// PeekNonEmptyLine added to defensively check for unexpected closing markers
	// without consuming them so that upstream can check them
	PeekNonEmptyLine() Line
	// LastEmittedLineEnd added to track full span of the statement on error (and happy) paths
	// This was neccessary because downstream callers can emit arbitrary amount of lines
	// before control flow is returned
	LastEmittedLineEnd() tokenizer.Pos
}

type Line struct {
	Span       tokenizer.SourceSpan
	actualLine string

	Leading  []ast.Comment
	Trailing []ast.Comment

	Tokens []tokenizer.Token
	cursor int
}

func LineFromText(s string) Line {
	stream := stream.NewTokenStream(s)
	toks := stream.ConsumeUntilType(tokenizer.NEWLINE)
	span, _ := tokenizer.TokenSliceSpan(toks)
	return Line{
		Tokens:     toks,
		Span:       span,
		actualLine: s,
	}
}

func (p *Parser) skipBlankLines() {
	for p.stream.AssertType(tokenizer.NEWLINE) {
		p.stream.Emit()
	}
}

func (p *Parser) EmitNonEmptyLine() Line {
	p.skipBlankLines()
	leading := p.dumpTrivia()
	l := p.readLine()
	l.Leading = leading
	l.Trailing = p.dumpTrivia()
	return l
}

// readLine leaves the newline pending and collected comments on the stream.
func (p *Parser) readLine() Line {
	toks := p.stream.ConsumeUntilType(tokenizer.NEWLINE)
	p.stream.EmitCommentToks()
	if len(toks) == 0 {
		pos := p.stream.PeekTokenAt(0).Span.Start
		return Line{Span: tokenizer.SourceSpan{Start: pos, End: pos}}
	}
	return p.lineFromTokens(toks)
}

func (p *Parser) lineFromTokens(toks []tokenizer.Token) Line {
	span, _ := tokenizer.TokenSliceSpan(toks)
	return Line{
		Tokens:     toks,
		Span:       span,
		actualLine: p.stream.SliceInput(span.Start.Offset, span.End.Offset),
	}
}

// PeekNonEmptyLine looks past blank lines without advancing either cursor.
func (p *Parser) PeekNonEmptyLine() Line {
	var toks []tokenizer.Token
	for i := 0; ; i++ {
		tok := p.stream.PeekTokenAt(i)
		if tok.Type == tokenizer.NEWLINE && len(toks) == 0 {
			continue
		}
		if tok.Type == tokenizer.NEWLINE || tok.Type == tokenizer.EOF {
			break
		}
		toks = append(toks, tok)
	}
	return p.lineFromTokens(toks)
}

func (p *Parser) LastEmittedLineEnd() tokenizer.Pos {
	return p.stream.LastSemanticToken().EndPos()
}

func (l *Line) IsEmpty() bool {
	return len(l.Tokens) == 0
}

func (l *Line) Remaining() int {
	return max(0, len(l.Tokens)-l.cursor)
}

func (l *Line) AssertEnd() bool {
	return l.Remaining() == 0
}

// PeekAt returns the idx-th token from the current cursor.
// Returns EOF if the line is empty, or EOL at the line terminator for out-of-range indexes.
func (l *Line) PeekAt(idx int) tokenizer.Token {
	if len(l.Tokens) == 0 {
		return tokenizer.Token{Type: tokenizer.EOF}
	}
	target := l.cursor + idx
	if target < 0 || target >= len(l.Tokens) {
		return tokenizer.Token{Type: tokenizer.EOL, Span: tokenizer.SourceSpan{
			Start: l.Span.End, End: l.Span.End,
		}}
	}
	return l.Tokens[target]
}

func (l *Line) Peek() tokenizer.Token {
	return l.PeekAt(0)
}

func (l *Line) PeekTokenAt(idx int) tokenizer.Token {
	return l.PeekAt(idx)
}

func (l *Line) Emit() tokenizer.Token {
	tok := l.PeekAt(0)
	if l.cursor < len(l.Tokens) {
		l.cursor++
	}
	return tok
}

func (l *Line) Prev() tokenizer.Token {
	if l.cursor <= 0 || l.cursor-1 >= len(l.Tokens) {
		return tokenizer.Token{}
	}
	return l.Tokens[l.cursor-1]
}

func (l *Line) Assert(target tokenizer.Token) bool {
	next := l.PeekAt(0)
	if next.Type != target.Type {
		return false
	}
	if target.Literal != "" && next.Literal != target.Literal {
		return false
	}
	return true
}

func (l *Line) AssertType(targetType tokenizer.TokenType) bool {
	return l.PeekAt(0).Type == targetType
}

func (l *Line) AssertAny(targets ...tokenizer.Token) bool {
	return slices.ContainsFunc(targets, l.Assert)
}

func (l *Line) AssertAnyType(targetTypes ...tokenizer.TokenType) bool {
	return slices.ContainsFunc(targetTypes, l.AssertType)
}

func (l *Line) AssertKW(kw keyword.KeywordKind) bool {
	return keyword.Classify(l.PeekAt(0).Literal) == kw
}

func (l *Line) AssertSeq(seq []tokenizer.Token) bool {
	for i, t := range seq {
		next := l.PeekAt(i)
		if next.Type != t.Type {
			return false
		}
		if t.Literal != "" && next.Literal != t.Literal {
			return false
		}
	}
	return true
}

func (l *Line) AssertTypeSeq(seq ...tokenizer.TokenType) bool {
	for i, t := range seq {
		if l.PeekAt(i).Type != t {
			return false
		}
	}
	return true
}

func (l *Line) TryConsumeIdent(target string) (tokenizer.Token, bool) {
	if l.Peek().Literal == target {
		return l.Emit(), true
	}
	return tokenizer.Token{}, false
}

func (l *Line) TryConsumeType(targetType tokenizer.TokenType) (tokenizer.Token, bool) {
	if l.AssertType(targetType) {
		return l.Emit(), true
	}
	return tokenizer.Token{}, false
}

func (l *Line) TryConsumeKW(kw keyword.KeywordKind) (tokenizer.Token, bool) {
	if l.AssertKW(kw) {
		return l.Emit(), true
	}
	return tokenizer.Token{}, false
}

func (l *Line) ConsumeUntilType(targetTypes ...tokenizer.TokenType) []tokenizer.Token {
	var toks []tokenizer.Token
	for l.Remaining() > 0 && !l.AssertAnyType(targetTypes...) {
		toks = append(toks, l.Emit())
	}
	return toks
}

func (l *Line) SliceInputEnclosingTokens(toks ...tokenizer.Token) string {
	if len(toks) == 0 {
		return ""
	}
	span, ok := tokenizer.TokenSliceSpan(toks)
	if !ok {
		return ""
	}
	start := int(span.Start.Offset) - int(l.Span.Start.Offset)
	end := int(span.End.Offset) - int(l.Span.Start.Offset)
	if start < 0 || end > len(l.actualLine) || start > end {
		return ""
	}
	return l.actualLine[start:end]
}

func (l *Line) StringifyRemaining() string {
	if l.cursor >= len(l.Tokens) {
		return ""
	}
	remainingStartAt := int(l.Tokens[l.cursor].Span.Start.Offset) - int(l.Span.Start.Offset)
	if remainingStartAt < 0 || remainingStartAt > len(l.actualLine) {
		return ""
	}
	return l.actualLine[remainingStartAt:]
}

// IsDiagramStart compares the first 2 tokens of the line against @start*.
func (l *Line) IsDiagramStart() bool {
	return l.AssertTypeSeq(tokenizer.AT, tokenizer.IDENTIFIER) &&
		strings.HasPrefix(l.PeekAt(1).Literal, "start")
}

func (l *Line) IsDiagramEnd() bool {
	return l.AssertTypeSeq(tokenizer.AT, tokenizer.IDENTIFIER) &&
		strings.HasPrefix(l.PeekAt(1).Literal, "end")
}

func (l *Line) IsStyleTagEnd() bool {
	return l.AssertTypeSeq(tokenizer.LANGLE, tokenizer.SLASH, tokenizer.IDENTIFIER, tokenizer.RANGLE) && l.PeekAt(2).Literal == "style"
}
