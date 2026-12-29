package parser

import (
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

// LineFeed includes blank lines. PeekLine and EmitLine return false at EOF.
// Peeking leaves trivia untouched. Emitting consumes the terminating newline.
type LineFeed interface {
	PeekLine() (stream.Line, bool)
	EmitLine() (stream.Line, bool)
	SliceInput(start, end uint) string
}

func (p *Parser) skipBlankLines() {
	for p.stream.AssertType(tokenizer.NEWLINE) {
		p.stream.Emit()
	}
}
