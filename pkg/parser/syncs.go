package parser

import "yur4uwe/pac/pkg/tokenizer"

func (p *Parser) atStatementEnd() bool {
	return p.stream.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF, tokenizer.RBRACE) || p.isEndMarker()
}

func (p *Parser) syncToLineOrBlockEnd() {
	for !p.atStatementEnd() {
		p.stream.Emit()
	}
}

func (p *Parser) syncToBlockStart() []tokenizer.Token {
	var consumed []tokenizer.Token
	for !p.stream.AssertAnyType(
		tokenizer.NEWLINE,
		tokenizer.EOF,
		tokenizer.LBRACE,
	) && !p.isEndMarker() {
		consumed = append(consumed, p.stream.Emit())
	}
	return consumed
}

func (p *Parser) syncToNoteBody() []tokenizer.Token {
	var consumed []tokenizer.Token
	for !p.stream.AssertAnyType(
		tokenizer.NEWLINE,
		tokenizer.EOF,
	) && !p.isEndMarker() {
		if p.stream.AssertType(tokenizer.COLON) && p.stream.PeekTokenAt(1).Type != tokenizer.COLON {
			break
		}
		consumed = append(consumed, p.stream.Emit())
	}
	return consumed
}

// Stream statements own recovery. Leave closing markers for the enclosing loop.
func (p *Parser) syncOnError(err *error) {
	if *err != nil {
		p.syncToLineOrBlockEnd()
	}
}
