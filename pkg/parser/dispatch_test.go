package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
)

func TestPeekNonEmptyLineDoesNotCommit(t *testing.T) {
	for _, suffix := range []string{"", "}", "@enduml", "package P {\n' child\nclass Foo ' tail\n}", "package P {\n!bogus\nclass Next\n}"} {
		input := "\n' leading\n\n" + suffix
		parse := func(peeks int) *ast.Diagram {
			p := NewParser(dialect.NewGoDialect())
			p.stream = stream.NewTokenStream(input)
			first := p.stream.PeekRawTokenAt(0)
			for range peeks {
				l := p.PeekNonEmptyLine()
				require.Equal(t, suffix == "", l.IsEmpty())
				require.Equal(t, first, p.stream.PeekRawTokenAt(0))
				require.Empty(t, p.stream.DumpCollectedTrivia())
				require.Empty(t, p.ast.Diagnostics)
			}
			p.skipBlankLines()
			tok := p.stream.PeekTokenAt(0)
			if suffix == "" || suffix == "}" || suffix == "@enduml" {
				require.Equal(t, uint(len("\n' leading\n\n")), tok.Span.Start.Offset)
				return p.ast
			}
			stmt, err := p.parseContainer()
			require.NoError(t, err)
			p.ast.Statements = append(p.ast.Statements, stmt)
			return p.ast
		}
		want := parse(0)
		require.Equal(t, want, parse(1))
		require.Equal(t, want, parse(3))
	}
}

func TestSharedStatementDispatch(t *testing.T) {
	const body = `!include common.puml
+class Foo
class --> Order
class : +id string
hide --> Order
set : value int
sprite --> Order
`
	p := NewParser(dialect.NewGoDialect())
	diag, err := p.Parse("@startuml\n" + body + "package P {\n" + body + "}\n@enduml")
	require.NoError(t, err)
	require.Len(t, diag.Statements, 10)
	children := diag.Statements[8].(*ast.Container).Statements
	for _, stmts := range [][]ast.Statement{diag.Statements[1:8], children} {
		require.Len(t, stmts, 7)
		require.Equal(t, "common.puml", stmts[0].(*ast.IncludeDirective).Path)
		require.Equal(t, ast.VisibilityPublic, stmts[1].(*ast.Entity).Visibility)
		require.Equal(t, "class", stmts[2].(*ast.Relationship).LHS.EntityName())
		require.Equal(t, "class", stmts[3].(*ast.InlineMember).Target.EntityName())
		require.Equal(t, "hide", stmts[4].(*ast.Relationship).LHS.EntityName())
		require.Equal(t, "set", stmts[5].(*ast.InlineMember).Target.EntityName())
		require.Equal(t, "sprite", stmts[6].(*ast.Relationship).LHS.EntityName())
	}
}

func TestStatementRecoveryOwnsOnlyMalformedInput(t *testing.T) {
	for _, bad := range []string{"!bogus", "class", "note", "package", "A -->", "A -[", "A::", "left invalid"} {
		t.Run(bad, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			diag, err := p.Parse("@startuml\npackage P {\n" + bad + "\nclass Next\n}\nclass Outside\n@enduml")
			require.Error(t, err)
			require.Len(t, diag.Diagnostics, 1)
			require.Len(t, diag.Statements, 4)
			children := diag.Statements[1].(*ast.Container).Statements
			require.Len(t, children, 2)
			require.IsType(t, &ast.BadStatement{}, children[0])
			require.Equal(t, "Next", children[1].(*ast.Entity).Identifier.EntityName())
			require.Equal(t, "Outside", diag.Statements[2].(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestQualifiedNameCursors(t *testing.T) {
	for _, tc := range []struct {
		input, separator, name string
		next                   tokenizer.TokenType
	}{
		{"pkg.User :", ".", "User", tokenizer.COLON},
		{"pkg::User :", "::", "User", tokenizer.COLON},
		{"pkg-User :", "-", "User", tokenizer.COLON},
		{"pkg.User", "", "pkg", tokenizer.DOT},
		{"pkg .User", ".", "pkg", tokenizer.DOT},
		{"pkg. User", ".", "pkg", tokenizer.DOT},
		{"pkg/'gap'/.User", ".", "pkg", tokenizer.DOT},
		{"pkg./'gap'/User", ".", "pkg", tokenizer.DOT},
		{"pkg: :User", "::", "pkg", tokenizer.COLON},
		{"pkg:/'gap'/:User", "::", "pkg", tokenizer.COLON},
		{"pkg.\nUser", ".", "pkg", tokenizer.DOT},
		{"pkg:", "::", "pkg", tokenizer.COLON},
		{"pkg::", "::", "pkg", tokenizer.COLON},
	} {
		t.Run(tc.input+" separator "+tc.separator, func(t *testing.T) {
			l := LineFromText(tc.input)
			for _, c := range []tokenCursor{stream.NewTokenStream(tc.input), &l} {
				ref := parseQualifiedName(c, tc.separator)
				require.Equal(t, tc.name, ref.EntityName())
				require.Equal(t, tc.next, c.PeekTokenAt(0).Type)
			}
		})
	}
}

func TestInlineMemberSeparatorScope(t *testing.T) {
	p := NewParser(dialect.NewGoDialect())
	p.IsBoundless = true
	diagram, err := p.Parse("set separator ::\npkg::left::User : +id int\nset separator none\npkg.User : +id int")
	require.NoError(t, err)
	require.Len(t, diagram.Statements, 4)
	require.Empty(t, diagram.Diagnostics)
	im := diagram.Statements[1].(*ast.InlineMember)
	require.Equal(t, "User", im.Target.EntityName())
	require.Len(t, im.Target.PackagePath, 2)
	require.NotNil(t, im.Member)
	require.Equal(t, "pkg", diagram.Statements[3].(*ast.Relationship).LHS.EntityName())

	diagram, err = p.Parse("pkg.User : +id int")
	require.NoError(t, err)
	require.Equal(t, "User", diagram.Statements[0].(*ast.InlineMember).Target.EntityName())
}

func TestRejectedPrefixLeavesKeywordPending(t *testing.T) {
	for _, input := range []string{"hide <<Service>>", "scale .5", "class Foo", "left to right direction"} {
		p := newDirectParser("/'before'/ " + input)
		first := p.stream.PeekRawTokenAt(0)
		stmt, err := p.parseCommonPrefix()
		require.NoError(t, err)
		require.Nil(t, stmt)
		require.Equal(t, first, p.stream.PeekRawTokenAt(0))
		require.Empty(t, p.stream.DumpCollectedTrivia())
		require.Empty(t, p.ast.Diagnostics)
		_, err = p.parseDiagramStatement()
		require.NoError(t, err)
	}
}

func TestRecoveryLeavesEnclosingMarker(t *testing.T) {
	for _, input := range []string{"package P {\nclass }", "sprite $foo {\nAB", "sprite $foo <svg>", "title"} {
		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse("@startuml\n" + input + "\n@enduml")
		require.Error(t, err)
		require.Len(t, diag.Diagnostics, 1)
		require.Len(t, diag.Statements, 3)
		require.IsType(t, &ast.DiagramBound{}, diag.Statements[2])
	}
}
