package parser

import (
	"errors"
	"fmt"
	"log"
	"strconv"

	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func unamb(tok tokenizer.TokenType) tokenizer.Token {
	return tokenizer.Token{Type: tok}
}

func ident(literal string) tokenizer.Token {
	return tokenizer.Token{Type: tokenizer.IDENTIFIER, Literal: literal}
}

type Parser struct {
	ast         *ast.Diagram
	stream      *stream.TokenStream
	separator   string
	Dialect     dialect.Dialect
	TargetID    string
	IsBoundless bool
}

type parsingContext struct {
	separator   string
	dialect     dialect.Dialect
	diagnostics *ast.DiagnosticList
}

func (p *Parser) context() parsingContext {
	return parsingContext{
		separator:   p.separator,
		dialect:     p.Dialect,
		diagnostics: &p.ast.Diagnostics,
	}
}

func NewParser(d dialect.Dialect) *Parser {
	return &Parser{
		Dialect:   d,
		ast:       &ast.Diagram{},
		separator: ".",
	}
}

func (p *Parser) WithTargetID(targetID string) *Parser {
	p.TargetID = targetID
	return p
}

func (p *Parser) Parse(input string) (*ast.Diagram, error) {
	if p.Dialect == nil {
		return nil, errors.New("dialect not initialized")
	}

	p.ast = &ast.Diagram{}
	p.stream = stream.NewTokenStream(input)
	p.separator = "."

	var startBound *ast.DiagramBound
	if !p.IsBoundless {
		// Initial blockNum is -1 so that the first block is 0-indexed
		blockNum := -1
		for {
			l := p.stream.EmitLine()
			if l.IsEOF() {
				if blockNum == -1 {
					return nil, errors.New("no diagrams found")
				}
				return nil, fmt.Errorf("diagram block %s not found, file has %d blocks", p.TargetID, blockNum+1)
			}
			if !isStartMarker(l) {
				p.stream.DumpCollectedTrivia()
				continue
			}

			blockNum++

			var err error
			startBound, err = readStartBound(&l)
			if err != nil {
				return nil, err
			}
			span, _ := tokenizer.TokenSliceSpan(l.Tokens)
			startBound.SetMetadata(span, nil, p.dumpTrivia())

			if p.TargetID == "" {
				break
			}

			num, err := strconv.Atoi(p.TargetID)
			if err == nil {
				// We have numerical ID which means order of the block in the file
				if num != blockNum {
					continue
				} else {
					break
				}
			}

			// Otherwise, we have a named ID which have to match
			if p.TargetID == startBound.ID {
				break
			}
		}

		p.ast.Statements = append(p.ast.Statements, startBound)
		p.ast.Name = startBound.DiagramName()
	}

	for {
		p.skipBlankLines()
		if p.stream.AssertType(tokenizer.EOF) {
			if !p.IsBoundless {
				eofTok := p.stream.Emit()
				err := WrapParserError(eofTok, stream.ErrUnexpectedEOF)
				p.ast.Diagnostics.RecordError(err, eofTok.Span, nil)
			}
			break
		}

		markTok := p.stream.PeekAt(0)
		leading := p.dumpTrivia()
		closerEncountered := !p.IsBoundless && isEndMarker(p.stream)
		var stmt ast.Statement
		var err error
		if closerEncountered {
			l := p.stream.EmitLine()
			stmt, err = readEndBounds(&l)
		} else {
			stmt, err = p.parseDiagramStatement()
		}
		span := tokenizer.SourceSpan{
			Start: markTok.Span.Start,
			End:   p.stream.LastSemanticTokenEnd(),
		}
		if err != nil {
			stmt = badStatement(err, span, &p.ast.Diagnostics)
		}
		stmt.SetMetadata(span, leading, p.dumpTrivia())
		p.ast.Statements = append(p.ast.Statements, stmt)
		if closerEncountered {
			if endBound, ok := stmt.(*ast.DiagramBound); ok && endBound.Type != startBound.Type {
				err := errors.New("types of starting and ending markers don't match")
				p.ast.Diagnostics.RecordError(err, endBound.NodeSpan, endBound)
			}
			break
		}
	}

	if p.TargetID == "" {
		// Keep searching for the next diagram start marker
		// User might not know about discarded blocks
		for {
			l := p.stream.EmitLine()
			if l.IsEOF() {
				break
			}
			p.stream.DumpCollectedTrivia()
			if isStartMarker(l) {
				log.Printf("warning: discarded diagram block at %s and all following blocks\n", l.Span)
				break
			}
		}
	}

	if p.ast.HasErrors() {
		return p.ast, p.ast.Diagnostics
	}
	return p.ast, nil
}

func isEntityKeyword(kw keyword.KeywordKind) bool {
	switch kw {
	case keyword.Class, keyword.Interface, keyword.Struct, keyword.Abstract, keyword.Enum, keyword.Annotation, keyword.Record, keyword.Dataclass, keyword.Exception, keyword.Protocol, keyword.Entity:
		return true
	default:
		return false
	}
}

func parseCommonPrefix(feed lineFeedWithTrivia, ctx parsingContext) (ast.Statement, error) {
	l := feed.PeekLine()
	tok := l.Peek()
	if tok.Type == tokenizer.EXCLAMATION {
		l := feed.EmitLine()
		return parseDirective(&l)
	}
	if mapTokenToVisibility(tok.Type) != ast.VisibilityUnknown {
		next := l.PeekAt(1)
		if next.Type == tokenizer.IDENTIFIER && isEntityKeyword(keyword.Classify(next.Literal)) {
			return parseEntity(feed, ctx.separator, ctx.dialect, ctx.diagnostics)
		}
	}
	if tok.Type == tokenizer.IDENTIFIER || tok.Type == tokenizer.STRING {
		return disambiguateIdent(feed, ctx)
	}
	return nil, nil
}

func (p *Parser) parseDiagramStatement() (ast.Statement, error) {
	if p.stream.AssertSeq([]tokenizer.Token{unamb(tokenizer.LANGLE), ident("style"), unamb(tokenizer.RANGLE)}) {
		block, err := parseStyleBlock(p.stream, &p.ast.Diagnostics)
		if err != nil {
			return nil, err
		}
		return block, nil
	}
	ctx := p.context()
	if stmt, err := parseCommonPrefix(p.stream, ctx); err != nil || stmt != nil {
		return stmt, err
	}
	kw := keyword.Classify(p.stream.PeekAt(0).Literal)
	switch kw {
	case keyword.Hide, keyword.Show, keyword.Remove, keyword.Restore:
		l := p.stream.EmitLine()
		return parseVisibilityCommand(&l)
	case keyword.Direction:
		if p.stream.PeekAt(1).Literal == "to" {
			l := p.stream.EmitLine()
			return parseDiagDirection(&l)
		}
	case keyword.Set:
		l := p.stream.EmitLine()
		cmd, err := parseSetCommand(l)
		if err != nil {
			return nil, err
		}
		if cmd.Key == "separator" {
			p.separator = cmd.Value
			if p.separator == "none" {
				p.separator = ""
			}
		}
		return cmd, nil
	case keyword.Sprite:
		sprite, err := parseSprite(p.stream)
		if err != nil {
			return nil, err
		}
		return sprite, nil
	case keyword.Skinparam:
		return parseSkinparamRoot(p.stream, &p.ast.Diagnostics)
	case keyword.Title:
		block, err := parseLayoutStatement(p.stream)
		if err != nil {
			return nil, err
		}
		p.ast.Title = block.Text
		return block, nil
	case keyword.Scale:
		l := p.stream.EmitLine()
		cmd, err := parseScale(l)
		if err != nil {
			return nil, err
		}
		return cmd, nil
	}
	return parseCommonKeyword(p.stream, ctx, kw)
}

func parseContainerStatement(feed lineFeedWithTrivia, ctx parsingContext) (ast.Statement, error) {
	if stmt, err := parseCommonPrefix(feed, ctx); err != nil || stmt != nil {
		return stmt, err
	}
	l := feed.PeekLine()
	kw := keyword.Classify(l.Peek().Literal)
	if kw == keyword.Skinparam && l.PeekAt(1).Type == tokenizer.LBRACE {
		return parseSkinparamRoot(feed, ctx.diagnostics)
	}
	return parseCommonKeyword(feed, ctx, kw)
}

func parseCommonKeyword(feed lineFeedWithTrivia, ctx parsingContext, kw keyword.KeywordKind) (ast.Statement, error) {
	if isEntityKeyword(kw) {
		return parseEntity(feed, ctx.separator, ctx.dialect, ctx.diagnostics)
	}
	switch kw {
	case keyword.Header, keyword.Footer, keyword.Legend, keyword.Caption, keyword.Direction:
		block, err := parseLayoutStatement(feed)
		if err != nil {
			return nil, err
		}
		return block, nil
	case keyword.Package, keyword.Together, keyword.Folder, keyword.Frame, keyword.Rectangle, keyword.Cloud, keyword.Database, keyword.Namespace, keyword.Node:
		return parseContainer(feed, ctx)
	case keyword.Note:
		return parseNote(feed, ctx.separator, ctx.diagnostics)
	case keyword.Circle, keyword.Diamond, keyword.Metaclass, keyword.Stereotype:
		l := feed.EmitLine()
		return nil, NewParserError(l.Peek(), "unimplemented entity keyword handling")
	}
	l := feed.EmitLine()
	return nil, NewParserError(l.Peek(), "Unexpected token")
}
