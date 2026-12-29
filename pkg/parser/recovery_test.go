package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"

	"github.com/stretchr/testify/require"
)

func TestRecovery(t *testing.T) {
	t.Run("qualified target without a continuation reports the end of its line", func(t *testing.T) {
		input := "@startuml\nclass A\npkg.Foo\n@enduml"
		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.Len(t, diag.Diagnostics, 1)
		require.EqualError(t, diag.Diagnostics[0].Err, "parser: expected relationship arrow or ':' after qualified target at 2:7")
	})

	t.Run("diagram level recovers past bad statement and parses subsequent statements", func(t *testing.T) {
		input := `@startuml
class ValidA
@invalid_command
class ValidB
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err, "expected Parse to return an error when diagram contains diagnostics")
		require.NotNil(t, diag, "resilient parser should always return non-nil Diagram")
		require.True(t, diag.HasErrors())
		require.Len(t, diag.Diagnostics, 1)

		// Statements: startuml, ValidA, BadStatement, ValidB, enduml
		require.Len(t, diag.Statements, 5)

		entA, ok := diag.Statements[1].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("ValidA"), entA.Identifier)

		badStmt, ok := diag.Statements[2].(*ast.BadStatement)
		require.True(t, ok, "expected 3rd statement to be BadStatement")
		require.NotNil(t, badStmt.Diagnostic)
		require.Equal(t, "@invalid_command", input[badStmt.Span().Start.Offset:badStmt.Span().End.Offset])

		entB, ok := diag.Statements[3].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("ValidB"), entB.Identifier)

		endBound, ok := diag.Statements[4].(*ast.DiagramBound)
		require.True(t, ok)
		require.False(t, endBound.IsStart)
	})

	t.Run("container level recovers past bad statement in body", func(t *testing.T) {
		input := `@startuml
package mypkg {
  class InnerA
  @bad_token
  class InnerB
}
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())
		require.Len(t, diag.Diagnostics, 1)

		// Statements: startuml, Container, enduml
		require.Len(t, diag.Statements, 3)

		cont, ok := diag.Statements[1].(*ast.Container)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("mypkg"), cont.Identifier)
		require.Len(t, cont.Statements, 3)

		innerA, ok := cont.Statements[0].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("InnerA"), innerA.Identifier)

		badStmt, ok := cont.Statements[1].(*ast.BadStatement)
		require.True(t, ok)
		require.NotNil(t, badStmt.Diagnostic)

		innerB, ok := cont.Statements[2].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("InnerB"), innerB.Identifier)
	})

	t.Run("entity level recovers past bad member in body", func(t *testing.T) {
		input := `@startuml
class Service {
  +id string
  name : invalid
  +Execute() error
}
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())
		require.Len(t, diag.Diagnostics, 1)

		ent, ok := diag.Statements[1].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("Service"), ent.Identifier)
		require.Len(t, ent.Members, 3)

		field, ok := ent.Members[0].(*ast.FieldDeclaration)
		require.True(t, ok)
		require.Equal(t, "id", field.Field.FieldName())

		badMember, ok := ent.Members[1].(*ast.BadMember)
		require.True(t, ok)
		require.NotNil(t, badMember.Diagnostic)
		require.Equal(t, "name : invalid", input[badMember.Span().Start.Offset:badMember.Span().End.Offset])

		method, ok := ent.Members[2].(*ast.MethodDeclaration)
		require.True(t, ok)
		require.Equal(t, "Execute", method.Method.MethodName())
	})

	t.Run("malformed entity header produces BadStatement covering exact span and retains subsequent statements", func(t *testing.T) {
		input := `@startuml
class ValidA
class 123 invalid header
class ValidB
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())
		require.Len(t, diag.Diagnostics, 1)

		// Statements: startuml, ValidA, BadStatement, ValidB, enduml
		require.Len(t, diag.Statements, 5)

		entA, ok := diag.Statements[1].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("ValidA"), entA.Identifier)

		badStmt, ok := diag.Statements[2].(*ast.BadStatement)
		require.True(t, ok)
		require.NotNil(t, badStmt.Diagnostic)
		require.Equal(t, "class 123 invalid header", input[badStmt.Span().Start.Offset:badStmt.Span().End.Offset])

		entB, ok := diag.Statements[3].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("ValidB"), entB.Identifier)
	})

	t.Run("multiple errors across different levels are all collected", func(t *testing.T) {
		input := `@startuml
@bad_root
class Service {
  invalid_member : foo
  +ValidField int
}
package pkg {
  @bad_container_stmt
  class ValidInner
}
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())
		// 3 diagnostics: root statement, entity member, container statement
		require.Len(t, diag.Diagnostics, 3)
	})

	t.Run("unclosed blocks preserve their children without dropping AST", func(t *testing.T) {
		input := `@startuml
skinparam class {
  BackgroundColor PaleGreen
@enduml`

		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())

		require.Len(t, diag.Statements, 3)

		spBlock, ok := diag.Statements[1].(*ast.SkinparamBlock)
		require.True(t, ok)
		assertBlockUnclosed(t, spBlock)
		require.Len(t, spBlock.Statements, 1)

		setting, ok := spBlock.Statements[0].(*ast.SkinparamSetting)
		require.True(t, ok)
		require.Equal(t, "BackgroundColor", setting.Name.Literal)
		require.Equal(t, "PaleGreen", setting.Value)

		endBound, ok := diag.Statements[2].(*ast.DiagramBound)
		require.True(t, ok)
		require.False(t, endBound.IsStart)
	})
}

func TestContainerTrailingTokens(t *testing.T) {
	for _, stmt := range []string{
		"class A class B",
		"class A {\n} class B",
		"package A junk",
		"package A {\n} junk",
		"skinparam {\n} junk",
	} {
		t.Run(stmt, func(t *testing.T) {
			input := "@startuml\npackage P {\n" + stmt + "\nclass C\n}\n@enduml"
			diag, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.ErrorContains(t, err, "unexpected trailing tokens")
			require.Len(t, diag.Diagnostics, 1)
			children := diag.Statements[1].(*ast.Container).Statements
			require.Len(t, children, 2)
			bad := children[0].(*ast.BadStatement)
			require.Equal(t, stmt, input[bad.Span().Start.Offset:bad.Span().End.Offset])
			require.Equal(t, "C", children[1].(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestSkinparamStatementBoundaries(t *testing.T) {
	input := "@startuml\nskinparam Color red; junk\nskinparam { !include a.puml; header { Color blue } !include b.puml }\nclass C\n@enduml"
	diag, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.ErrorContains(t, err, "unexpected trailing tokens")
	require.Len(t, diag.Diagnostics, 1)
	require.Len(t, diag.Statements, 5)
	require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
	children := diag.Statements[2].(*ast.SkinparamBlock).Statements
	require.Len(t, children, 3)
	require.Equal(t, "a.puml", children[0].(*ast.IncludeDirective).Path)
	nested := children[1].(*ast.SkinparamBlock)
	require.Equal(t, "blue", nested.Statements[0].(*ast.SkinparamSetting).Value)
	require.Equal(t, "b.puml", children[2].(*ast.IncludeDirective).Path)
	require.Equal(t, "C", diag.Statements[3].(*ast.Entity).Identifier.EntityName())
}
