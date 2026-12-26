package parser

import (
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func (p *Parser) recoverTrailingTokens(statements *[]ast.Statement) {
	if p.atStatementEnd() {
		return
	}
	start := p.stream.PeekAt(0).Span.Start
	p.syncToLineOrBlockEnd()
	span := tokenizer.SourceSpan{Start: start, End: p.stream.PeekRawTokenAt(0).Span.Start}
	p.stream.EmitCommentToks()
	bad := &ast.BadStatement{}
	bad.SetMetadata(span, nil, p.dumpTrivia())
	bad.Diagnostic = p.ast.RecordErrorMessage(span, bad, "unexpected tokens after statement")
	*statements = append(*statements, bad)
}

func (p *Parser) atStatementEnd() bool {
	return p.stream.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF, tokenizer.RBRACE) || isEndMarker(p.stream)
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
		p.syncToLineOrBlockEnd()
	}
}
