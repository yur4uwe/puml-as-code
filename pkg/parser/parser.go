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
	Dialect     dialect.Dialect
	TargetID    string
	IsBoundless bool
}

func NewParser(d dialect.Dialect) *Parser {
	return &Parser{
		Dialect: d,
		ast:     &ast.Diagram{},
	}
}

func (p *Parser) WithTargetID(targetID string) *Parser {
	p.TargetID = targetID
	return p
}

func (p *Parser) moveToDiagStart() error {
	if p.isStartMarker() {
		return nil
	}
	// find the target diagram start marker
	for tok := p.stream.Emit(); tok.Type != tokenizer.EOF; tok = p.stream.Emit() {
		if tok.Type != tokenizer.NEWLINE {
			continue
		}
		if p.isStartMarker() {
			return nil
		}
	}

	return stream.ErrUnexpectedEOF
}

func (p *Parser) Parse(input string) (*ast.Diagram, error) {
	if p.Dialect == nil {
		return nil, errors.New("dialect not initialized")
	}

	p.ast = &ast.Diagram{}
	p.stream = stream.NewTokenStream(input)

	var startBound *ast.DiagramBound
	if !p.IsBoundless {
		// Initial blockNum is -1 so that the first block is 0-indexed
		blockNum := -1
		for {
			l := p.EmitNonEmptyLine()
			if l.IsEmpty() {
				if blockNum == -1 {
					return nil, errors.New("no diagrams found")
				}
				return nil, fmt.Errorf("diagram block %s not found, file has %d blocks", p.TargetID, blockNum+1)
			}
			if !l.IsDiagramStart() {
				continue
			}

			blockNum++

			var err error
			startBound, err = readStartBound(&l)
			if err != nil {
				return nil, err
			}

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
		l := p.PeekNonEmptyLine()
		if l.IsEmpty() {
			if !p.IsBoundless {
				eofDiagnst := &ast.Diagnostic{
					ID:      len(p.ast.Diagnostics),
					Message: stream.ErrUnexpectedEOF.Error(),
					Span:    p.stream.LastSemanticToken().Span,
					Err:     stream.ErrUnexpectedEOF,
				}
				p.ast.RecordDiagnostic(eofDiagnst)
			}
			break
		}

		stmt := p.routeDiagramStatement(&l)
		p.ast.Statements = append(p.ast.Statements, stmt)
		if endBound, ok := stmt.(*ast.DiagramBound); ok && !endBound.IsStart {
			if endBound.Type != startBound.Type {
				p.ast.RecordErrorMessage(endBound.NodeSpan, endBound, "types of starting and ending markers don't match")
			}
			break
		}
	}

	if p.TargetID == "" {
		// Keep searching for the next diagram start marker
		// User might not know about discarded blocks
		err := p.moveToDiagStart()
		if err == nil {
			log.Printf("warning: discarded diagram block at %s and all following blocks\n", p.stream.PeekTokenAt(0).Span.Start)
		}
	}

	if p.ast.HasErrors() {
		return p.ast, p.ast.Diagnostics
	}
	return p.ast, nil
}

func (p *Parser) parseContainerStatement(tok tokenizer.Token) (ast.Statement, error) {
	if tok.Type == tokenizer.EXCLAMATION {
		return p.parseDirective(tok)
	}
	if visibility := mapTokenToVisibility(tok.Type); visibility != ast.VisibilityUnknown {
		next := p.stream.PeekTokenAt(0)
		if next.Type == tokenizer.IDENTIFIER && isEntityKeyword(keyword.Classify(next.Literal)) {
			ent, err := p.parseEntity(p.stream.Emit())
			if err != nil {
				return nil, err
			}
			ent.Visibility = visibility
			return ent, nil
		}
	}

	if stmt, err := p.disambiguateIdent(tok); stmt != nil || err != nil {
		return stmt, err
	}

	switch keyword.Classify(tok.Literal) {
	case keyword.Header,
		keyword.Footer,
		keyword.Legend:
		return p.parseLayoutStatement(tok, nil)
	case keyword.Direction:
		nextTok := p.stream.PeekTokenAt(0)
		nextKW := keyword.Classify(nextTok.Literal)
		if nextKW == keyword.Header || nextKW == keyword.Footer || nextKW == keyword.Legend || nextKW == keyword.Title {
			actualKwTok := p.stream.Emit()
			return p.parseLayoutStatement(actualKwTok, &tok)
		}
		return nil, NewParserError(tok, "Unexpected direction keyword in container")
	case keyword.Caption:
		return p.parseLayoutStatement(tok, nil)
	case keyword.Class,
		keyword.Interface,
		keyword.Struct,
		keyword.Abstract,
		keyword.Enum,
		keyword.Annotation,
		keyword.Record,
		keyword.Dataclass,
		keyword.Exception,
		keyword.Protocol,
		keyword.Entity:
		// Class-like Entities
		return p.parseEntity(tok)
	// Containers
	case keyword.Package,
		keyword.Together,
		keyword.Folder,
		keyword.Frame,
		keyword.Rectangle,
		keyword.Cloud,
		keyword.Database,
		keyword.Namespace,
		keyword.Node:
		return p.parseContainer(tok)
	case keyword.Circle, keyword.Diamond, keyword.Metaclass, keyword.Stereotype:
		return nil, NewParserError(tok, "unimplemented entity keyword handling")
	// Special Keywords
	case keyword.Note:
		return p.parseNote()
	}

	return nil, nil
}

func isEntityKeyword(kw keyword.KeywordKind) bool {
	switch kw {
	case keyword.Class, keyword.Interface, keyword.Struct, keyword.Abstract, keyword.Enum, keyword.Annotation, keyword.Record, keyword.Dataclass, keyword.Exception, keyword.Protocol, keyword.Entity:
		return true
	default:
		return false
	}
}

func (p *Parser) parseDiagramOnlyStatement(l *Line) (ast.Statement, error) {
	// Line-based procedures: consume the peeked line only on match.
	switch keyword.Classify(l.Peek().Literal) {
	case keyword.Hide, keyword.Show, keyword.Remove, keyword.Restore:
		p.consumeLine(l)
		return parseVisibilityCommand(l)
	case keyword.Direction:
		if l.PeekTokenAt(1).Literal == "to" {
			p.consumeLine(l)
			return parseDiagDirection(l)
		}
	case keyword.Set:
		p.consumeLine(l)
		cmd, sep, err := parseSetCommand(l)
		if sep != "" {
			if sep == "none" {
				sep = ""
			}
			p.stream.PackageSeparator = sep
		}
		return cmd, err
	case keyword.Sprite:
		p.consumeLine(l)
		return parseSprite(*l, p)
	}

	if !p.IsBoundless && l.IsDiagramEnd() {
		p.consumeLine(l)
		return readEndBounds(l)
	}

	// Unmigrated stream-based procedures: emit only the first token.
	tok := p.stream.Emit()
	if tok.Type == tokenizer.LANGLE && p.stream.AssertSeq([]tokenizer.Token{ident("style"), unamb(tokenizer.RANGLE)}) {
		return p.parseStyleBlock()
	}
	if tok.Type == tokenizer.EXCLAMATION {
		return p.parseDirective(tok)
	}

	if stmt, err := p.disambiguateIdent(tok); stmt != nil || err != nil {
		return stmt, err
	}

	switch keyword.Classify(tok.Literal) {
	case keyword.Skinparam:
		return p.parseSkinparamRoot(tok)
	case keyword.Title,
		keyword.Header,
		keyword.Footer,
		keyword.Legend:
		return p.parseLayoutStatement(tok, nil)
	case keyword.Scale:
		return p.parseScale()
	case keyword.Direction:
		nextTok := p.stream.PeekTokenAt(0)
		if nextKW := keyword.Classify(nextTok.Literal); nextKW == keyword.Header ||
			nextKW == keyword.Footer ||
			nextKW == keyword.Legend ||
			nextKW == keyword.Title {
			actualKwTok := p.stream.Emit()
			return p.parseLayoutStatement(actualKwTok, &tok)
		}
		return nil, NewParserError(tok, "Unexpected token after direction")
	}

	return nil, nil
}
