package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func TestParseSkinparamSingleLine(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantName   string
		wantStereo string
		wantValue  string
	}{
		{
			name:      "gradient with backslash preserved",
			input:     "skinparam backgroundColor #red\\blue\n",
			wantName:  "backgroundColor",
			wantValue: "#red\\blue",
		},
		{
			name:      "quotes preserved in string value",
			input:     "skinparam defaultFontName \"Courier New\"\n",
			wantName:  "defaultFontName",
			wantValue: `"Courier New"`,
		},
		{
			name:      "numeric value",
			input:     "skinparam classAttributeIconSize 0\n",
			wantName:  "classAttributeIconSize",
			wantValue: "0",
		},
		{
			name:      "boolean value",
			input:     "skinparam shadowing false\n",
			wantName:  "shadowing",
			wantValue: "false",
		},
		{
			name:      "empty string",
			input:     "skinparam defaultFontName \"\"\n",
			wantName:  "defaultFontName",
			wantValue: "\"\"",
		},
		{
			name:      "semicolon terminated setting",
			input:     "skinparam backgroundColor red;\n",
			wantName:  "backgroundColor",
			wantValue: "red",
		},
		{
			name:      "dotted name",
			input:     "skinparam sequence.ArrowColor red\n",
			wantName:  "sequence.ArrowColor",
			wantValue: "red",
		},
		{
			name:       "middle stereotype",
			input:      "skinparam class<<Foo>>backgroundColor Wheat\n",
			wantName:   "classbackgroundColor",
			wantStereo: "Foo",
			wantValue:  "Wheat",
		},
		{
			name:       "end stereotype",
			input:      "skinparam class.BackgroundColor<< Bar >> DimGray\n",
			wantName:   "class.BackgroundColor",
			wantStereo: "Bar",
			wantValue:  "DimGray",
		},
		{
			name:       "end stereotype with space",
			input:      "skinparam class.BackgroundColor << Bar >> DimGray\n",
			wantName:   "class.BackgroundColor",
			wantStereo: "Bar",
			wantValue:  "DimGray",
		},
		{
			name:       "stereotype with spaces between words",
			input:      "skinparam class<<foo bar>>backgroundColor Wheat\n",
			wantName:   "classbackgroundColor",
			wantStereo: "foo bar",
			wantValue:  "Wheat",
		},
		{
			name:       "dotted target with middle stereotype",
			input:      "skinparam class.sub<<Foo>>param red\n",
			wantName:   "class.subparam",
			wantStereo: "Foo",
			wantValue:  "red",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var diagnostics ast.DiagnosticList
			stmt, err := parseSkinparamRoot(stream.NewTokenStream(tc.input), &diagnostics)
			require.Empty(t, diagnostics)
			require.NoError(t, err)

			setting, ok := stmt.(*ast.SkinparamSetting)
			require.True(t, ok)
			require.Equal(t, "skinparam", setting.Keyword)
			require.Equal(t, tc.wantName, setting.Name.Literal)
			var gotStereo string
			if setting.Stereotype != nil {
				gotStereo = setting.Stereotype.Value.Literal
			}
			require.Equal(t, tc.wantStereo, gotStereo)
			require.Equal(t, tc.wantValue, setting.Value)
		})
	}
}

func wantInvalidSkinparamTarget() *ast.BadStatement {
	span := tokenizer.SourceSpan{Start: tokenizer.Pos{Line: 1, Col: 1}}
	err := NewParserErrorAt(span, "expected valid skinparam target name")
	return &ast.BadStatement{Diagnostic: &ast.Diagnostic{
		Severity: ast.SeverityError,
		Message:  err.Error(),
		Err:      err,
	}}
}

