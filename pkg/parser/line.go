package parser

import (
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

// LineFeed includes blank lines. PeekLine and EmitLine return the zero Line at EOF.
// Peeking leaves trivia untouched. Emitting consumes the terminating newline.
type LineFeed interface {
	PeekLine() stream.Line
	EmitLine() stream.Line
	SliceInput(start, end uint) string
	LastSemanticTokenEnd() tokenizer.Pos
}

type lineFeedWithTrivia interface {
	LineFeed
	DumpCollectedTrivia() []tokenizer.Token
}

func (p *Parser) skipBlankLines() {
	for p.stream.AssertType(tokenizer.NEWLINE) {
		p.stream.Emit()
	}
}
