package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func parseNote(feed LineFeed, separator string, diagnostics *ast.DiagnosticList) (*ast.Note, error) {
	l := feed.EmitLine()
	openerKeyword := l.Emit()
	note := &ast.Note{}
	text, isInlineAlias := l.TryConsumeType(tokenizer.STRING)
	if isInlineAlias {
		note.Text = strings.Trim(text.Literal, "\"")
		if !l.AssertKW(keyword.Alias) {
			return nil, NewParserError(l.Peek(), "expected alias keyword after note text")
		}
	}

	tok := l.Peek()
	if tok.Type != tokenizer.IDENTIFIER {
		return nil, NewParserError(tok, "unexpected token in note definition")
	}
	switch class := keyword.Classify(tok.Literal); class {
	case keyword.Direction:
		if err := parseDirectedNote(&l, note, separator, diagnostics); err != nil {
			return nil, err
		}
	case keyword.Position:
		if tok.Literal != "on" {
			return nil, NewParserError(tok, "unexpected identifier after 'note'")
		}
		l.Emit()
		link, ok := l.TryConsumeIdent("link")
		if !ok {
			return nil, NewParserError(link, "expected 'link' after 'note on'")
		}
		note.Target = &ast.TargetRef{Name: ast.IdentFromToken(link)}
		note.Kind = ast.NoteLink
	case keyword.Alias:
		l.Emit()
		if !l.AssertType(tokenizer.IDENTIFIER) {
			return nil, NewParserError(l.Peek(), "expected identifier after alias keyword")
		}
		note.Kind = ast.NoteAlias
		note.Identifier = parseQualifiedName(&l, separator)
	default:
		return nil, NewParserErrorf(tok, "expected direction (left, right etc.), position or alias (as) after 'note', got %s", class.String())
	}

	if hash, ok := l.TryConsumeType(tokenizer.HASH); ok {
		color, err := parseColorExpr(&l)
		if err != nil {
			return nil, err
		}
		note.Style = &ast.NoteStyle{
			Span:       tokenizer.SourceSpan{Start: hash.Span.Start, End: l.Prev().Span.End},
			Background: color,
		}
	}

	if !l.AssertEnd() {
		if isInlineAlias {
			return nil, NewParserError(l.Peek(), "unexpected tokens after inline alias note")
		}
		if note.Kind == ast.NoteAlias {
			return nil, NewParserError(l.Peek(), "expected newline after alias note declaration")
		}
		if _, ok := l.TryConsumeType(tokenizer.COLON); !ok {
			return nil, NewParserError(l.Peek(), "expected ':' or newline after note definition")
		}
		note.Text = l.ConsumeRemainingText()
	} else {
		if isInlineAlias {
			return note, nil
		}

		body, err := parseTextBlockBody(feed, openerKeyword, l.Span.End.Offset)
		if err != nil {
			return nil, err
		}
		note.Text = body
	}

	return note, nil
}

func parseDirectedNote(l *stream.Line, note *ast.Note, separator string, diagnostics *ast.DiagnosticList) error {
	dirTok := l.Emit()
	note.Kind = ast.NoteRelative
	note.Direction = mapTokenToDirection(dirTok)

	if !l.AssertKW(keyword.Position) {
		if l.AssertType(tokenizer.IDENTIFIER) {
			return NewParserError(l.Peek(), "unexpected identifier after direction")
		}
		return nil
	}

	relativeTok := l.Emit()
	if !l.AssertAnyType(tokenizer.IDENTIFIER, tokenizer.STRING) {
		return NewParserError(l.Peek(), "expected identifier for target")
	}

	target, err := parseTargetRef(l, separator)
	if err != nil {
		return err
	}

	note.Target = &target
	if relativeTok.Literal == "on" {
		if !strings.EqualFold(target.EntityName(), "link") {
			return NewParserError(relativeTok, "unexpected identifier for a note link target")
		}
		note.Kind = ast.NoteLink
		err := NewParserErrorf(dirTok, "direction %q is ignored for note on links", dirTok.Literal)
		diagnostics.RecordDiagnostic(&ast.Diagnostic{
			Severity: ast.SeverityWarning,
			Message:  err.Error(),
			Err:      err,
			Span:     dirTok.Span,
			Node:     note,
		})
	}
	return nil
}
