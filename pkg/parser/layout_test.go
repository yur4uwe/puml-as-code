package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"

	"github.com/stretchr/testify/require"
)

func TestLayoutBody(t *testing.T) {
	body := "\r\n  first  \r\n\t\r\n}\r\n@enduml is text\r\n  ' comment\r\nlast\r\n"
	ts := stream.NewTokenStream("title\r\n" + body + "\r\n  end title\r\nclass A")
	block, err := parseLayoutStatement(ts)
	require.NoError(t, err)
	require.Equal(t, body, block.Text)
	require.Equal(t, "class", ts.PeekAt(0).Literal)

	ts = stream.NewTokenStream("legend top\n  endlegend")
	block, err = parseLayoutStatement(ts)
	require.NoError(t, err)
	require.Empty(t, block.Text)
}

func TestLayoutBoundary(t *testing.T) {
	for _, marker := range []string{"@enduml", "@enddef"} {
		ts := stream.NewTokenStream("legend\n  text\n  " + marker + "\n@startuml\n")
		_, err := parseLayoutStatement(ts)
		require.ErrorIs(t, err, ast.ErrUnclosedBlock)
		require.ErrorContains(t, err, "expected end legend before "+marker)
		line := ts.PeekLine()
		require.False(t, line.IsEOF())
		require.Equal(t, marker+"\n", line.Raw)
	}
}

func TestLayoutUnclosedPackage(t *testing.T) {
	p := NewParser(dialect.NewGoDialect())
	diag, err := p.Parse("@startuml\npackage P {\nlegend\ntext\n}\n@enduml\n")
	require.Error(t, err)
	require.Len(t, diag.Diagnostics, 2)
	require.Contains(t, diag.Diagnostics[0].Message, "unclosed legend")
	require.Contains(t, diag.Diagnostics[1].Message, "unclosed package")
	require.IsType(t, &ast.DiagramBound{}, diag.Statements[len(diag.Statements)-1])
}

