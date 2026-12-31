package parser

import (
	"fmt"
	"strconv"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func mapTokenToDirection(tok tokenizer.Token) ast.DirectionKind {
	switch tok.Literal {
	case "left":
		return ast.DirectionLeft
	case "right":
		return ast.DirectionRight
	case "top":
		return ast.DirectionTop
	case "bottom":
		return ast.DirectionBottom
	default:
		return ast.DirectionUnknown
	}
}

func parseRelationship(l *stream.Line, separator string, diagnostics *ast.DiagnosticList) (*ast.Relationship, error) {
	lhs, err := parseTargetRef(l, separator)
	if err != nil {
		return nil, err
	}
	rel := &ast.Relationship{LHS: lhs}
	rel.MultLHS = parseCardinality(l, diagnostics, rel)
	rel.Arrow, err = parseArrow(l)
	if err != nil {
		return nil, err
	}
	rel.MultRHS = parseCardinality(l, diagnostics, rel)
	if !l.AssertAnyType(tokenizer.IDENTIFIER, tokenizer.STRING) {
		return nil, NewParserError(l.Peek(), "Expected identifier or string after relationship")
	}
	rel.RHS, err = parseTargetRef(l, separator)
	if err != nil {
		return nil, err
	}
	if l.AssertType(tokenizer.HASH) {
		rel.Style, err = parseRelationshipStyle(l)
		if err != nil {
			return nil, err
		}
	}
	if _, ok := l.TryConsumeType(tokenizer.COLON); ok {
		rel.Label = l.ConsumeRemainingText()
	} else if l.AssertType(tokenizer.RBRACE) {
		return nil, NewParserError(l.Peek(), "closing brace must start a new line")
	} else if !l.AssertEnd() {
		return nil, NewParserError(l.Peek(), "Expected newline or colon after relationship")
	}
	return rel, nil
}

func parseCardinality(l *stream.Line, diagnostics *ast.DiagnosticList, rel *ast.Relationship) ast.Cardinality {
	tok, ok := l.TryConsumeType(tokenizer.STRING)
	if !ok {
		return ast.Cardinality{}
	}
	card, err := ast.ParseCardinality(tok.Literal)
	if err != nil {
		diagnostics.RecordInfo(fmt.Errorf("incorrect multiplicity syntax: %w", err), tok.Span, rel)
	}
	return card
}

func parseRelationshipStyle(l *stream.Line) (*ast.RelationshipStyle, error) {
	style := &ast.RelationshipStyle{}
	style.Span.Start = l.Emit().Span.Start // #
	defer func() { style.Span.End = l.Prev().Span.End }()

	tok := l.Peek()
	if !l.AssertAnyType(tokenizer.IDENTIFIER, tokenizer.NUMBER) {
		return nil, NewParserErrorf(tok, "unexpected token in style declaration: %s(%s)", tok.Type, tok.Literal)
	}

	switch tok.Literal {
	case "back", "line", "text":
	default:
		style.LineColor = ast.FromToken(l.Emit())
		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			return style, nil
		}
	}

	for {
		target, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
		if !ok {
			return nil, NewParserErrorf(l.Peek(), "unexpected token describing relationship colorable target: %s(%s)", target.Type, target.Literal)
		}

		switch target.Literal {
		case "line":
			if _, ok := l.TryConsumeType(tokenizer.DOT); !ok {
				break
			}
			if !l.AssertType(tokenizer.IDENTIFIER) {
				return nil, NewParserError(l.Peek(), "unexpected token describing line style")
			}
			name := l.Emit()
			ls, err := ast.LineStyleString(name.Literal)
			if err != nil {
				return nil, WrapParserError(name, err)
			}
			style.LineStyle = ls
			if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); ok {
				continue
			}
		case "text":
		default:
			return nil, NewParserErrorf(target, "unexpected value for color target specifier: %s", target.Literal)
		}

		if _, ok := l.TryConsumeType(tokenizer.COLON); !ok {
			return nil, NewParserError(l.Peek(), "missing colon after specified color target")
		}

		expr, err := parseColorExpr(l)
		if err != nil {
			return nil, err
		}

		if target.Literal == "text" {
			style.TextColor = expr
		} else {
			style.LineColor = expr
		}

		if _, ok := l.TryConsumeType(tokenizer.SEMICOLON); !ok {
			return style, nil
		}
	}
}

