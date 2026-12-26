package parser

import (
	"strings"
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"

	"github.com/stretchr/testify/require"
)

const (
	printerSpriteData = "NOtH3W0W208HxFz_kMAhj7lHWpa1XC716sz0Pq4MVPEWfBHIuxP3L6kbTcizR8tAhzaqFvXwvFfPEqm0"
	literalSpriteBody = "{\n  F0aB\n  0f1C\n}"
	singleLineSVG     = `<svg viewBox="0 0 8 8"><path d="M1 0l-1 1"/></svg>`
	multiLineSVG      = `<svg width="8" height="8">
  <g>` + "\n \t" + `
    <path d="M1 0l-1 1" />
  </g>
</svg>`
)

func TestParseSprite_Canonical(t *testing.T) {
	tests := []struct {
		name       string
		sourceName string
		sourceBody string
		wantBody   ast.SpriteBody
	}{
		{
			name:       "literal/mixed hex",
			sourceName: "$foo1",
			sourceBody: literalSpriteBody,
			wantBody:   &ast.SpriteLiteral{Rows: []string{"F0aB", "0f1C"}},
		},
		{
			name:       "literal/digits only",
			sourceName: "foo1",
			sourceBody: "{\n  0123\n}",
			wantBody:   &ast.SpriteLiteral{Rows: []string{"0123"}},
		},
		{
			name:       "svg/single line",
			sourceName: "foo1",
			sourceBody: singleLineSVG,
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: singleLineSVG}},
		},
		{
			name:       "svg/single line empty body",
			sourceName: "$foo1",
			sourceBody: `<svg width="8" height="8"></svg>`,
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: `<svg width="8" height="8"></svg>`}},
		},
		{
			name:       "svg/multiline",
			sourceName: "$foo1",
			sourceBody: multiLineSVG,
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: multiLineSVG}},
		},
		{
			name:       "svg/closing tag after last child",
			sourceName: "foo1",
			sourceBody: "<svg>\n  <path/></svg>",
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: "<svg>\n  <path/></svg>"}},
		},
		{
			name:       "svg/opening tag spans lines",
			sourceName: "foo1",
			sourceBody: "<svg\n  width=\"8\"\n  height=\"8\">\n</svg>",
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: "<svg\n  width=\"8\"\n  height=\"8\">\n</svg>"}},
		},
		{
			name:       "svg/consecutive blank lines",
			sourceName: "foo1",
			sourceBody: "<svg>\n \t\n\n  <path/>\n</svg>",
			wantBody:   &ast.SpriteSVG{Markup: ast.Ident{Literal: "<svg>\n \t\n\n  <path/>\n</svg>"}},
		},
		{
			name:       "encoded/4 gray levels",
			sourceName: "printer",
			sourceBody: "[2x3/4z] Ab-c_0",
			wantBody:   &ast.SpriteEncoded{Width: 2, Height: 3, GrayLevel: 4, Data: ast.Ident{Literal: "Ab-c_0"}},
		},
		{
			name:       "encoded/8 gray levels",
			sourceName: "$printer",
			sourceBody: "[15x15/8z] " + printerSpriteData,
			wantBody:   &ast.SpriteEncoded{Width: 15, Height: 15, GrayLevel: 8, Data: ast.Ident{Literal: printerSpriteData}},
		},
		{
			name:       "encoded/16 gray levels",
			sourceName: "$printer",
			sourceBody: "[15x15/16z] Ab-c_0",
			wantBody:   &ast.SpriteEncoded{Width: 15, Height: 15, GrayLevel: 16, Data: ast.Ident{Literal: "Ab-c_0"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const next = "class AfterSprite"
			input := "sprite " + tc.sourceName + " " + tc.sourceBody + "\n" + next
			ts := stream.NewTokenStream(input)
			sprite, err := parseSprite(ts)
			require.NoError(t, err)
			switch body := sprite.Body.(type) {
			case *ast.SpriteSVG:
				require.Equal(t, tc.sourceBody, input[body.Markup.Span.Start.Offset:body.Markup.Span.End.Offset])
			case *ast.SpriteEncoded:
				require.Equal(t, body.Data.Literal, input[body.Data.Span.Start.Offset:body.Data.Span.End.Offset])
			}
			want := &ast.Sprite{
				Name: ast.Ident{Literal: strings.TrimPrefix(tc.sourceName, "$")},
				Body: tc.wantBody,
			}
			testutil.SemanticEqual(t, want, sprite)

			require.Equal(t, tokenizer.NEWLINE, ts.Emit().Type)
			require.Equal(t, next, ts.ReadUntilNewline())
		})
	}
}

