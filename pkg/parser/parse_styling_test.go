package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
)

func newDirectParser(input string) *Parser {
	p := NewParser(dialect.NewGoDialect())
	p.stream = stream.NewTokenStream(input)
	p.skipBlankLines()
	return p
}

func parseValidStyleBlock(t *testing.T, input string) *ast.StyleBlock {
	t.Helper()
	var diagnostics ast.DiagnosticList
	block, err := parseStyleBlock(stream.NewTokenStream(input), &diagnostics)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	assertBlockClosed(t, block)
	return block
}

// -----------------------------------------------------------------------------
// Style Block Tests (Table-Driven for Similar Cases)
// -----------------------------------------------------------------------------

func TestParseStyleBlockSelectors(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wantSelectors [][]string
	}{
		{
			name: "single root selector",
			input: `<style>
root {
    FontColor: #333;
}
</style>`,
			wantSelectors: [][]string{{"root"}},
		},
		{
			name: "dot stereotype and qualified class selectors",
			input: `<style>
.highlight {
    BackgroundColor: Yellow;
}
class.admin {
    FontColor: Red;
}
</style>`,
			wantSelectors: [][]string{{".highlight"}, {"class.admin"}},
		},
		{
			name: "comma separated selector lists",
			input: `<style>
class, interface {
    BackgroundColor: lightblue;
}
.primary, .secondary {
    LineThickness: 2;
}
</style>`,
			wantSelectors: [][]string{{"class", "interface"}, {".primary", ".secondary"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sb := parseValidStyleBlock(t, tc.input)
			require.Len(t, sb.Statements, len(tc.wantSelectors))

			for i, wantSel := range tc.wantSelectors {
				rule, ok := sb.Statements[i].(*ast.StyleRule)
				require.True(t, ok)
				assertBlockClosed(t, rule)
				require.Equal(t, wantSel, rule.Selectors)
			}
		})
	}
}

func TestParseStyleBlock_Errors(t *testing.T) {
	ts := stream.NewTokenStream("<style>\nroot {\nFontColor: red;\n}\n")
	sb, err := parseStyleBlock(ts, nil)
	require.Nil(t, sb)
	require.ErrorContains(t, err, "unclosed <style>: expected </style>")
}

func TestParseStyleBlock_OpeningLine(t *testing.T) {
	t.Run("closing tag on opening line", func(t *testing.T) {
		block := parseValidStyleBlock(t, "<style></style>")
		require.Empty(t, block.Statements)
	})

	t.Run("bad statement on opening line", func(t *testing.T) {
		input := "@startuml\n<style> junk\n</style>\n@enduml"
		diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
		require.Error(t, err)
		require.Len(t, diagram.Statements, 3)
		block, ok := diagram.Statements[1].(*ast.StyleBlock)
		require.True(t, ok)
		assertBlockClosed(t, block)
		require.Len(t, block.Statements, 1)
		assertBadStyleStatement(t, input, block.Statements[0], diagram.Diagnostics, "junk", "undefined declaration")
	})
}

func TestParseStyleBlock_PreservesDiagramEnd(t *testing.T) {
	input := "@startuml\n<style>\n@enduml"
	diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.ErrorContains(t, err, "unclosed <style>: expected </style>")
	require.Len(t, diagram.Statements, 3)
	assertBadStyleStatement(t, input, diagram.Statements[1], diagram.Diagnostics, "<style>", "unclosed <style>")
	end, ok := diagram.Statements[2].(*ast.DiagramBound)
	require.True(t, ok)
	require.False(t, end.IsStart)
}

