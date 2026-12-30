package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func parseVisibilityCommand(l *stream.Line) (*ast.VisibilityCommand, error) {
	cmd := &ast.VisibilityCommand{}
	blameTok := l.Emit()
	switch keyword.Classify(blameTok.Literal) {
	case keyword.Hide:
		cmd.Kind = ast.VisibilityCMDHide
	case keyword.Show:
		cmd.Kind = ast.VisibilityCMDShow
	case keyword.Remove:
		cmd.Kind = ast.VisibilityCMDRemove
	case keyword.Restore:
		cmd.Kind = ast.VisibilityCMDRestore
	default:
		panic("visibility command: unreachable")
	}
	if l.AssertEnd() {
		return nil, NewParserError(blameTok, "empty target for visibility command")
	}
	cmd.Target = l.ConsumeRemainingText()
	return cmd, nil
}

func parseDiagDirection(l *stream.Line) (*ast.DirectionCommand, error) {
	var to string
	cmd := &ast.DirectionCommand{}

	dirTok := l.Emit()
	switch dirTok.Literal {
	case "left":
		to = "right"
		cmd.Direction = ast.LeftToRightDirection
	case "top":
		to = "bottom"
		cmd.Direction = ast.TopToBottomDirection
	default:
		return nil, NewParserError(dirTok, "unexpected direction for diagram orientation statement")
	}

	expectedSeq := [...]string{"to", to, "direction"}

	for _, token := range expectedSeq {
		if _, ok := l.TryConsumeIdent(token); ok {
			continue
		}

		return nil, NewParserError(l.Peek(), "Unexpected diagram direction modifier")
	}

	if !l.AssertEnd() {
		return nil, NewParserError(l.Peek(), "Unexpected tokens after direction command")
	}

	return cmd, nil
}

func isDecimalInt(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func extractScaleTokens(l *stream.Line) (lhs, sep, rhs string, err error) {
	first := l.Emit()
	switch first.Type {
	case tokenizer.DOT:
		n := l.Emit()
		if n.Type != tokenizer.NUMBER || !isDecimalInt(n.Literal) {
			return "", "", "", NewParserError(n, "Expected digits after leading dot")
		}
		return "." + n.Literal, "", "", nil
	case tokenizer.IDENTIFIER:
		// The lexer can attach either or both dimensions to 'x'.
		var ok bool
		lhs, rhs, ok = strings.Cut(first.Literal, "x")
		if !ok || !isDecimalInt(lhs) {
			return "", "", "", NewParserError(first, "Expected number after scale")
		}
		sep = "x"
	case tokenizer.NUMBER:
		lhs = first.Literal
		next := l.Peek()
		switch next.Type {
		case tokenizer.ASTERISK, tokenizer.SLASH:
			sep = l.Emit().Literal
		case tokenizer.IDENTIFIER:
			if digits, ok := strings.CutPrefix(next.Literal, "x"); ok {
				l.Emit()
				sep, rhs = "x", digits
			}
		}
	default:
		return "", "", "", NewParserError(first, "Expected number after scale")
	}

	if sep != "" {
		operand := l.Prev()
		if rhs == "" {
			operand = l.Emit()
			rhs = operand.Literal
		}
		if !isDecimalInt(rhs) {
			return "", "", "", NewParserError(operand, "Expected integer after separator")
		}
	}
	return lhs, sep, rhs, nil
}

func parseScale(l stream.Line) (*ast.ScaleCommand, error) {
	l.Emit() // scale
	_, isMax := l.TryConsumeIdent("max")
	first := l.Peek()
	lhs, sep, rhs, err := extractScaleTokens(&l)
	if err != nil {
		return nil, err
	}
	var unit string
	if tok := l.Peek(); tok.Type == tokenizer.IDENTIFIER && (tok.Literal == "width" || tok.Literal == "height") {
		unit = l.Emit().Literal
	}
	if !l.AssertEnd() {
		return nil, NewParserError(l.Peek(), "Unexpected tokens after scale command")
	}

	whole, fraction, decimal := strings.Cut(lhs, ".")
	switch {
	case whole != "" && !isDecimalInt(whole), fraction != "" && !isDecimalInt(fraction):
		return nil, NewParserError(first, "Expected decimal number after scale")
	case isMax && decimal:
		return nil, NewParserError(first, "Cannot use decimals with 'max'")
	case isMax && sep == "/":
		return nil, NewParserError(first, "Cannot use fractions with 'max'")
	case isMax && sep == "" && unit == "":
		return nil, NewParserError(first, "Expected a unit or box with 'max'")
	case decimal && sep != "":
		return nil, NewParserError(first, "Expected integer before separator")
	case unit != "" && (sep != "" || whole == ""):
		return nil, NewParserError(l.Prev(), "Unexpected unit after scale factor")
	}

	// Only non-integral standalone factors like 1.50 are split in the AST.
	if unit == "" && whole != "" && strings.Trim(fraction, "0") != "" {
		lhs, sep, rhs = whole, ".", fraction
	}
	return &ast.ScaleCommand{IsMax: isMax, Lhs: lhs, Sep: sep, Rhs: rhs, Unit: unit}, nil
}

func parseSetCommand(l stream.Line) (*ast.SetCommand, error) {
	if _, ok := l.TryConsumeIdent("set"); !ok {
		return nil, NewParserError(l.Peek(), "expected 'set' identifier")
	}
	keyTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		return nil, NewParserError(l.Peek(), "expected identifier after set")
	}
	if l.AssertEnd() {
		return nil, NewParserError(keyTok, "empty value for set command")
	}

	dirVal := l.ConsumeRemainingText()

	return &ast.SetCommand{
		Key:   keyTok.Literal,
		Value: dirVal,
	}, nil
}