func TestParseSkinparam_Errors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		bs          expectedBlockState
		errContains string
		want        ast.Statement
	}{
		{
			name:        "missing target after skinparam",
			input:       "skinparam\n",
			bs:          expectNoBlock,
			errContains: "expected valid skinparam target name",
			want:        nil,
		},
		{
			name:        "invalid target at root",
			input:       "skinparam @invalid\n",
			bs:          expectNoBlock,
			errContains: "expected valid skinparam target name",
			want:        nil,
		},
		{
			name:        "unterminated block error",
			input:       "skinparam class {\n BackgroundColor red\n",
			bs:          expectBlockUnclosed,
			errContains: "unclosed skinparam: expected }",
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
				Statements: []ast.Statement{
					&ast.SkinparamSetting{
						Name:  ast.Ident{Literal: "BackgroundColor"},
						Value: "red",
					},
				},
			},
		},
		{
			name:        "unterminated empty block",
			input:       "skinparam class {\n",
			bs:          expectBlockUnclosed,
			errContains: "unclosed skinparam: expected }",
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
			},
		},
		{
			name:        "unexpected token inside block",
			input:       "skinparam class {\n @invalid\n BackgroundColor red\n}\n",
			bs:          expectBlockClosed,
			errContains: "expected valid skinparam target name",
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
				Statements: []ast.Statement{
					wantInvalidSkinparamTarget(),
					&ast.SkinparamSetting{
						Name:  ast.Ident{Literal: "BackgroundColor"},
						Value: "red",
					},
				},
			},
		},
		{
			name:        "unterminated nested block",
			input:       "skinparam class {\n header {\n FontSize 12\n",
			bs:          expectBlockUnclosed,
			errContains: "unclosed skinparam: expected }",
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
				Statements: []ast.Statement{
					&ast.SkinparamBlock{
						Name: ast.Ident{Literal: "header"},
						Statements: []ast.Statement{
							&ast.SkinparamSetting{
								Name:  ast.Ident{Literal: "FontSize"},
								Value: "12",
							},
						},
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var diagnostics ast.DiagnosticList
			stmt, err := parseSkinparamRoot(stream.NewTokenStream(tc.input), &diagnostics)
			if tc.want == nil {
				require.Error(t, err)
				require.Nil(t, stmt)
				require.Contains(t, err.Error(), tc.errContains)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, stmt)
			require.NotEmpty(t, diagnostics)
			require.Equal(t, ast.SeverityError, diagnostics[0].Severity)
			require.Contains(t, diagnostics[0].Message, tc.errContains)

			switch tc.bs {
			case expectNoBlock:
				setting, ok := stmt.(*ast.SkinparamSetting)
				require.True(t, ok)
				require.Equal(t, "skinparam", setting.Keyword)
			case expectBlockClosed:
				block, ok := stmt.(*ast.SkinparamBlock)
				require.True(t, ok)
				assertBlockClosed(t, block)
			case expectBlockUnclosed:
				block, ok := stmt.(*ast.SkinparamBlock)
				require.True(t, ok)
				assertBlockUnclosed(t, block)
			}

			diagnostics[0].Node = nil // Break the diagnostic back-reference before comparing.
			testutil.SemanticEqual(t, tc.want, stmt)
		})
	}
}

func TestSkinparamMemberBoundaries(t *testing.T) {
	input := `skinparam {
 ' before
 Color red; FontSize 12 ' after
 Color green }
 Color black;
}`
	var diagnostics ast.DiagnosticList
	stmt, err := parseSkinparamRoot(stream.NewTokenStream(input), &diagnostics)
	require.NoError(t, err)
	require.Len(t, diagnostics, 2)

	block := stmt.(*ast.SkinparamBlock)
	assertBlockClosed(t, block)
	require.Len(t, block.Statements, 3)
	bad1 := block.Statements[0].(*ast.BadStatement)
	require.Same(t, bad1, diagnostics[0].Node)
	require.Equal(t, "FontSize", input[diagnostics[0].Span.Start.Offset:diagnostics[0].Span.End.Offset])
	require.Equal(t, "Color red; FontSize 12", input[bad1.Span().Start.Offset:bad1.Span().End.Offset])
	require.Len(t, bad1.LeadingTrivia, 1)
	require.Equal(t, "' before", bad1.LeadingTrivia[0].Text)
	require.Len(t, bad1.TrailingTrivia, 1)
	require.Equal(t, "' after", bad1.TrailingTrivia[0].Text)

	bad2 := block.Statements[1].(*ast.BadStatement)
	require.Equal(t, "Color green }", input[bad2.Span().Start.Offset:bad2.Span().End.Offset])

	setting := block.Statements[2].(*ast.SkinparamSetting)
	require.Equal(t, "black", setting.Value)
	require.Empty(t, setting.LeadingTrivia)
	require.Empty(t, setting.TrailingTrivia)
}