func TestParseLayoutDirectives(t *testing.T) {
	newParser := func(input string) *Parser {
		return &Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
	}

	t.Run("header single line forms", func(t *testing.T) {
		tests := []struct {
			name     string
			input    string
			expected ast.TextBlock
		}{
			{
				name:     "plain header",
				input:    "header My Header\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "My Header"},
			},
			{
				name:     "left header",
				input:    "left header My Left Header\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "My Left Header", HorizontalAlignment: "left"},
			},
			{
				name:     "center header",
				input:    "center header My Centered Header\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "My Centered Header", HorizontalAlignment: "center"},
			},
			{
				name:     "header right (trailing alignment)",
				input:    "header right My Right Header\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "My Right Header", HorizontalAlignment: "right"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tb, err := parseLayoutStatement(stream.NewTokenStream(tc.input))
				require.NoError(t, err)
				require.NotNil(t, tb)
				require.Equal(t, tc.expected.Kind, tb.Kind)
				require.Equal(t, tc.expected.Text, tb.Text)
				require.Equal(t, tc.expected.HorizontalAlignment, tb.HorizontalAlignment)
				require.Equal(t, tc.expected.VerticalAlignment, tb.VerticalAlignment)
			})
		}
	})

	t.Run("header multi-line block forms", func(t *testing.T) {
		tests := []struct {
			name     string
			input    string
			expected ast.TextBlock
		}{
			{
				name:     "plain block with endheader",
				input:    "header\n  line 1\n  line 2\nendheader\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "  line 1\n  line 2"},
			},
			{
				name:     "block with end header space",
				input:    "header\n  line 1\nend header\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "  line 1"},
			},
			{
				name:     "preceding alignment block",
				input:    "left header\n  line 1\nendheader\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "  line 1", HorizontalAlignment: "left"},
			},
			{
				name:     "trailing alignment block",
				input:    "header center\n  line 1\nendheader\n",
				expected: ast.TextBlock{Kind: ast.BlockHeader, Text: "  line 1", HorizontalAlignment: "center"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tb, err := parseLayoutStatement(stream.NewTokenStream(tc.input))
				require.NoError(t, err)
				require.NotNil(t, tb)
				require.Equal(t, tc.expected.Kind, tb.Kind)
				require.Equal(t, tc.expected.Text, tb.Text)
				require.Equal(t, tc.expected.HorizontalAlignment, tb.HorizontalAlignment)
				require.Equal(t, tc.expected.VerticalAlignment, tb.VerticalAlignment)
			})
		}
	})

	t.Run("footer forms", func(t *testing.T) {
		tests := []struct {
			name     string
			input    string
			expected ast.TextBlock
		}{
			{
				name:     "single line footer",
				input:    "footer Confidential\n",
				expected: ast.TextBlock{Kind: ast.BlockFooter, Text: "Confidential"},
			},
			{
				name:     "center footer single line",
				input:    "center footer Page 1\n",
				expected: ast.TextBlock{Kind: ast.BlockFooter, Text: "Page 1", HorizontalAlignment: "center"},
			},
			{
				name:     "footer right single line",
				input:    "footer right Page 1\n",
				expected: ast.TextBlock{Kind: ast.BlockFooter, Text: "Page 1", HorizontalAlignment: "right"},
			},
			{
				name:     "block footer endfooter",
				input:    "footer\n  Draft\n  v1.0\nendfooter\n",
				expected: ast.TextBlock{Kind: ast.BlockFooter, Text: "  Draft\n  v1.0"},
			},
			{
				name:     "block footer end footer",
				input:    "footer\n  Draft\nend footer\n",
				expected: ast.TextBlock{Kind: ast.BlockFooter, Text: "  Draft"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tb, err := parseLayoutStatement(stream.NewTokenStream(tc.input))
				require.NoError(t, err)
				require.NoError(t, err)
				require.NotNil(t, tb)
				require.Equal(t, tc.expected.Kind, tb.Kind)
				require.Equal(t, tc.expected.Text, tb.Text)
				require.Equal(t, tc.expected.HorizontalAlignment, tb.HorizontalAlignment)
				require.Equal(t, tc.expected.VerticalAlignment, tb.VerticalAlignment)
			})
		}
	})

	t.Run("legend forms", func(t *testing.T) {
		tests := []struct {
			name     string
			input    string
			expected ast.TextBlock
		}{
			{
				name:     "legend block with trailing alignment",
				input:    "legend right\n  Short legend\n  multiple lines\nendlegend\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "  Short legend\n  multiple lines", HorizontalAlignment: "right"},
			},
			{
				name:     "legend block with end legend space",
				input:    "legend\n  Short legend\nend legend\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "  Short legend"},
			},
			{
				name:     "legend block with preceding alignment",
				input:    "right legend\n  Short legend\nendlegend\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "  Short legend", HorizontalAlignment: "right"},
			},
			{
				name:     "legend single line",
				input:    "legend Single line note\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "Single line note"},
			},
			{
				name:     "legend with vertical and horizontal alignment",
				input:    "legend top left\n  Top left legend\nendlegend\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "  Top left legend", VerticalAlignment: "top", HorizontalAlignment: "left"},
			},
			{
				name:     "legend with preceding vertical alignment",
				input:    "bottom legend\n  Bottom legend\nendlegend\n",
				expected: ast.TextBlock{Kind: ast.BlockLegend, Text: "  Bottom legend", VerticalAlignment: "bottom"},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				tb, err := parseLayoutStatement(stream.NewTokenStream(tc.input))
				require.NoError(t, err)
				require.NoError(t, err)
				require.NotNil(t, tb)
				require.Equal(t, tc.expected.Kind, tb.Kind)
				require.Equal(t, tc.expected.Text, tb.Text)
				require.Equal(t, tc.expected.HorizontalAlignment, tb.HorizontalAlignment)
				require.Equal(t, tc.expected.VerticalAlignment, tb.VerticalAlignment)
			})
		}
	})

	t.Run("caption single line and block", func(t *testing.T) {
		t.Run("single line caption", func(t *testing.T) {
			input := "caption My Great Diagram\n"
			tb, err := parseLayoutStatement(stream.NewTokenStream(input))
			require.NoError(t, err)
			require.NotNil(t, tb)
			require.Equal(t, ast.BlockCaption, tb.Kind)
			require.Equal(t, "My Great Diagram", tb.Text)
		})

		t.Run("block caption", func(t *testing.T) {
			input := "caption\n  Line 1\n  Line 2\nend caption\n"
			tb, err := parseLayoutStatement(stream.NewTokenStream(input))
			require.NoError(t, err)
			require.NotNil(t, tb)
			require.Equal(t, ast.BlockCaption, tb.Kind)
			require.Equal(t, "  Line 1\n  Line 2", tb.Text)
		})
	})

	t.Run("title single line and block", func(t *testing.T) {
		t.Run("single line title", func(t *testing.T) {
			input := "title My Great Diagram\n"
			p := newParser(input)
			stmt, err := p.parseDiagramStatement()
			require.NoError(t, err)
			tb := stmt.(*ast.TextBlock)
			require.Equal(t, "My Great Diagram", p.ast.Title)
			require.Equal(t, ast.BlockTitle, tb.Kind)
			require.Equal(t, "My Great Diagram", tb.Text)
		})

		t.Run("block title", func(t *testing.T) {
			input := "title\n  Line 1\n  Line 2\nend title\n"
			p := newParser(input)
			stmt, err := p.parseDiagramStatement()
			require.NoError(t, err)
			tb := stmt.(*ast.TextBlock)
			require.Equal(t, "  Line 1\n  Line 2", p.ast.Title)
			require.Equal(t, ast.BlockTitle, tb.Kind)
			require.Equal(t, "  Line 1\n  Line 2", tb.Text)
		})
	})

	t.Run("diagram direction is not confused with layout alignment", func(t *testing.T) {
		input := "left to right direction\nclass A\n"
		p := NewParser(dialect.NewGoDialect())
		p.IsBoundless = true
		diag, err := p.Parse(input)
		require.NoError(t, err)

		dir, ok := diag.Statements[0].(*ast.DirectionCommand)
		require.True(t, ok)
		require.Equal(t, ast.LeftToRightDirection, dir.Direction)
	})

	t.Run("layout directive inside container", func(t *testing.T) {
		input := `package mypkg {
  legend
    Package legend
  endlegend
  class Foo
}
`
		cont, err := parseContainer(stream.NewTokenStream(input), parsingContext{dialect: dialect.NewGoDialect()})
		require.NoError(t, err)
		require.NotNil(t, cont)
		require.Len(t, cont.Statements, 2)

		tb, ok := cont.Statements[0].(*ast.TextBlock)
		require.True(t, ok)
		require.Equal(t, ast.BlockLegend, tb.Kind)
		require.Equal(t, "    Package legend", tb.Text)

		ent, ok := cont.Statements[1].(*ast.Entity)
		require.True(t, ok)
		testutil.SemanticEqual(t, identRef("Foo"), ent.Identifier)
	})
}