func TestParseStyleInlineStatements(t *testing.T) {
	input := "@startuml\n<style>root { FontColor red; Margin 10; child { FontSize: 12 } }</style>\nclass Next\n@enduml"
	diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.NoError(t, err)
	require.Len(t, diagram.Statements, 4)
	require.IsType(t, &ast.Entity{}, diagram.Statements[2])
	block := diagram.Statements[1].(*ast.StyleBlock)
	assertBlockClosed(t, block)
	require.Len(t, block.Statements, 1)
	root := block.Statements[0].(*ast.StyleRule)
	assertBlockClosed(t, root)
	require.Len(t, root.Statements, 3)
	for i, source := range []string{"FontColor red;", "Margin 10;", "child { FontSize: 12 }"} {
		span := root.Statements[i].Span()
		require.Equal(t, source, input[span.Start.Offset:span.End.Offset])
	}
	require.Equal(t, "red", root.Statements[0].(*ast.StyleDeclaration).Value)
	require.Equal(t, "10", root.Statements[1].(*ast.StyleDeclaration).Value)
	child := root.Statements[2].(*ast.StyleRule)
	assertBlockClosed(t, child)
	require.Len(t, child.Statements, 1)
	require.Equal(t, "12", child.Statements[0].(*ast.StyleDeclaration).Value)
}

func TestParseStyleInlineRecovery(t *testing.T) {
	input := "@startuml\n<style>\nroot {\nColor: ; Margin 10;\n} </style>\nclass Next\n@enduml"
	diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.Error(t, err)
	require.Len(t, diagram.Statements, 4)
	require.IsType(t, &ast.Entity{}, diagram.Statements[2])
	block := diagram.Statements[1].(*ast.StyleBlock)
	assertBlockClosed(t, block)
	root := block.Statements[0].(*ast.StyleRule)
	require.Len(t, root.Statements, 2)
	assertBadStyleStatement(t, input, root.Statements[0], diagram.Diagnostics, "Color: ;", "expected value")
	require.Equal(t, "Margin", root.Statements[1].(*ast.StyleDeclaration).Property)
}

func TestParseStyleClosingTagBoundaries(t *testing.T) {
	input := "@startuml\n<style>root { FontColor red</style>\nclass Next\n@enduml"
	diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.Error(t, err)
	require.Len(t, diagram.Statements, 4)
	block := diagram.Statements[1].(*ast.StyleBlock)
	assertBlockClosed(t, block)
	assertBadStyleStatement(t, input, block.Statements[0], diagram.Diagnostics, "root { FontColor red", "unclosed style rule")
	require.IsType(t, &ast.Entity{}, diagram.Statements[2])

	input = "@startuml\n<style></style> junk\nclass Next\n@enduml"
	diagram, err = NewParser(dialect.NewGoDialect()).Parse(input)
	require.ErrorContains(t, err, "unexpected trailing tokens")
	require.Len(t, diagram.Statements, 4)
	assertBadStyleStatement(t, input, diagram.Statements[1], diagram.Diagnostics, "<style></style> junk", "unexpected trailing tokens")
	require.Equal(t, "Next", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
}

func TestParseStyleBlock_Recovery(t *testing.T) {
	tests := []struct {
		name        string
		badRule     string
		nextRule    string
		errContains string
	}{
		{
			name:        "empty selector",
			badRule:     ", {",
			nextRule:    "\nclass {\nBackgroundColor: blue;\n}",
			errContains: "empty selector in style rule",
		},
		{
			name:        "missing opening brace",
			badRule:     "root",
			nextRule:    "\nclass {\nBackgroundColor: blue;\n}",
			errContains: "undefined declaration",
		},
		{
			name:        "missing closing brace",
			badRule:     "root {\nFontColor: red;",
			errContains: "unclosed style rule: expected }",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := "@startuml\n<style>\n" + tc.badRule + tc.nextRule + "\n</style>\nclass NextClass\n@enduml"
			diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.Error(t, err)
			require.NotNil(t, diagram)
			require.Len(t, diagram.Statements, 4)

			block, ok := diagram.Statements[1].(*ast.StyleBlock)
			require.True(t, ok, "expected a StyleBlock, got %T", diagram.Statements[1])
			assertBlockClosed(t, block)
			next, ok := diagram.Statements[2].(*ast.Entity)
			require.True(t, ok)
			require.Equal(t, "NextClass", next.Identifier.EntityName())

			if tc.nextRule == "" {
				require.Len(t, block.Statements, 1)
			} else {
				require.Len(t, block.Statements, 2)
				rule, ok := block.Statements[1].(*ast.StyleRule)
				require.True(t, ok)
				require.Equal(t, []string{"class"}, rule.Selectors)
			}
			assertBadStyleStatement(t, input, block.Statements[0], diagram.Diagnostics, tc.badRule, tc.errContains)
		})
	}
}