func TestParseSprite_Recovery(t *testing.T) {
	for _, tc := range []struct{ body, junk string }{
		{singleLineSVG, "class B"},
		{literalSpriteBody, "bad  \t tokens  "},
	} {
		t.Run(tc.junk, func(t *testing.T) {
			decl := "sprite $foo " + tc.body
			input := "@startuml\n" + decl + " " + tc.junk + "\nclass AfterSprite\n@enduml"
			diag, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.Error(t, err)
			require.Len(t, diag.Diagnostics, 1)
			require.Len(t, diag.Statements, 5)
			sprite := diag.Statements[1].(*ast.Sprite)
			require.Equal(t, decl, input[sprite.Span().Start.Offset:sprite.Span().End.Offset])
			bad := diag.Statements[2].(*ast.BadStatement)
			require.Equal(t, tc.junk, input[bad.Span().Start.Offset:bad.Span().End.Offset])
			require.Same(t, bad.Diagnostic, diag.Diagnostics[0])
			require.IsType(t, &ast.Entity{}, diag.Statements[3])
		})
	}

	t.Run("malformed header", func(t *testing.T) {
		const malformed = "sprite $foo [bad/4z]   data"
		input := "@startuml\n" + malformed + "\nclass AfterSprite\n@enduml"
		diag, err := NewParser(dialect.NewGoDialect()).Parse(input)
		require.Error(t, err)
		require.Len(t, diag.Statements, 4)
		bad := diag.Statements[1].(*ast.BadStatement)
		require.Equal(t, malformed, input[bad.Span().Start.Offset:bad.Span().End.Offset])
		require.IsType(t, &ast.Entity{}, diag.Statements[2])
	})

	t.Run("trailing comment", func(t *testing.T) {
		input := "@startuml\nsprite $foo " + singleLineSVG + " ' comment\n@enduml"
		diag, err := NewParser(dialect.NewGoDialect()).Parse(input)
		require.NoError(t, err)
		require.Len(t, diag.Statements[1].GetTrailingTrivia(), 1)
	})
}

func TestParseSprite_Errors(t *testing.T) {
	const encoded = " " + printerSpriteData
	tests := []struct {
		name        string
		input       string
		errContains string
	}{
		{
			name: "declaration/misspelled keyword",
			input: "sprit $foo1 " + literalSpriteBody,
			errContains: "expected 'sprite' keyword",
		},
		{
			name: "declaration/missing name",
			input: "sprite $ " + literalSpriteBody,
			errContains: "expected identifier",
		},
		{
			name: "declaration/wrong opener",
			input: "sprite $foo1 (" + literalSpriteBody[1:],
			errContains: "unexpected token in sprite body",
		},
		{
			name: "literal/non-hex digit",
			input: "sprite $foo1 " + strings.Replace(literalSpriteBody, "F0aB", "G0aB", 1),
			errContains:  "raster row",
		},
		{
			name: "literal/split row",
			input: "sprite $foo1 " + strings.Replace(literalSpriteBody, "F0aB", "F0 aB", 1),
			errContains:  "too many tokens on raster line",
		},
		{
			name: "literal/unclosed at EOF",
			input: "sprite $foo1 " + strings.TrimSuffix(literalSpriteBody, "}"),
			errContains: "expected }"},
		{
			name: "literal/unclosed at diagram end",
			input: "sprite $foo1 " + strings.TrimSuffix(literalSpriteBody, "}") + "@enduml",
			errContains: "expected }"},
		{
			name: "svg/misspelled root",
			input: "sprite foo1 " + strings.Replace(singleLineSVG, "<svg", "<svgg", 1),
			errContains:  "svg",
		},
		{
			name: "svg/missing final angle bracket",
			input: "sprite foo1 " + strings.TrimSuffix(singleLineSVG, ">"),
			errContains:  "</svg>",
		},
		{
			name:        "svg/misspelled closing tag",
			input:       "sprite foo1 " + strings.Replace(singleLineSVG, "</svg>", "</svgg>", 1),
			errContains: "</svg>",
		},
		{
			name:        "svg/missing closing line at EOF",
			input:       "sprite $foo1 " + strings.TrimSuffix(multiLineSVG, "</svg>"),
			errContains: "</svg>",
		},
		{
			name: "svg/missing closing line",
			input: "sprite $foo1 " + strings.TrimSuffix(multiLineSVG, "</svg>") + "@enduml",
			errContains:  "</svg>",
		},
		{
			name: "encoded/wrong dimension separator",
			input: "sprite $printer [15X15/8z]" + encoded,
			errContains: "size must be of form",
		},
		{
			name: "encoded/non-numeric width",
			input: "sprite $printer [a5x15/8z]" + encoded,
			errContains: "invalid syntax",
		},
		{
			name: "encoded/non-numeric height",
			input: "sprite $printer [15x1a/8z]" + encoded,
			errContains: "invalid syntax",
		},
		{
			name: "encoded/wrong level separator",
			input: "sprite $printer [15x15:8z]" + encoded,
			errContains: "expected slash",
		},
		{
			name: "encoded/missing gray level",
			input: "sprite $printer [15x15/]" + encoded,
			errContains: "expected gray level",
		},
		{
			name: "encoded/missing compression suffix",
			input: "sprite $printer [15x15/8]" + encoded,
			errContains: "",
		},
		{
			name: "encoded/extra suffix character",
			input: "sprite $printer [15x15/8zz]" + encoded,
			errContains: "malformed gray level",
		},
		{
			name: "encoded/unsupported gray level",
			input: "sprite $printer [15x15/9z]" + encoded,
			errContains: "invalid gray level",
		},
		{
			name: "encoded/unclosed header",
			input: "sprite $printer [15x15/8z" + encoded,
			errContains: "expected ]",
		},
		{
			name: "encoded/missing payload",
			input: "sprite $printer [15x15/8z]",
			errContains: "missing payload",
		},
		// {
		// 	name: "encoded/invalid payload character",
		// 	input: "sprite $printer [15x15/8z] !" + printerSpriteData[1:],
		// 	errContains: "",
		// },
		{
			name: "encoded/header before literal block",
			input: "sprite $printer [15x15/8z] {\n  F0aB\n}",
			errContains: "unexpected token after encoded image header",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts := stream.NewTokenStream(tc.input)
			sprite, err := parseSprite(ts)
			require.Error(t, err)
			require.ErrorContains(t, err, tc.errContains)
			require.Nil(t, sprite)
		})
	}
}
