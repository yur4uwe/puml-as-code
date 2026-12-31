package parser

import (
	"errors"
	"fmt"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

type ParserError struct {
	Err  error
	Span tokenizer.SourceSpan
}

func (e ParserError) Error() string {
	return fmt.Sprintf("parser: %v at %d:%d", e.Err, e.Span.Start.Line, e.Span.Start.Col)
}

func (e ParserError) Unwrap() error {
	return e.Err
}

func NewParserError(tok tokenizer.Token, message string) error {
	return ParserError{Err: errors.New(message), Span: tok.Span}
}

func NewParserErrorAtIdent(id ast.Ident, message string) error {
	return ParserError{Err: errors.New(message), Span: id.Span}
}

func NewParserErrorAt(span tokenizer.SourceSpan, message string) error {
	return ParserError{Err: errors.New(message), Span: span}
}

func NewParserErrorf(tok tokenizer.Token, format string, args ...any) error {
	return ParserError{Err: fmt.Errorf(format, args...), Span: tok.Span}
}

func WrapParserError(tok tokenizer.Token, err error) error {
	return ParserError{Err: err, Span: tok.Span}
}

// Keep the full span on the recovery node, but highlight the offending syntax.
func diagnosticSpan(err error, fallback tokenizer.SourceSpan) tokenizer.SourceSpan {
	var perr ParserError
	if errors.As(err, &perr) {
		return perr.Span
	}
	return fallback
}

func badStatement(err error, span tokenizer.SourceSpan, diagnostics *ast.DiagnosticList) *ast.BadStatement {
	bad := &ast.BadStatement{}
	bad.Diagnostic = diagnostics.RecordError(err, diagnosticSpan(err, span), bad)
	return bad
}

func badMember(err error, span tokenizer.SourceSpan, diagnostics *ast.DiagnosticList) *ast.BadMember {
	bad := &ast.BadMember{}
	bad.Diagnostic = diagnostics.RecordError(err, diagnosticSpan(err, span), bad)
	return bad
}