func TestParseStyleRule_Recovery(t *testing.T) {
	tests := []struct {
		name        string
		badMember   string
		errContains string
	}{
		{"unexpected token", "@invalid", "expected style property name or rule selector"},
		{"missing declaration value", "FontColor:", "expected value after style declaration"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			input := "@startuml\n<style>\nroot {\n" + tc.badMember + "\nMargin: 10;\n}\n</style>\n@enduml"
			diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.Error(t, err)
			require.NotNil(t, diagram)
			require.Len(t, diagram.Statements, 3)
			block, ok := diagram.Statements[1].(*ast.StyleBlock)
			require.True(t, ok)
			require.Len(t, block.Statements, 1)
			rule, ok := block.Statements[0].(*ast.StyleRule)
			require.True(t, ok)
			require.Len(t, rule.Statements, 2)
			assertBadStyleStatement(t, input, rule.Statements[0], diagram.Diagnostics, tc.badMember, tc.errContains)

			decl, ok := rule.Statements[1].(*ast.StyleDeclaration)
			require.True(t, ok)
			require.Equal(t, "Margin", decl.Property)
			require.Equal(t, "10", decl.Value)
		})
	}
}

func assertBadStyleStatement(t *testing.T, input string, stmt ast.Statement, diagnostics ast.DiagnosticList, source, message string) {
	t.Helper()
	bad, ok := stmt.(*ast.BadStatement)
	require.True(t, ok, "expected a BadStatement, got %T", stmt)
	require.Len(t, diagnostics, 1)
	require.Same(t, diagnostics[0], bad.Diagnostic)
	require.Same(t, bad, bad.Diagnostic.Node)
	require.Contains(t, bad.Diagnostic.Message, message)
	span := bad.Span()
	require.Equal(t, source, input[span.Start.Offset:span.End.Offset])
}

// -----------------------------------------------------------------------------
// Style Block Structure & Hierarchy Tests (Individual Specialized Tests)
// -----------------------------------------------------------------------------

func TestParseStyleBlockRootDeclarations(t *testing.T) {
	input := `<style>
root {
    FontColor: #333333;
    FontName: Arial;
    Margin: 10;
}
</style>`
	sb := parseValidStyleBlock(t, input)

	require.Len(t, sb.Statements, 1, "expected single statement in style block")

	rule, ok := sb.Statements[0].(*ast.StyleRule)
	require.True(t, ok)
	assertBlockClosed(t, rule)
	require.Equal(t, []string{"root"}, rule.Selectors)
	require.Len(t, rule.Statements, 3)

	d1 := rule.Statements[0].(*ast.StyleDeclaration)
	require.Equal(t, "FontColor", d1.Property)
	require.Equal(t, "#333333", d1.Value)

	d2 := rule.Statements[1].(*ast.StyleDeclaration)
	require.Equal(t, "FontName", d2.Property)
	require.Equal(t, "Arial", d2.Value)

	d3 := rule.Statements[2].(*ast.StyleDeclaration)
	require.Equal(t, "Margin", d3.Property)
	require.Equal(t, "10", d3.Value)
}

