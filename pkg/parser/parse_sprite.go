package parser

import (
	"strconv"
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func parseSprite(ts *stream.TokenStream) (*ast.Sprite, error) {
	if tok, ok := ts.TryConsume(ident("sprite")); !ok {
		syncToLineOrBlockEnd(ts)
		return nil, NewParserErrorf(tok, "expected 'sprite' keyword, got: %s(%s)", tok.Type, tok.Literal)
	}

	dollar, prefixed := ts.TryConsumeType(tokenizer.DOLLAR)
	name, ok := ts.TryConsumeType(tokenizer.IDENTIFIER)
	if !ok {
		syncToLineOrBlockEnd(ts)
		return nil, NewParserErrorf(name, "expected identifier for a sprite, got: %s(%s)", name.Type, name.Literal)
	}
	sprite := &ast.Sprite{Name: ast.IdentFromToken(name)}
	if prefixed {
		sprite.Name.Span.Start = dollar.Span.Start
	}

	var err error
	nextTok := ts.PeekAt(0)
	switch nextTok.Type {
	case tokenizer.LANGLE: // svg body
		sprite.Body, err = parseSVG(ts)
	case tokenizer.LBRACE: // literal raw bytes
		sprite.Body, err = parseRasterBytes(ts)
	case tokenizer.LBRACKET: // encoded image
		sprite.Body, err = parseEncoded(ts)
	default:
		err = NewParserErrorf(nextTok, "unexpected token in sprite body parsing, expected any of: '<', '[' or '{', got: %s(%s)", nextTok.Type, nextTok.Literal)
	}
	if err != nil {
		syncToLineOrBlockEnd(ts)
		return nil, err
	}
	if err := consumeStatementEnd(ts); err != nil {
		return nil, err
	}

	return sprite, nil
}

func parseSVG(ts *stream.TokenStream) (*ast.SpriteSVG, error) {
	opener := []tokenizer.Token{unamb(tokenizer.LANGLE), ident("svg")}
	if !ts.AssertSeq(opener) {
		return nil, NewParserError(ts.PeekAt(0), "failed to match svg opening sequence")
	}

	start := ts.PeekAt(0)
	closer := []tokenizer.Token{
		unamb(tokenizer.LANGLE),
		unamb(tokenizer.SLASH),
		ident("svg"),
		unamb(tokenizer.RANGLE),
	}

	for !ts.AssertSeq(closer) {
		if ts.AssertType(tokenizer.EOF) {
			return nil, ast.NewUnclosedBlockError("svg sprite", "</svg>")
		}
		if ts.Emit().Type == tokenizer.NEWLINE && isEndMarker(ts) {
			return nil, ast.NewUnclosedBlockError("svg sprite", "</svg>")
		}
	}
	var end tokenizer.Token
	for range closer {
		end = ts.Emit()
	}
	return &ast.SpriteSVG{Markup: ast.Ident{
		Literal: ts.SliceInputEnclosingTokens(start, end),
		Span:    tokenizer.SpanEnclosing(start, end),
	}}, nil
}

func parseEncoded(ts *stream.TokenStream) (*ast.SpriteEncoded, error) {
	b := &ast.SpriteEncoded{}
	headerOpener := ts.Emit() // guaranteed '['
	if sizeTok, ok := ts.TryConsumeType(tokenizer.IDENTIFIER); !ok {
		return nil, NewParserErrorf(sizeTok, "expected size identifier, got: %s(%s)", sizeTok.Type, sizeTok.Literal)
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
	if tok, ok := ts.TryConsumeType(tokenizer.SLASH); !ok {
		return nil, NewParserErrorf(tok, "expected slash to divide size and gray level, got: %s(%s)", tok.Type, tok.Literal)
	}
	if grayLevel, ok := ts.TryConsumeType(tokenizer.IDENTIFIER); !ok {
		return nil, NewParserErrorf(grayLevel, "expected gray level identifier, got: %s(%s)", grayLevel.Type, grayLevel.Literal)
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
	headerCloser, ok := ts.TryConsumeType(tokenizer.RBRACKET)
	if !ok {
		return nil, ast.NewUnclosedBlockError("encoded sprite header", "]")
	}
	b.HeaderSpan = tokenizer.SpanEnclosing(headerOpener, headerCloser)

	if ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
		return nil, NewParserError(ts.PeekAt(0), "missing payload")
	}

	encodedStartTok := ts.PeekAt(0)
	if encodedStartTok.Type != tokenizer.IDENTIFIER {
		return nil, NewParserErrorf(encodedStartTok, "unexpected token after encoded image header, got %s(%s)", encodedStartTok.Type, encodedStartTok.Literal)
	}
	encoded := ts.ReadUntilNewline()
	encodedEnd := ts.LastSemanticTokenEnd()
	b.Data = ast.Ident{
		Literal: encoded,
		Span: tokenizer.SourceSpan{
			Start: encodedStartTok.Span.Start,
			End:   encodedEnd,
		},
	}
	return b, nil
}

func parseRasterBytes(ts *stream.TokenStream) (*ast.SpriteLiteral, error) {
	opener := ts.Emit()
	b := &ast.SpriteLiteral{}
	spriteWidth := -1
	if !ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
		return nil, NewParserError(ts.PeekAt(0), "expected newline after raster sprite opener")
	}
	for {
		for ts.AssertType(tokenizer.NEWLINE) {
			ts.Emit()
		}
		if ts.AssertType(tokenizer.EOF) || isEndMarker(ts) {
			return nil, ast.NewUnclosedBlockError("raster sprite body", "}")
		}
		if closer, ok := ts.TryConsumeType(tokenizer.RBRACE); ok {
			b.Span = tokenizer.SpanEnclosing(opener, closer)
			break
		}
		rowTok := ts.Emit()
		if !ts.AssertAnyType(tokenizer.NEWLINE, tokenizer.EOF) {
			return nil, NewParserError(ts.PeekAt(0), "too many tokens on raster line")
		}
		if rowTok.Type != tokenizer.IDENTIFIER && rowTok.Type != tokenizer.NUMBER {
			return nil, NewParserErrorf(rowTok, "unexpected token on literal raster sprite, should only consist of identifiers, got: %s(%s)", rowTok.Type, rowTok.Literal)
		}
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
