package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"

	"github.com/stretchr/testify/require"
)

func TestDisambiguateIdent_Relationships(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  *ast.Relationship
	}{
		{
			name:  "simple solid arrow",
			input: "User --> Order",
			want: &ast.Relationship{
				LHS:       identRef("User"),
				Body:      '-',
				RArrow:    '>',
				BodyCount: 2,
				TypeRHS:   ast.RelationAssociation,
				RHS:       identRef("Order"),
			},
		},
		{
			name:  "contextual keyword as LHS relationship",
			input: "class --> Order",
			want: &ast.Relationship{
				LHS:       identRef("class"),
				Body:      '-',
				RArrow:    '>',
				BodyCount: 2,
				TypeRHS:   ast.RelationAssociation,
				RHS:       identRef("Order"),
			},
		},
		{
			name:  "contextual keyword with dash link",
			input: "class - cls",
			want: &ast.Relationship{
				LHS:       identRef("class"),
				Body:      '-',
				BodyCount: 1,
				RHS:       identRef("cls"),
			},
		},
		{
			name:  "relationship with LHS multiplicity",
			input: `User "1" --> "*" Order`,
			want: &ast.Relationship{
				LHS:       identRef("User"),
				MultLHS:   ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				Body:      '-',
				RArrow:    '>',
				BodyCount: 2,
				TypeRHS:   ast.RelationAssociation,
				MultRHS:   ast.Cardinality{Raw: "*", Min: 0, Max: -1},
				RHS:       identRef("Order"),
			},
		},
		{
			name:  "relationship with left extension arrow and multiplicity",
			input: `User "1" <|-- "*" Order`,
			want: &ast.Relationship{
				LHS:       identRef("User"),
				MultLHS:   ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				LArrow:    '|',
				Body:      '-',
				BodyCount: 2,
				TypeLHS:   ast.RelationInheritance,
				MultRHS:   ast.Cardinality{Raw: "*", Min: 0, Max: -1},
				RHS:       identRef("Order"),
			},
		},
		{
			name:  "relationship with left arrow and multiplicity",
			input: `User "1" <-- "*" Order`,
			want: &ast.Relationship{
				LHS:       identRef("User"),
				MultLHS:   ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				LArrow:    '<',
				Body:      '-',
				BodyCount: 2,
				TypeLHS:   ast.RelationAssociation,
				MultRHS:   ast.Cardinality{Raw: "*", Min: 0, Max: -1},
				RHS:       identRef("Order"),
			},
		},
		{
			name:  "qualified relationship",
			input: "net.http.Client --> Server",
			want: &ast.Relationship{
				LHS:       identRef("Client", "net", "http"),
				Body:      '-',
				RArrow:    '>',
				BodyCount: 2,
				TypeRHS:   ast.RelationAssociation,
				RHS:       identRef("Server"),
			},
		},
		{
			name:  "qualified relationship with multiplicity",
			input: `net.http.Client "1" --> "*" Server`,
			want: &ast.Relationship{
				LHS:       identRef("Client", "net", "http"),
				MultLHS:   ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				Body:      '-',
				RArrow:    '>',
				BodyCount: 2,
				TypeRHS:   ast.RelationAssociation,
				MultRHS:   ast.Cardinality{Raw: "*", Min: 0, Max: -1},
				RHS:       identRef("Server"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := &Parser{
				Dialect: dialect.NewGoDialect(),
				stream:  stream.NewTokenStream(tc.input),
				ast:     &ast.Diagram{},
			}
			stmt, err := p.disambiguateIdent()
			require.NoError(t, err)
			testutil.SemanticEqual(t, tc.want, stmt)
		})
	}
}

