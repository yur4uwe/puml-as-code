package parser

import (
	"strconv"
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseSprite(l Line, feed LineFeed) (*ast.Sprite, error) {
	if _, ok := l.TryConsumeIdent("sprite"); !ok {
		return nil, NewParserErrorf(l.Peek(), "expected 'sprite' keyword, got: %s(%s)", l.Peek().Type, l.Peek().Literal)
	}

	sprite := &ast.Sprite{}

	if t, ok := l.TryConsumeType(tokenizer.DOLLAR); ok {
		sprite.Name.Span.Start = t.Span.Start
	} // unfortunately the $ isn't required

	if ident, ok := l.TryConsumeType(tokenizer.IDENTIFIER); !ok {
		return nil, NewParserErrorf(l.Peek(), "expected identifier for a sprite, got: %s(%s)", l.Peek().Type, l.Peek().Literal)
	} else if sprite.Name.Span.Start.IsZero() {
		sprite.Name = ast.IdentFromToken(ident)
	} else {
		sprite.Name.Literal = ident.Literal
		sprite.Name.Span.End = ident.Span.End
	}

	var err error
	nextTok := l.Peek()
	switch nextTok.Type {
	case tokenizer.LANGLE: // svg body
		sprite.Body, err = parseSVG(l, feed)
	case tokenizer.LBRACE: // literal raw bytes
		sprite.Body, err = parseRasterBytes(&l, feed)
	case tokenizer.LBRACKET: // encoded image
		sprite.Body, err = parseEncoded(&l)
	default:
		err = NewParserErrorf(nextTok, "unexpected token in sprite body parsing, expected any of: '<', '[' or '{', got: %s(%s)", nextTok.Type, nextTok.Literal)
	}
	if err != nil {
		return nil, err
	}

	return sprite, nil
}

func parseSVG(l Line, feed LineFeed) (*ast.SpriteSVG, error) {
	opener := []tokenizer.Token{unamb(tokenizer.LANGLE), ident("svg")}
	if !l.AssertSeq(opener) {
		return nil, NewParserError(l.Peek(), "failed to match svg opening sequence")
	}

	start := l.Peek()
	closer := []tokenizer.Token{
		unamb(tokenizer.LANGLE),
		unamb(tokenizer.SLASH),
		ident("svg"),
		unamb(tokenizer.RANGLE),
	}

	var markup strings.Builder
	previousEndLine := start.Span.Start.Line
	for line := l; ; line = feed.EmitNonEmptyLine() {
		lineStart := line.Peek()
		for ; previousEndLine < lineStart.Span.Start.Line; previousEndLine++ {
			markup.WriteByte('\n')
		}

		for line.Remaining() >= len(closer) {
			if line.AssertSeq(closer) {
				end := line.PeekAt(len(closer) - 1)
				markup.WriteString(line.SliceInputEnclosingTokens(lineStart, end))
				return &ast.SpriteSVG{Markup: ast.Ident{
					Literal: markup.String(),
					Span:    tokenizer.SpanEnclosing(start, end),
				}}, nil
			}
			line.Emit()
		}

		lineEnd := line.Tokens[len(line.Tokens)-1]
		markup.WriteString(line.SliceInputEnclosingTokens(lineStart, lineEnd))
		previousEndLine = lineEnd.Span.End.Line
		if next := feed.PeekNonEmptyLine(); next.IsEmpty() || next.IsDiagramEnd() {
			break
		}
	}
	return nil, ast.NewUnclosedBlockError("svg sprite", "</svg>")
}

func parseEncoded(l *Line) (*ast.SpriteEncoded, error) {
	b := &ast.SpriteEncoded{}
	headerOpener := l.Emit() // guaranteed '['
	if sizeTok, ok := l.TryConsumeType(tokenizer.IDENTIFIER); !ok {
		return nil, NewParserErrorf(l.Peek(), "expected size identifier, got: %s(%s)", l.Peek().Type, l.Peek().Literal)
	} else {
		sizeInts := strings.SplitN(sizeTok.Literal, "x", 2)
		if len(sizeInts) != 2 {
			return nil, NewParserError(sizeTok, "the size must be of form '15x15'")
		}
		width, err := strconv.Atoi(sizeInts[0])
		if err != nil {
			return nil, WrapParserError(sizeTok, err)
		}
		height, err := strconv.Atoi(sizeInts[1])
		if err != nil {
			return nil, WrapParserError(sizeTok, err)
		}

		b.Width = width
		b.Height = height
	}
	if _, ok := l.TryConsumeType(tokenizer.SLASH); !ok {
		return nil, NewParserErrorf(l.Peek(), "expected slash to divide size and gray level, got: %s(%s)", l.Peek().Type, l.Peek().Literal)
	}
	if grayLevel, ok := l.TryConsumeType(tokenizer.IDENTIFIER); !ok {
		return nil, NewParserErrorf(l.Peek(), "expected gray level identifier, got: %s(%s)", l.Peek().Type, l.Peek().Literal)
	} else {
		before, after, found := strings.Cut(grayLevel.Literal, "z")
		if !found {
			return nil, NewParserError(grayLevel, "malformed gray level")
		} else if len(after) > 0 { // for later error message tuning
			return nil, NewParserError(grayLevel, "malformed gray level")
		}

		level, err := strconv.Atoi(before)
		if err != nil {
			return nil, WrapParserError(grayLevel, err)
		}

		switch level {
		case 4, 8, 16:
			// valid levels
		default:
			return nil, NewParserErrorf(grayLevel, "invalid gray level integer, expected 4, 8 or 16, got: %d", level)
		}

		b.GrayLevel = level
	}
	headerCloser, ok := l.TryConsumeType(tokenizer.RBRACKET)
	if !ok {
		return nil, ast.NewUnclosedBlockError("encoded sprite header", "]")
	}
	b.HeaderSpan = tokenizer.SpanEnclosing(headerOpener, headerCloser)

	if l.Remaining() == 0 {
		return nil, NewParserError(l.Peek(), "missing payload")
	}

	encodedStart := l.Peek()
	if encodedStart.Type != tokenizer.IDENTIFIER {
		return nil, NewParserErrorf(l.Peek(), "unexpected token after encoded image header, got %s(%s)", encodedStart.Type, encodedStart.Literal)
	}
	encoded := l.StringifyRemaining()
	encodedEnd := l.Prev()
	b.Data = ast.Ident{
		Literal: encoded,
		Span:    tokenizer.SpanEnclosing(encodedStart, encodedEnd),
	}
	return b, nil
}

func parseRasterBytes(l *Line, feed LineFeed) (*ast.SpriteLiteral, error) {
	opener := l.Emit()
	b := &ast.SpriteLiteral{}
	spriteWidth := -1
	for {
		if next := feed.PeekNonEmptyLine(); next.IsDiagramEnd() || next.IsEmpty() {
			return nil, ast.NewUnclosedBlockError("raster sprite body", "}")
		}
		line := feed.EmitNonEmptyLine()
		if closer, ok := line.TryConsumeType(tokenizer.RBRACE); ok {
			b.Span = tokenizer.SpanEnclosing(opener, closer)
			break
		}
		if len(line.Tokens) > 1 {
			return nil, NewParserError(line.Tokens[1], "too many tokens on raster line")
		}
		if !line.AssertAnyType(tokenizer.IDENTIFIER, tokenizer.NUMBER) {
			return nil, NewParserErrorf(line.Peek(), "unexpected token on literal raster sprite, should only consist of identifiers, got: %s(%s)", line.Peek().Type, line.Peek().Literal)
		}
		rowTok := line.Emit()
		row := rowTok.Literal
		if spriteWidth == -1 {
			spriteWidth = len(row)
		} else if len(row) > spriteWidth {
			row = row[:spriteWidth]
			// we should put a warning here
		}
		if strings.ContainsFunc(row, func(r rune) bool {
			isDigit := r >= '0' && r <= '9'
			isHex := (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
			return !isDigit && !isHex
		}) {
			return nil, NewParserErrorf(rowTok, "unexpected rune in raster row: %s", row)
		}
		b.Rows = append(b.Rows, row)
	}
	return b, nil
}
