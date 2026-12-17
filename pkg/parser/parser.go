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

		tok := l.Peek()
		mark := p.mark(tok)
		leadingTrivia := p.dumpTrivia()

		stmt, err := p.parseDiagramStatement(&l)
		if err != nil {
			stmt = p.fallbackRoute(tok, stmt, err, mark, leadingTrivia, false)
		} else if stmt != nil {
			p.stream.EmitCommentToks()
			stmt.SetMetadata(p.span(mark), leadingTrivia, p.dumpTrivia())
		} else {
			stmt = p.fallbackRoute(tok, nil, nil, mark, leadingTrivia, false)
		}

		// stmt := p.routeDiagramStatement(&l)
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
		for {
			l := p.EmitNonEmptyLine()
			if l.IsDiagramStart() {
				log.Printf("warning: discarded diagram block at %s and all following blocks\n", l.Span)
				break
			} else if l.IsEmpty() {
				break
			}
		}
	}

	if p.ast.HasErrors() {
		return p.ast, p.ast.Diagnostics
	}
	return p.ast, nil
}

func (p *Parser) parseStreamStatement(l *Line, diagramLevel bool) (ast.Statement, error) {
	tok := l.Peek()
	if tok.Type == tokenizer.EXCLAMATION {
		p.consumeLine(l)
		return parseDirectiveL(l)
	}
	if visibility := mapTokenToVisibility(tok.Type); visibility != ast.VisibilityUnknown {
		next := l.PeekAt(1)
		if next.Type == tokenizer.IDENTIFIER && isEntityKeyword(keyword.Classify(next.Literal)) {
			p.stream.Emit() // visibility
			ent, err := p.parseEntity(p.stream.Emit())
			if err != nil {
				return nil, err
			}
			ent.Visibility = visibility
			return ent, nil
		}
	}

	if stmt, err := p.disambiguateIdent(); err != nil || stmt != nil {
		return stmt, err
	}

	// Legacy keyword parsers expect the discriminator to have been consumed.
	kw := keyword.Classify(tok.Literal)
	p.stream.Emit()
	switch kw {
	case keyword.Skinparam:
		if diagramLevel || l.PeekAt(1).Type == tokenizer.LBRACE {
			return p.parseSkinparamRoot(tok)
		}
	case keyword.Title:
		if diagramLevel {
			return p.parseLayoutStatement(tok, nil)
		}
	case keyword.Scale:
		if diagramLevel {
			return p.parseScale()
		}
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
		if diagramLevel {
			return nil, NewParserError(tok, "Unexpected token after direction")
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

func (p *Parser) parseDiagramStatement(l *Line) (ast.Statement, error) {
	// Line-based procedures: consume the peeked line only on match.
	switch keyword.Classify(l.Peek().Literal) {
	case keyword.Hide, keyword.Show, keyword.Remove, keyword.Restore:
		p.consumeLine(l)
		return parseVisibilityCommand(l)
	case keyword.Direction:
		if l.PeekAt(1).Literal == "to" {
			p.consumeLine(l)
			return parseDiagDirection(l)
		}
	case keyword.Set:
		p.consumeLine(l)
		cmd, err := parseSetCommand(l)
		if cmd != nil && cmd.Key == "separator" {
			sep := ""
			if cmd.Value != "none" {
				sep = cmd.Value
			}
			p.stream.PackageSeparator = sep
		}
		return cmd, err
	case keyword.Sprite:
		p.consumeLine(l)
		return parseSprite(*l, p)
	}

	if l.AssertTypeSeq(tokenizer.LANGLE, tokenizer.IDENTIFIER, tokenizer.RANGLE) && l.PeekAt(1).Literal == "style" {
		p.consumeLine(l)
		return p.parseStyleBlock(l, p)
	}

	if !p.IsBoundless && l.IsDiagramEnd() {
		p.consumeLine(l)
		return readEndBounds(l)
	}

	return p.parseStreamStatement(l, true)
}
