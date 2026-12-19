package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func parseVisibilityCommand(l *Line) (*ast.VisibilityCommand, error) {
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
	if l.Remaining() == 0 {
		return nil, NewParserError(blameTok, "empty target for visibility command")
	}
	cmd.Target = l.StringifyRemaining()
	return cmd, nil
}

func parseDiagDirection(l *Line) (*ast.DirectionCommand, error) {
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

	if l.Remaining() > 0 {
		return nil, NewParserError(l.Peek(), "Unexpected tokens after direction command")
	}

	return cmd, nil
}

func isDecimalInt(s string) bool {
	return s != "" && strings.Trim(s, "0123456789") == ""
}

func extractScaleTokens(l *Line) (lhs, sep, rhs string, err error) {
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

func parseScale(l Line) (*ast.ScaleCommand, error) {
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

func parseSetCommand(l Line) (*ast.SetCommand, error) {
	if _, ok := l.TryConsumeIdent("set"); !ok {
		return nil, NewParserError(l.Peek(), "expected 'set' identifier")
	}
	keyTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		return nil, NewParserError(l.Peek(), "expected identifier after set")
	}
	if l.Remaining() == 0 {
		return nil, NewParserError(keyTok, "empty value for set command")
	}

	dirVal := l.StringifyRemaining()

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

func (p *Parser) parseLayoutStatement() (block *ast.TextBlock, err error) {
	defer p.syncOnError(&err)
	first := p.stream.Emit()
	kwTok := first
	hasAlignment := keyword.Classify(first.Literal) == keyword.Direction
	if hasAlignment {
		switch keyword.Classify(p.stream.PeekTokenAt(0).Literal) {
		case keyword.Header, keyword.Footer, keyword.Legend, keyword.Title, keyword.Caption:
			kwTok = p.stream.Emit()
		default:
			return nil, NewParserError(first, "Unexpected token after direction")
		}
	}
	blockKind := mapKwTokToTextBlockKind(keyword.Classify(kwTok.Literal))
	block = &ast.TextBlock{Kind: blockKind}
	if hasAlignment {
		if blockKind == ast.BlockTitle || blockKind == ast.BlockCaption {
			return nil, NewParserError(first, "title and caption alignment are not supported")
		}
		h, v, ok := parseLayoutAlignmentToken(first, blockKind)
		if !ok {
			if v != "" {
				return nil, NewParserError(first, "Vertical alignment only supported for legend")
			}
			return nil, NewParserError(first, "Invalid alignment")
		}
		block.HorizontalAlignment = h
		block.VerticalAlignment = v
	}

	// Consume any trailing alignment modifiers on the opener line (e.g. "legend top left", "header center")
	for !p.stream.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
		peekTok := p.stream.PeekTokenAt(0)
		h, v, isAlign := parseLayoutAlignmentToken(peekTok, blockKind)
		if !isAlign {
			break
		}
		if blockKind == ast.BlockTitle || blockKind == ast.BlockCaption {
			break // For them, any tokens on the same line are text
		}
		if h != "" {
			if block.HorizontalAlignment != "" {
				return nil, NewParserError(peekTok, "Horizontal alignment already set")
			}
			block.HorizontalAlignment = h
		} else if v != "" {
			if block.VerticalAlignment != "" {
				return nil, NewParserError(peekTok, "Vertical alignment already set")
			}
			block.VerticalAlignment = v
		}
		p.stream.Emit()
	}

	lineContentToks := p.stream.ConsumeUntilType(tokenizer.NEWLINE)

	var body string
	if len(lineContentToks) == 0 {
		// --- MULTI-LINE BLOCK FORM ---
		if !p.stream.HasCloserBeforeBoundary("end", kwTok.Literal) {
			return nil, WrapParserError(kwTok, ast.NewUnclosedBlockError(kwTok.Literal, "end "+kwTok.Literal))
		}
		body, err = p.stream.ConsumeTextBlock("end", kwTok.Literal)
		if err != nil {
			return nil, WrapParserError(kwTok, ast.NewUnclosedBlockError(kwTok.Literal, "end "+kwTok.Literal))
		}
	} else {
		// --- SINGLE-LINE INLINE FORM ---
		body = p.stream.SliceInputEnclosingTokens(lineContentToks...)
	}

	block.Text = body
	if blockKind == ast.BlockTitle {
		p.ast.Title = block.Text
	}
	return block, nil
}