func TestParseStyleDeclarationDelimiters(t *testing.T) {
	input := `<style>
class {
    FontColor: #333333
    FontSize 12;
    BackgroundColor #FF0000
    LineThickness: 2;
}
</style>`
	sb := parseValidStyleBlock(t, input)

	require.Len(t, sb.Statements, 1)

	rule, ok := sb.Statements[0].(*ast.StyleRule)
	require.True(t, ok)
	assertBlockClosed(t, rule)
	require.Len(t, rule.Statements, 4)

	// Case 1: colon, no semicolon
	d1 := rule.Statements[0].(*ast.StyleDeclaration)
	require.Equal(t, "FontColor", d1.Property)
	require.Equal(t, "#333333", d1.Value)

	// Case 2: no colon, with semicolon
	d2 := rule.Statements[1].(*ast.StyleDeclaration)
	require.Equal(t, "FontSize", d2.Property)
	require.Equal(t, "12", d2.Value)

	// Case 3: no colon, no semicolon
	d3 := rule.Statements[2].(*ast.StyleDeclaration)
	require.Equal(t, "BackgroundColor", d3.Property)
	require.Equal(t, "#FF0000", d3.Value)

	// Case 4: colon and semicolon
	d4 := rule.Statements[3].(*ast.StyleDeclaration)
	require.Equal(t, "LineThickness", d4.Property)
	require.Equal(t, "2", d4.Value)
}

func TestParseStyleBlockNestedRules(t *testing.T) {
	input := `<style>
classDiagram {
    class {
        BackGroundColor: PaleGreen;
        .highlight {
            BackGroundColor: Yellow;
        }
    }
}
</style>`
	sb := parseValidStyleBlock(t, input)

	require.Len(t, sb.Statements, 1)

	outer := sb.Statements[0].(*ast.StyleRule)
	assertBlockClosed(t, outer)
	require.Equal(t, []string{"classDiagram"}, outer.Selectors)
	require.Len(t, outer.Statements, 1)

	classRule := outer.Statements[0].(*ast.StyleRule)
	assertBlockClosed(t, classRule)
	require.Equal(t, []string{"class"}, classRule.Selectors)
	require.Len(t, classRule.Statements, 2)

	decl := classRule.Statements[0].(*ast.StyleDeclaration)
	require.Equal(t, "BackGroundColor", decl.Property)
	require.Equal(t, "PaleGreen", decl.Value)

	highlightRule := classRule.Statements[1].(*ast.StyleRule)
	assertBlockClosed(t, highlightRule)
	require.Equal(t, []string{".highlight"}, highlightRule.Selectors)
	require.Len(t, highlightRule.Statements, 1)
	hDecl := highlightRule.Statements[0].(*ast.StyleDeclaration)
	require.Equal(t, "BackGroundColor", hDecl.Property)
	require.Equal(t, "Yellow", hDecl.Value)
}

func TestParseStyleBlockDirectivesAndTrivia(t *testing.T) {
	input := `<style>
!include_once common.puml
root { ' rule comment
    ' comment before prop
    FontName: Helvetica; ' inline comment
}
</style>`
	sb := parseValidStyleBlock(t, input)
	require.Len(t, sb.Statements, 2)

	// Directive
	_, ok := sb.Statements[0].(*ast.IncludeDirective)
	require.True(t, ok)

	// Rule & Declaration with trivia
	rule := sb.Statements[1].(*ast.StyleRule)
	assertBlockClosed(t, rule)
	require.Len(t, rule.GetTrailingTrivia(), 1)
	require.Contains(t, rule.GetTrailingTrivia()[0].Text, "rule comment")
	decl := rule.Statements[0].(*ast.StyleDeclaration)
	require.Equal(t, "FontName", decl.Property)
	require.Equal(t, "Helvetica", decl.Value)
	require.NotEmpty(t, decl.GetLeadingTrivia())
	require.Contains(t, decl.GetLeadingTrivia()[0].Text, "comment before prop")
	require.NotEmpty(t, decl.GetTrailingTrivia())
	require.Contains(t, decl.GetTrailingTrivia()[0].Text, "inline comment")
}