func TestParseSkinparam_Recovery(t *testing.T) {
	tests := []struct {
		name  string
		input string
		bs    expectedBlockState
		want  ast.Statement
	}{
		{
			name:  "restore to next property on invalid token",
			input: "skinparam class {\n @invalid\n BackgroundColor PaleGreen\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
				Statements: []ast.Statement{
					wantInvalidSkinparamTarget(),
					&ast.SkinparamSetting{
						Name:  ast.Ident{Literal: "BackgroundColor"},
						Value: "PaleGreen",
					},
				},
			},
		},
		{
			name:  "unterminated block at eof preserves statements",
			input: "skinparam class {\n BackgroundColor PaleGreen\n",
			bs:    expectBlockUnclosed,
			want: &ast.SkinparamBlock{
				Keyword: "skinparam",
				Name:    ast.Ident{Literal: "class"},
				Statements: []ast.Statement{
					&ast.SkinparamSetting{
						Name:  ast.Ident{Literal: "BackgroundColor"},
						Value: "PaleGreen",
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ts := stream.NewTokenStream(tc.input)
			var diagnostics ast.DiagnosticList
			stmt, err := parseSkinparamRoot(ts, &diagnostics)
			require.NoError(t, err)
			require.NotNil(t, stmt)
			require.NotEmpty(t, diagnostics)
			require.Equal(t, ast.SeverityError, diagnostics[0].Severity)

			block, ok := stmt.(*ast.SkinparamBlock)
			require.True(t, ok)

			diagnostics[0].Node = nil // Break the diagnostic back-reference before comparing.
			testutil.SemanticEqual(t, tc.want, stmt)

			if tc.bs == expectBlockUnclosed {
				assertBlockUnclosed(t, block)
				require.True(t, ts.AssertType(tokenizer.EOF), "expected stream to reach EOF on unclosed block")
			} else {
				assertBlockClosed(t, block)
				nextTok := ts.PeekAt(0)
				require.Equal(t, keyword.Class, keyword.Classify(nextTok.Literal))
				nextEnt, err := parseEntity(ts, ".", dialect.NewGoDialect(), &diagnostics)
				require.NoError(t, err)
				require.NotNil(t, nextEnt)
				require.Equal(t, "NextClass", nextEnt.Identifier.EntityName())
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Skinparam Block Tests (Individual Specialized Tests)
// -----------------------------------------------------------------------------

func TestParseSkinparamEmptyBlocks(t *testing.T) {
	for _, input := range []string{"skinparam {}", "skinparam class {}"} {
		var diagnostics ast.DiagnosticList
		stmt, err := parseSkinparamRoot(stream.NewTokenStream(input), &diagnostics)
		require.NoError(t, err)
		require.Empty(t, diagnostics)
		block := stmt.(*ast.SkinparamBlock)
		assertBlockClosed(t, block)
		require.Empty(t, block.Statements)
	}
}

func TestParseSkinparamAnonymousBlock(t *testing.T) {
	input := "skinparam {\n BackgroundColor PaleGreen\n}\n"
	var diagnostics ast.DiagnosticList
	stmt, err := parseSkinparamRoot(stream.NewTokenStream(input), &diagnostics)
	require.Empty(t, diagnostics)
	require.NoError(t, err)

	block, ok := stmt.(*ast.SkinparamBlock)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	assertBlockClosed(t, block)
	require.Equal(t, "skinparam", block.Keyword)
	require.Equal(t, "", block.Name.Literal)
	require.Len(t, block.Statements, 1)

	entry, ok := block.Statements[0].(*ast.SkinparamSetting)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	require.Equal(t, "BackgroundColor", entry.Name.Literal)
	require.Equal(t, "PaleGreen", entry.Value)
}

func TestParseSkinparamBlockWithStereotype(t *testing.T) {
	input := "skinparam class<<Special>> {\n BackgroundColor Gold\n}\n"
	var diagnostics ast.DiagnosticList
	stmt, err := parseSkinparamRoot(stream.NewTokenStream(input), &diagnostics)
	require.Empty(t, diagnostics)
	require.NoError(t, err)

	block, ok := stmt.(*ast.SkinparamBlock)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	assertBlockClosed(t, block)
	require.Equal(t, "class", block.Name.Literal)
	var gotStereo string
	if block.Stereotype != nil {
		gotStereo = block.Stereotype.Value.Literal
	}
	require.Equal(t, "Special", gotStereo)
	require.Len(t, block.Statements, 1)

	entry, ok := block.Statements[0].(*ast.SkinparamSetting)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	require.Equal(t, "BackgroundColor", entry.Name.Literal)
	require.Equal(t, "Gold", entry.Value)
}

func TestParseSkinparamNestedAndFlattening(t *testing.T) {
	input := `skinparam class {
 BackgroundColor PaleGreen
 !include_once common.puml;
 ' before header
 header { ' opener
     FontSize 12
     FontColor DarkGreen
 } ' closer
 ArrowColor SeaGreen
}
`
	var diagnostics ast.DiagnosticList
	stmt, err := parseSkinparamRoot(stream.NewTokenStream(input), &diagnostics)
	require.Empty(t, diagnostics)
	require.NoError(t, err)

	block, ok := stmt.(*ast.SkinparamBlock)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	assertBlockClosed(t, block)
	require.Equal(t, "class", block.Name.Literal)
	require.Len(t, block.Statements, 4)

	// BackgroundColor
	s1, ok := block.Statements[0].(*ast.SkinparamSetting)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	require.Equal(t, "BackgroundColor", s1.Name.Literal)

	// Directive
	include, ok := block.Statements[1].(*ast.IncludeDirective)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	require.Equal(t, "common.puml", include.Path)

	// Nested header block
	nested, ok := block.Statements[2].(*ast.SkinparamBlock)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	assertBlockClosed(t, nested)
	require.Equal(t, "header", nested.Name.Literal)
	require.Len(t, nested.Statements, 2)
	require.Equal(t, "header { ' opener\n     FontSize 12\n     FontColor DarkGreen\n }", input[nested.Span().Start.Offset:nested.Span().End.Offset])
	require.Len(t, nested.LeadingTrivia, 1)
	require.Equal(t, "' before header", nested.LeadingTrivia[0].Text)
	require.Len(t, nested.TrailingTrivia, 2)
	require.Equal(t, "' opener", nested.TrailingTrivia[0].Text)
	require.Equal(t, "' closer", nested.TrailingTrivia[1].Text)

	// ArrowColor
	s4, ok := block.Statements[3].(*ast.SkinparamSetting)
	require.True(t, ok, "expected skinparam block but got %T", stmt)
	require.Equal(t, "ArrowColor", s4.Name.Literal)

	// Test .Settings() flattening
	settings := block.Settings()
	require.Len(t, settings, 4)
	require.Equal(t, "class.BackgroundColor", settings[0].Key)
	require.Equal(t, "PaleGreen", settings[0].Value)
	require.Equal(t, "class.header.FontSize", settings[1].Key)
	require.Equal(t, "12", settings[1].Value)
	require.Equal(t, "class.header.FontColor", settings[2].Key)
	require.Equal(t, "DarkGreen", settings[2].Value)
	require.Equal(t, "class.ArrowColor", settings[3].Key)
	require.Equal(t, "SeaGreen", settings[3].Value)
}
