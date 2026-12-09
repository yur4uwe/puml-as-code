package parser

import (
	"strings"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/tokenizer"
)

func (p *Parser) parseStyleBlock(line *Line, feed LineFeed) (*ast.StyleBlock, error) {
	langle := line.Emit() // get the '<'
	line.Emit()           // consume 'style'
	rangle := line.Emit() // consume '>'
	blockMarkerSpan := tokenizer.SpanEnclosing(langle, rangle)

	unclBlkErr := ast.NewUnclosedBlockError("<style>", "</style>")

	styleBlock := &ast.StyleBlock{
		RAngle: rangle.Span.Start,
	}

	l := *line
	for {
		if l.Remaining() > 0 {
			if l.IsStyleTagEnd() {
				styleBlock.LAngle = l.Emit().Span.Start
				break
			}

			start := l.Peek().Span.Start
			var stmnt ast.Statement
			var err error
			switch {
			case l.AssertType(tokenizer.EXCLAMATION):
				stmnt, err = parseDirectiveL(&l)
			case l.PeekAt(l.Remaining()-1).Type == tokenizer.LBRACE:
				stmnt, err = p.parseStyleRule(&l, feed)
			default:
				err = NewParserError(l.Peek(), "undefined declaration")
			}
			span := tokenizer.SourceSpan{Start: start, End: feed.LastEmittedLineEnd()}
			if err != nil {
				stmnt = &ast.BadStatement{
					Diagnostic: p.ast.RecordError(err, span, stmnt),
				}
			}
			stmnt.SetMetadata(span, l.Leading, l.Trailing)
			styleBlock.Statements = append(styleBlock.Statements, stmnt)
		}

		if next := feed.PeekNonEmptyLine(); next.IsDiagramEnd() || next.IsEmpty() {
			falseToken := tokenizer.Token{
				Type:    tokenizer.IDENTIFIER,
				Literal: "<style>",
				Span:    blockMarkerSpan,
			}
			return nil, WrapParserError(falseToken, unclBlkErr)
		}
		l = feed.EmitNonEmptyLine()
	}

	return styleBlock, nil
}

func parseStyleSelectors(l *Line) ([]string, error) {
	// LBRACE is canonocal syntax but leave newline for error recovery
	toks := l.ConsumeUntilType(tokenizer.LBRACE, tokenizer.NEWLINE)
	if len(toks) == 0 {
		return nil, NewParserError(l.Peek(), "empty selector in style rule")
	}
	selectors := []string{}

	var selectorBuilder strings.Builder
	for _, t := range toks {
		if t.Type == tokenizer.COMMA {
			if selectorBuilder.Len() == 0 {
				return nil, NewParserError(t, "empty selector in style rule")
			}
			selectors = append(selectors, selectorBuilder.String())
			selectorBuilder.Reset()
		} else {
			selectorBuilder.WriteString(t.Literal)
		}
	}

	lastTok := toks[len(toks)-1]
	if selectorBuilder.Len() == 0 {
		return nil, NewParserError(lastTok, "empty selector in style rule")
	}
	selectors = append(selectors, selectorBuilder.String())
	selectorBuilder.Reset()
	return selectors, nil
}

// parseStyleRule expects valid rule to parse validated by caller
func (p *Parser) parseStyleRule(currL *Line, feed LineFeed) (*ast.StyleRule, error) {
	currentRule := &ast.StyleRule{}

	sel, err := parseStyleSelectors(currL)
	if err != nil {
		return nil, err
	}

	currentRule.Selectors = sel

	lbraceTok := currL.Emit()
	currentRule.LBrace = lbraceTok.Span.Start

	unclosedBlockErr := ast.NewUnclosedBlockError("style rule", "}")

statementLoop:
	for {
		peekL := feed.PeekNonEmptyLine()
		if peekL.IsStyleTagEnd() || peekL.IsDiagramEnd() || peekL.IsEmpty() {
			return nil, unclosedBlockErr
		}

		l := feed.EmitNonEmptyLine()

		var stmnt ast.Statement
		var err error
		switch {
		case l.AssertType(tokenizer.RBRACE):
			rbraceTok := l.Emit()
			currentRule.RBrace = rbraceTok.Span.Start
			break statementLoop
		case l.AssertType(tokenizer.EXCLAMATION):
			stmnt, err = parseDirectiveL(&l)
		case l.PeekAt(l.Remaining()-1).Type == tokenizer.LBRACE:
			stmnt, err = p.parseStyleRule(&l, feed)
		case l.AssertType(tokenizer.IDENTIFIER):
			// By elimination: it is a style declaration
			propertyNameTok := l.Emit()
			l.TryConsumeType(tokenizer.COLON)

			toks := l.ConsumeUntilType(tokenizer.SEMICOLON, tokenizer.NEWLINE)
			if len(toks) == 0 {
				err = NewParserError(l.Peek(), "expected value after style declaration")
				break
			}

			val := l.SliceInputEnclosingTokens(toks...)
			l.TryConsumeType(tokenizer.SEMICOLON)
			stmnt = &ast.StyleDeclaration{
				Property: propertyNameTok.Literal,
				Value:    val,
			}
		default:
			err = NewParserError(l.Peek(), "expected style property name or rule selector")
		}
		span := tokenizer.SourceSpan{Start: l.Span.Start, End: feed.LastEmittedLineEnd()}
		if err != nil {
			stmnt = &ast.BadStatement{
				Diagnostic: p.ast.RecordError(err, span, stmnt),
			}
		}
		stmnt.SetMetadata(span, l.Leading, l.Trailing)
		currentRule.Statements = append(currentRule.Statements, stmnt)
	}

	return currentRule, nil
}