func TestParseLayoutDirectives_Errors(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		expectedKind ast.TextBlockKind
		errContains  string
	}{
		{
			name:         "title rejects prefix alignment",
			input:        "center title My Title\n",
			expectedKind: ast.BlockTitle,
			errContains:  "alignment are not supported",
		},
		{
			name:         "caption rejects prefix alignment",
			input:        "center caption My Caption\n",
			expectedKind: ast.BlockCaption,
			errContains:  "alignment are not supported",
		},
		{
			name:         "vertical alignment are not supported for header",
			input:        "top header My Header\n",
			expectedKind: ast.BlockHeader,
			errContains:  "Vertical alignment only supported for legend",
		},
		{
			name:         "vertical alignment are not supported for footer",
			input:        "bottom footer My Footer\n",
			expectedKind: ast.BlockFooter,
			errContains:  "Vertical alignment only supported for legend",
		},
		{
			name:         "duplicate horizontal alignment on header",
			input:        "header left right My Header\n",
			expectedKind: ast.BlockHeader,
			errContains:  "Horizontal alignment already set",
		},
		{
			name:         "duplicate horizontal alignment on footer",
			input:        "footer center left My Footer\n",
			expectedKind: ast.BlockFooter,
			errContains:  "Horizontal alignment already set",
		},
		{
			name:         "duplicate horizontal alignment on legend",
			input:        "legend left right My Legend\n",
			expectedKind: ast.BlockLegend,
			errContains:  "Horizontal alignment already set",
		},
		{
			name:         "duplicate vertical alignment on legend",
			input:        "legend top bottom My Legend\n",
			expectedKind: ast.BlockLegend,
			errContains:  "Vertical alignment already set",
		},
		{
			name:         "unclosed multi-line header block",
			input:        "header\n  line 1\n  line 2\n",
			expectedKind: ast.BlockHeader,
			errContains:  "unclosed header: expected end header",
		},
		{
			name:         "unclosed multi-line footer block",
			input:        "footer\n  line 1\n",
			expectedKind: ast.BlockFooter,
			errContains:  "unclosed footer: expected end footer",
		},
		{
			name:         "unclosed multi-line legend block",
			input:        "legend\n  line 1\n",
			expectedKind: ast.BlockLegend,
			errContains:  "unclosed legend: expected end legend",
		},
		{
			name:         "unclosed multi-line title block",
			input:        "title\n  line 1\n",
			expectedKind: ast.BlockTitle,
			errContains:  "unclosed title: expected end title",
		},
		{
			name:         "unclosed multi-line caption block",
			input:        "caption\n  line 1\n",
			expectedKind: ast.BlockCaption,
			errContains:  "unclosed caption: expected end caption",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tb, err := parseLayoutStatement(stream.NewTokenStream(tc.input))
			require.Nil(t, tb)
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.errContains)
		})
	}
}