func parseLayoutAlignmentToken(tok tokenizer.Token, blockKind ast.TextBlockKind) (horiz string, vert string, isAlign bool) {
	switch strings.ToLower(tok.Literal) {
	case "left", "right", "center":
		return strings.ToLower(tok.Literal), "", true
	case "top", "bottom":
		isAlign = true
		if blockKind != ast.BlockLegend {
			isAlign = false
		}
		return "", strings.ToLower(tok.Literal), isAlign
	default:
		return "", "", false
	}
}

func parseLayoutStatement(feed LineFeed) (*ast.TextBlock, error) {
	l := feed.EmitLine()
	first := l.Emit()
	kwTok := first
	hasAlignment := keyword.Classify(first.Literal) == keyword.Direction
	if hasAlignment {
		switch keyword.Classify(l.Peek().Literal) {
		case keyword.Header, keyword.Footer, keyword.Legend, keyword.Title, keyword.Caption:
			kwTok = l.Emit()
		default:
			return nil, NewParserError(first, "Unexpected token after direction")
		}
	}
	kind := mapKwTokToTextBlockKind(keyword.Classify(kwTok.Literal))
	block := &ast.TextBlock{Kind: kind}
	if hasAlignment {
		if kind == ast.BlockTitle || kind == ast.BlockCaption {
			return nil, NewParserError(first, "title and caption alignment are not supported")
		}
		h, v, ok := parseLayoutAlignmentToken(first, kind)
		if !ok {
			if v != "" {
				return nil, NewParserError(first, "Vertical alignment only supported for legend")
			}
			return nil, NewParserError(first, "Invalid alignment")
		}
		block.HorizontalAlignment = h
		block.VerticalAlignment = v
	}

	for kind != ast.BlockTitle && kind != ast.BlockCaption && !l.AssertEnd() {
		tok := l.Peek()
		h, v, ok := parseLayoutAlignmentToken(tok, kind)
		if !ok {
			break
		}
		if h != "" {
			if block.HorizontalAlignment != "" {
				return nil, NewParserError(tok, "Horizontal alignment already set")
			}
			block.HorizontalAlignment = h
		} else {
			if block.VerticalAlignment != "" {
				return nil, NewParserError(tok, "Vertical alignment already set")
			}
			block.VerticalAlignment = v
		}
		l.Emit()
	}
	if !l.AssertEnd() {
		block.Text = l.ConsumeRemainingText()
		return block, nil
	}

	body, err := parseTextBlockBody(feed, kwTok, l.Span.End.Offset)
	if err != nil {
		return nil, err
	}
	block.Text = body
	return block, nil
}

func parseTextBlockBody(feed LineFeed, kwTok tokenizer.Token, start uint) (string, error) {
	closer := "end " + kwTok.Literal
	end := start
	for {
		line := feed.PeekLine()
		if line.IsEOF() {
			return "", WrapParserError(kwTok, ast.NewUnclosedBlockError(kwTok.Literal, closer))
		}
		if len(line.Tokens) == 2 && isEndMarker(&line) {
			marker := "@" + line.Tokens[1].Literal
			err := ast.NewUnclosedBlockError(kwTok.Literal, closer)
			return "", NewParserErrorf(kwTok, "%w before %s; a standalone %s ends the diagram", err, marker, marker)
		}
		feed.EmitLine()
		if tokenizer.MatchTokenLine(line.Tokens, closer) {
			body := feed.SliceInput(start, end)
			return strings.TrimSuffix(strings.TrimSuffix(body, "\n"), "\r"), nil
		}
		end = line.Span.End.Offset
	}
}