func TestDisambiguateIdent_InlineMembers(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ast.Statement
	}{
		{
			name:  "simple inline member",
			input: "User : +id string",
			want: &ast.InlineMember{
				Target: identRef("User"),
				Member: &ast.FieldDeclaration{
					Visibility: ast.VisibilityPublic,
					Field: &dialect.GoField{
						Name: "id",
						Type: dialect.NamedRef("string"),
					},
				},
			},
		},
		{
			name:  "contextual keyword as inline member target",
			input: "class : +field int",
			want: &ast.InlineMember{
				Target: identRef("class"),
				Member: &ast.FieldDeclaration{
					Visibility: ast.VisibilityPublic,
					Field: &dialect.GoField{
						Name: "field",
						Type: dialect.NamedRef("int"),
					},
				},
			},
		},
		{
			name:  "note followed by colon is parsed as inline member on note class",
			input: "note : text",
			want: &ast.InlineMember{
				Target: identRef("note"),
				Member: &ast.FieldDeclaration{
					Visibility: ast.VisibilityUnknown,
					Field: &dialect.GoField{
						Name: "text",
					},
				},
			},
		},
		{
			name:  "qualified inline member",
			input: "net.http.Client : +Do() error",
			want: &ast.InlineMember{
				Target: identRef("Client", "net", "http"),
				Member: &ast.MethodDeclaration{
					Visibility: ast.VisibilityPublic,
					Method: &dialect.GoMethod{
						Name: "Do",
						ReturnType: []dialect.GoParameter{
							{Type: dialect.NamedRef("error")},
						},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := &Parser{
				Dialect: dialect.NewGoDialect(),
				stream:  stream.NewTokenStream(tc.input),
				ast:     &ast.Diagram{},
			}
			stmt, err := p.disambiguateIdent()
			require.NoError(t, err)
			testutil.SemanticEqual(t, tc.want, stmt)
		})
	}
}

func TestDisambiguateIdent_Delegation(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "class declaration", input: "class Foo"},
		{name: "class with display name and alias", input: `class "Display Name" as Foo`},
		{name: "class with display name and generic", input: `class "Display Name" <T>`},
		{name: "class with display name and stereotype", input: `class "Display Name" <<Service>>`},
		{name: "class with display name and color", input: `class "Display Name" #red`},
		{name: "class with display name and body", input: "class \"Display Name\" {\n}"},
		{name: "package declaration", input: "package mypkg"},
		{name: "package with body", input: "package mypkg {\n}"},
		{name: "anonymous together block", input: "together {\n}"},
		{name: "title statement", input: "title My Title"},
		{name: "hide statement", input: "hide empty members"},
		{name: "scale statement", input: "scale 1.5"},
		{name: "note statement", input: "note left of Foo"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := &Parser{
				Dialect: dialect.NewGoDialect(),
				stream:  stream.NewTokenStream(tc.input),
				ast:     &ast.Diagram{},
			}
			firstTok := p.stream.PeekTokenAt(0)
			stmt, err := p.disambiguateIdent()
			require.NoError(t, err)
			require.Nil(t, stmt)
			require.Equal(t, firstTok, p.stream.PeekTokenAt(0))
		})
	}
}

func TestDisambiguateIdent_Skinparam(t *testing.T) {
	input := "skinparam {\n  ClassFontColor blue\n}"
	p := &Parser{
		Dialect: dialect.NewGoDialect(),
		stream:  stream.NewTokenStream(input),
		ast:     &ast.Diagram{},
	}
	line := p.PeekNonEmptyLine()
	stmt, err := p.parseDiagramStatement(&line)
	require.NoError(t, err)
	require.NotNil(t, stmt)
	_, ok := stmt.(*ast.SkinparamBlock)
	require.True(t, ok)
}

func TestDisambiguateIdent_QualifiedTargetError(t *testing.T) {
	input := "com.example.User"
	p := &Parser{
		Dialect: dialect.NewGoDialect(),
		stream:  stream.NewTokenStream(input),
		ast:     &ast.Diagram{},
	}
	firstTok := p.stream.PeekTokenAt(0)
	_, err := p.disambiguateIdent()
	require.Error(t, err)
	require.Equal(t, firstTok, p.stream.PeekTokenAt(0))
	require.Contains(t, err.Error(), "expected relationship arrow or ':' after qualified target")
}