func parseArrow(l *stream.Line) (ast.Arrow, error) {
	first := l.Peek()
	if !isRelStartArrow(first) {
		return ast.Arrow{}, NewParserError(first, "Unexpected token at the start of relationship definition")
	}
	var arrow ast.Arrow

	if !l.AssertAnyType(tokenizer.DOT, tokenizer.DASH) {
		head := l.Emit()
		switch head.Type {
		case tokenizer.LANGLE:
			if pipe, ok := l.TryConsumeType(tokenizer.PIPE); ok {
				head = pipe
			}
		case tokenizer.LPAREN:
			if _, ok := l.TryConsumeType(tokenizer.RPAREN); !ok {
				return ast.Arrow{}, NewParserError(l.Peek(), "Expected ')' for lollipop interface")
			}
		}
		arrow.Left = rune(head.Literal[0])
	}

	if !l.AssertAnyType(tokenizer.DOT, tokenizer.DASH) {
		return ast.Arrow{}, NewParserError(l.Peek(), "Unexpected token as the relationship body")
	}

	body := l.Peek()
	arrow.Body = rune(body.Literal[0])
	for l.AssertType(body.Type) {
		l.Emit()
		arrow.BodyCount++
	}

	// Attributes and direction may appear in either order, between body runs.
	if l.AssertType(tokenizer.LBRACKET) || l.AssertKW(keyword.Direction) {
		if arrow.Left == '(' {
			return ast.Arrow{}, NewParserError(l.Peek(), "Lollipop interface cannot contain attributes or direction")
		}
		for range 2 {
			switch {
			case arrow.Style == nil && l.AssertType(tokenizer.LBRACKET):
				style, err := parseArrowAttributes(l)
				if err != nil {
					return ast.Arrow{}, err
				}
				arrow.Style = &style
			case arrow.Direction == ast.DirectionUnknown && l.AssertKW(keyword.Direction):
				dir := l.Emit()
				switch dir.Literal {
				case "left", "l", "le":
					arrow.Direction = ast.DirectionLeft
				case "right", "r", "ri":
					arrow.Direction = ast.DirectionRight
				case "up", "u":
					arrow.Direction = ast.DirectionTop
				case "down", "d", "do":
					arrow.Direction = ast.DirectionBottom
				default:
					return ast.Arrow{}, NewParserError(dir, "Unexpected direction in relationship")
				}
			}
		}
		if !l.AssertType(body.Type) {
			return ast.Arrow{}, NewParserError(l.Peek(), "Unexpected token in body relationship definition")
		}
		for l.AssertType(body.Type) {
			l.Emit()
			arrow.BodyCount++
		}
		if l.AssertType(tokenizer.LBRACKET) || l.AssertKW(keyword.Direction) {
			return ast.Arrow{}, NewParserError(l.Peek(), "Cannot separate direction and attributes with a body token")
		}
	}

	tok := l.Peek()
	switch tok.Type {
	case tokenizer.DOT, tokenizer.DASH:
		return ast.Arrow{}, NewParserError(tok, "Different body type runes in relationship")
	case tokenizer.PIPE:
		l.Emit()
		if _, ok := l.TryConsumeType(tokenizer.RANGLE); !ok {
			return ast.Arrow{}, NewParserError(tok, "Expected '|>' after relationship")
		}
		arrow.Right = '|'
	case tokenizer.LPAREN:
		if arrow.Style != nil || arrow.Direction != ast.DirectionUnknown {
			return ast.Arrow{}, NewParserError(tok, "Lollipop interface cannot contain direction or attributes")
		}
		if arrow.Left == '(' {
			return ast.Arrow{}, NewParserError(tok, "Cannot have double headed lollipop interface")
		}
		l.Emit()
		if _, ok := l.TryConsumeType(tokenizer.RPAREN); !ok {
			return ast.Arrow{}, NewParserError(l.Peek(), "Expected ')' for lollipop relationship")
		}
		arrow.Right = '('
	case tokenizer.IDENTIFIER:
		if next := l.PeekAt(1); next.Type == body.Type || next.Type == tokenizer.LBRACKET {
			return ast.Arrow{}, NewParserError(tok, "Unexpected identifier in relationship definition, did you mean to write a direction?")
		}
		if tok.Literal == "x" || tok.Literal == "o" {
			arrow.Right = rune(l.Emit().Literal[0])
		}
	case tokenizer.RANGLE, tokenizer.LBRACE, tokenizer.ASTERISK, tokenizer.HASH, tokenizer.PLUS, tokenizer.CARET:
		arrow.Right = rune(l.Emit().Literal[0])
	}
	arrow.Span = tokenizer.SourceSpan{Start: first.Span.Start, End: l.Prev().Span.End}
	return arrow, nil
}

func parseArrowAttributes(l *stream.Line) (style ast.ArrowStyle, err error) {
	style = ast.ArrowStyle{}
	style.Span.Start = l.Emit().Span.Start // [
	for {
		tok := l.Peek()
		switch tok.Type {
		case tokenizer.EOL, tokenizer.EOF, tokenizer.RBRACE:
			return style, NewParserError(tok, "unexpected line terminator while parsing arrow attributes")
		case tokenizer.RBRACKET:
			style.Span.End = l.Emit().Span.End
			return style, nil
		case tokenizer.COMMA:
			return style, NewParserError(tok, "unexpected comma in arrow attributes")
		case tokenizer.HASH:
			l.Emit()
			if !l.AssertAnyType(tokenizer.IDENTIFIER, tokenizer.NUMBER) {
				return style, NewParserError(l.Peek(), "expected color token in arrow attribute")
			}
			style.LineColor = ast.FromToken(l.Emit())
		case tokenizer.IDENTIFIER:
			l.Emit()
			if tok.Literal == "thickness" {
				if _, ok := l.TryConsumeType(tokenizer.EQUALS); !ok {
					return style, NewParserError(l.Peek(), "expected '=' after 'thickness'")
				}
				if !l.AssertType(tokenizer.NUMBER) {
					return style, NewParserError(l.Peek(), "expected a number to describe thickness")
				}
				num := l.Emit()
				thickness, err := strconv.Atoi(num.Literal)
				if err != nil {
					return style, WrapParserError(num, err)
				}
				style.Thickness = thickness
			} else {
				ls, err := ast.LineStyleString(tok.Literal)
				if err != nil {
					return style, NewParserErrorf(tok, "unexpected identifier in arrow attributes: %s", tok.Literal)
				}
				style.LineStyle = ls
			}
		default:
			return style, NewParserError(tok, "unexpected arrow attribute")
		}
		if _, ok := l.TryConsumeType(tokenizer.COMMA); !ok && !l.AssertType(tokenizer.RBRACKET) {
			return style, NewParserError(l.Peek(), "expected an attribute terminator")
		}
	}
}
