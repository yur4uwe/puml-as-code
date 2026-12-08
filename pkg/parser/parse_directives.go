package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseDirectiveL(l *Line) (ast.Statement, error) {
	exclTok, _ := l.TryConsumeType(tokenizer.EXCLAMATION)
	dirNameTok, _ := l.TryConsumeType(tokenizer.IDENTIFIER)
	if !areAdjacent(exclTok, dirNameTok) {
		return nil, NewParserError(dirNameTok, "Expected directive name right after !")
	}

	if strings.HasPrefix(dirNameTok.Literal, "include") {
		return parseIncludeDirectiveL(l, dirNameTok)
	}

	return nil, NewParserError(dirNameTok, "directives other than '!include' are unsupported at the moment")
}

func (p *Parser) parseDirective(tokExcl tokenizer.Token) (ast.Statement, error) {
	directiveNameTok, ok := p.stream.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		return nil, NewParserError(p.stream.PeekTokenAt(0), "Expected directive name")
	}

	if directiveNameTok.Span.Start.Offset != tokExcl.Span.Start.Offset+1 {
		return nil, NewParserError(directiveNameTok, "Expected directive name right after !")
	}

	if strings.HasPrefix(directiveNameTok.Literal, "include") {
		return p.parseIncludeDirective(directiveNameTok)
	}

	return nil, NewParserError(directiveNameTok, "directives other than '!include' are unsupported at the moment")
}

func parseIncludeDirectiveL(l *Line, nameTok tokenizer.Token) (*ast.IncludeDirective, error) {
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

	filePathToks := l.ConsumeUntilType(tokenizer.NEWLINE, tokenizer.EXCLAMATION)
	dir.Path = l.SliceInputEnclosingTokens(filePathToks...)
	if l.AssertType(tokenizer.EXCLAMATION) {
		l.Emit() // consume '!'
		// Id or order must be a single token
		if !l.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
			lastDirTok := l.Emit()
			dir.Tag = lastDirTok.Literal
		}
	}

	return dir, nil
}

func (p *Parser) parseIncludeDirective(tok tokenizer.Token) (*ast.IncludeDirective, error) {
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