func TestDisambiguateIdent_CommentsAndWarnings(t *testing.T) {
	p := NewParser(dialect.NewGoDialect())
	p.stream = stream.NewTokenStream("/' leading '/ pkg::left::right /' link '/ --> Other")
	p.stream.PackageSeparator = "::"
	stmt, err := p.disambiguateIdent()
	require.NoError(t, err)
	require.IsType(t, &ast.Relationship{}, stmt)
	require.Len(t, p.ast.Diagnostics, 2)
	require.Contains(t, p.ast.Diagnostics[0].Message, `"left" has no effect`)
	require.Contains(t, p.ast.Diagnostics[1].Message, `"right" has no effect`)
	require.Len(t, p.stream.DumpCollectedTrivia(), 2)
}

func TestDisambiguateIdent_LineBoundary(t *testing.T) {
	p := NewParser(dialect.NewGoDialect())
	p.stream = stream.NewTokenStream("pkg.User  ' trailing\n--> Other")
	first := p.stream.PeekTokenAt(0)
	_, err := p.disambiguateIdent()
	require.ErrorContains(t, err, "expected relationship arrow or ':'")
	require.Equal(t, p.stream.PeekTokenAt(2).Span.End, err.(ParserError).Span.Start)
	require.Equal(t, first, p.stream.PeekTokenAt(0))
	require.Empty(t, p.ast.Diagnostics)
}

func TestIdentifierDispatchRecovery(t *testing.T) {
	p := NewParser(dialect.NewGoDialect())
	diag, err := p.Parse(`@startuml
pkg.Broken
!include common.puml!tag
package P {
  class --> Order
  pkg.left
  note : text
  !include other.puml
}
+class Next
@enduml`)
	require.Error(t, err)
	require.Len(t, diag.Diagnostics, 3)
	require.Contains(t, diag.Diagnostics[0].Message, "expected relationship arrow or ':'")
	require.Contains(t, diag.Diagnostics[1].Message, `"left" has no effect`)
	require.Contains(t, diag.Diagnostics[2].Message, "expected relationship arrow or ':'")
	require.Len(t, diag.Statements, 6)
	require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
	require.Equal(t, "tag", diag.Statements[2].(*ast.IncludeDirective).Tag)
	children := diag.Statements[3].(*ast.Container).Statements
	require.Len(t, children, 4)
	require.IsType(t, &ast.Relationship{}, children[0])
	require.IsType(t, &ast.BadStatement{}, children[1])
	require.IsType(t, &ast.InlineMember{}, children[2])
	require.Equal(t, "other.puml", children[3].(*ast.IncludeDirective).Path)
	next := diag.Statements[4].(*ast.Entity)
	require.Equal(t, "Next", next.Identifier.EntityName())
	require.Equal(t, ast.VisibilityPublic, next.Visibility)
}

func TestDisambiguateIdent_CustomPackageSeparatorDash(t *testing.T) {
	t.Run("kebab target with arrow", func(t *testing.T) {
		input := "note-left->text"
		p := &Parser{
			Dialect: dialect.NewGoDialect(),
			stream:  stream.NewTokenStream(input),
			ast:     &ast.Diagram{},
		}
		p.stream.PackageSeparator = "-"
		stmt, err := p.disambiguateIdent()
		require.NoError(t, err)

		want := &ast.Relationship{
			LHS:       identRef("left", "note"),
			Body:      '-',
			RArrow:    '>',
			BodyCount: 1,
			TypeRHS:   ast.RelationAssociation,
			RHS:       identRef("text"),
		}
		testutil.SemanticEqual(t, want, stmt)
	})

	t.Run("target with styled arrow", func(t *testing.T) {
		input := "note-[bold]->text"
		p := &Parser{
			Dialect: dialect.NewGoDialect(),
			stream:  stream.NewTokenStream(input),
			ast:     &ast.Diagram{},
		}
		p.stream.PackageSeparator = "-"
		stmt, err := p.disambiguateIdent()
		require.NoError(t, err)

		want := &ast.Relationship{
			LHS:       identRef("note"),
			Body:      '-',
			RArrow:    '>',
			BodyCount: 2,
			ArrowStyle: &ast.ArrowStyle{
				LineStyle: ast.LineBold,
			},
			TypeRHS: ast.RelationAssociation,
			RHS:     identRef("text"),
		}
		testutil.SemanticEqual(t, want, stmt)
	})
}
