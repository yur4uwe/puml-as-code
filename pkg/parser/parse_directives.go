package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseDirectiveL(l *Line) (ast.Statement, error) {
	exclTok, _ := l.TryConsumeType(tokenizer.EXCLAMATION)
	dirNameTok := l.Peek()
	if dirNameTok.Type != tokenizer.IDENTIFIER {
		return nil, NewParserError(dirNameTok, "Expected directive name")
	}
	if !areAdjacent(exclTok, dirNameTok) {
		return nil, NewParserError(dirNameTok, "Expected directive name right after !")
	}

	if strings.HasPrefix(dirNameTok.Literal, "include") {
		return parseIncludeDirectiveL(l)
	}

	return nil, NewParserError(dirNameTok, "directives other than '!include' are unsupported at the moment")
}

func (p *Parser) parseDirective() (stmt ast.Statement, err error) {
	defer p.syncOnError(&err)
	tokExcl := p.stream.Emit()
	directiveNameTok := p.stream.PeekTokenAt(0)
	if directiveNameTok.Type != tokenizer.IDENTIFIER {
		return nil, NewParserError(p.stream.PeekTokenAt(0), "Expected directive name")
	}

	if !areAdjacent(tokExcl, directiveNameTok) {
		return nil, NewParserError(directiveNameTok, "Expected directive name right after !")
	}

	if strings.HasPrefix(directiveNameTok.Literal, "include") {
		return p.parseIncludeDirective()
	}

	return nil, NewParserError(directiveNameTok, "directives other than '!include' are unsupported at the moment")
}

func parseIncludeDirectiveL(l *Line) (*ast.IncludeDirective, error) {
	nameTok := l.Emit()
	var kind ast.IncludeKind
	switch nameTok.Literal {
	case "include_many":
		kind = ast.IncludeMany
	case "include_once", "include":
		kind = ast.IncludeOnce
	default:
		return nil, NewParserError(nameTok, "Unknown include directive")
	}

	dir := &ast.IncludeDirective{
		Kind: kind,
	}

	filePathToks := l.ConsumeUntilType(tokenizer.EXCLAMATION)
	dir.Path = l.SliceInputEnclosingTokens(filePathToks...)
	if l.AssertType(tokenizer.EXCLAMATION) {
		l.Emit() // consume '!'
		// Id or order must be a single token
		if !l.AssertEnd() {
			lastDirTok := l.Emit()
			dir.Tag = lastDirTok.Literal
		}
	}

	return dir, nil
}

func (p *Parser) parseIncludeDirective() (*ast.IncludeDirective, error) {
	tok := p.stream.Emit()
	var kind ast.IncludeKind
	switch tok.Literal {
	case "include_many":
		kind = ast.IncludeMany
	case "include_once", "include":
		kind = ast.IncludeOnce
	default:
		return nil, NewParserError(tok, "Unknown include directive")
	}

	dir := &ast.IncludeDirective{
		Kind: kind,
	}

	filePathToks := p.stream.ConsumeUntilType(tokenizer.NEWLINE, tokenizer.EXCLAMATION)
	dir.Path = p.stream.SliceInputEnclosingTokens(filePathToks...)
	if p.stream.AssertType(tokenizer.EXCLAMATION) {
		p.stream.Emit() // consume '!'
		// Id or order must be a single token
		if !p.stream.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
			lastDirTok := p.stream.Emit()
			dir.Tag = lastDirTok.Literal
		}
	}

	return dir, nil
}