func TestParseLayoutDirectives_Recovery(t *testing.T) {
	t.Run("layout statement with alignment error inside container preserves text block and container children", func(t *testing.T) {
		input := `package mypkg {
  header left right InPackageHeader
  class InnerService
}
`

		var diagnostics ast.DiagnosticList
		ctx := parsingContext{dialect: dialect.NewGoDialect(), diagnostics: &diagnostics}
		cont, err := parseContainer(stream.NewTokenStream(input), ctx)
		require.NoError(t, err)

		require.NotNil(t, cont)
		require.Len(t, diagnostics, 1)
		require.Contains(t, diagnostics[0].Message, "Horizontal alignment already set")

		require.Len(t, cont.Statements, 2)

		_, ok := cont.Statements[0].(*ast.BadStatement)
		require.True(t, ok)

		ent, ok := cont.Statements[1].(*ast.Entity)
		require.True(t, ok)
		require.Equal(t, "InnerService", ent.Identifier.EntityName())
	})

	t.Run("multiple layout errors in same diagram collects all diagnostics and retains all statements", func(t *testing.T) {
		input := `header left right BadHeader
top footer BadFooter
center title BadTitle
class FinalEntity
`

		p := NewParser(dialect.NewGoDialect())
		p.IsBoundless = true
		diag, err := p.Parse(input)

		require.Error(t, err)
		require.NotNil(t, diag)
		require.True(t, diag.HasErrors())
		require.Len(t, diag.Diagnostics, 3)

		require.Len(t, diag.Statements, 4)

		_, ok := diag.Statements[0].(*ast.BadStatement)
		require.True(t, ok)

		_, ok = diag.Statements[1].(*ast.BadStatement)
		require.True(t, ok)

		_, ok = diag.Statements[2].(*ast.BadStatement)
		require.True(t, ok)

		ent, ok := diag.Statements[3].(*ast.Entity)
		require.True(t, ok)
		require.Equal(t, "FinalEntity", ent.Identifier.EntityName())
	})
}
