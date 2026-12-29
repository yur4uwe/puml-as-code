package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseDirective(l *stream.Line) (ast.Statement, error) {
	exclTok, _ := l.TryConsumeType(tokenizer.EXCLAMATION)
	dirNameTok := l.Peek()
	if dirNameTok.Type != tokenizer.IDENTIFIER {
		return nil, NewParserError(dirNameTok, "Expected directive name")
	}
	if !areAdjacent(exclTok, dirNameTok) {
		return nil, NewParserError(dirNameTok, "Expected directive name right after !")
	}

	if strings.HasPrefix(dirNameTok.Literal, "include") {
		dir, err := parseIncludeDirective(l)
		if err != nil {
			return nil, err
		}
		return dir, nil
	}

	return nil, NewParserError(dirNameTok, "directives other than '!include' are unsupported at the moment")
}

func parseIncludeDirective(l *stream.Line) (*ast.IncludeDirective, error) {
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
	if _, ok := l.TryConsumeType(tokenizer.EXCLAMATION); ok && !l.AssertEnd() {
		dir.Tag = l.Emit().Literal
		if !l.AssertEnd() {
			return nil, NewParserError(l.Peek(), "Unexpected tokens after include tag")
		}
	}

	return dir, nil
}
