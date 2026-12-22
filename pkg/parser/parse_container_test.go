package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"
	"yur4uwe/pac/pkg/tokenizer/keyword"

	"github.com/stretchr/testify/require"
)

func TestParseContainer(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		kwType keyword.KeywordKind
		want   ast.Container
	}{
		{
			name:   "together empty newline",
			input:  "together\n",
			kwType: keyword.Together,
			want: ast.Container{
				Kind: ast.ContainerTogether,
			},
		},
		{
			name:   "together empty body",
			input:  "together {}",
			kwType: keyword.Together,
			want: ast.Container{
				Kind: ast.ContainerTogether,
			},
		},
		{
			name:   "together with single class",
			input:  "together {\nclass A\n}",
			kwType: keyword.Together,
			want: ast.Container{
				Kind: ast.ContainerTogether,
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "package simple identifier",
			input:  "package mypkg\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package string identifier and alias",
			input:  `package "My Package" as mypkg` + "\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Alias:      tokString("My Package"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package identifier and string alias",
			input:  `package mypkg as "My Package"` + "\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Alias:      tokString("My Package"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package identical identifier and alias",
			input:  "package mypkg as otherpkg\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("otherpkg"),
				Alias:      tokIdent("mypkg"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package with stereotype",
			input:  "package mypkg <<Service>>\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Stereotype: tokStereo("Service"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package with stereotype and color",
			input:  "package mypkg <<Service>> #green\n",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Stereotype: tokStereo("Service"),
				Style:      simpleContStyle("green"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package body with relationship and nested package",
			input:  "package mypkg {\nclass A\ntogether {\nclass B\n}\nA -> B\n}",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
					&ast.Container{
						Kind: ast.ContainerTogether,
						Statements: []ast.Statement{
							&ast.Entity{
								Identifier: identRef("B"),
								Kind:       ast.EntityClass,
							},
						},
					},
					&ast.Relationship{
						LHS: identRef("A"),
						RHS: identRef("B"),
						Arrow: ast.Arrow{
							Body:      '-',
							Right:     '>',
							BodyCount: 1,
						},
					},
				},
			},
		},
		{
			name:   "package with the keyword as a name in relationship",
			input:  "package p {\nclass folder {}\nfolder --> p\n}",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("p"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("folder"),
						Kind:       ast.EntityClass,
					},
					&ast.Relationship{
						LHS: identRef("folder"),
						RHS: identRef("p"),
						Arrow: ast.Arrow{
							Body:      '-',
							BodyCount: 2,
							Right:     '>',
						},
					},
				},
			},
		},
		{
			name:   "expect to correctly parse nested containers",
			input:  "package p.p {}",
			kwType: keyword.Package,
			want: ast.Container{
				Identifier: identRef("p", "p"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "package with body and color",
			input:  "package mypkg #red {\nclass A\n}",
			kwType: keyword.Package,
			want: ast.Container{
				Kind:       ast.ContainerPackage,
				Identifier: identRef("mypkg"),
				Style:      simpleContStyle("red"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		// --- Container keyword coverage ---
		{
			name:   "folder with body",
			input:  "folder myfolder {\nclass A\n}",
			kwType: keyword.Folder,
			want: ast.Container{
				Kind:       ast.ContainerFolder,
				Identifier: identRef("myfolder"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "frame with body",
			input:  "frame myframe {\nclass A\n}",
			kwType: keyword.Frame,
			want: ast.Container{
				Kind:       ast.ContainerFrame,
				Identifier: identRef("myframe"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "rectangle with body",
			input:  "rectangle myrect {\nclass A\n}",
			kwType: keyword.Rectangle,
			want: ast.Container{
				Kind:       ast.ContainerRectangle,
				Identifier: identRef("myrect"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "cloud with body",
			input:  "cloud mycloud {\nclass A\n}",
			kwType: keyword.Cloud,
			want: ast.Container{
				Kind:       ast.ContainerCloud,
				Identifier: identRef("mycloud"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "database with body",
			input:  "database mydb {\nclass A\n}",
			kwType: keyword.Database,
			want: ast.Container{
				Kind:       ast.ContainerDatabase,
				Identifier: identRef("mydb"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "node with body",
			input:  "node mynode {\nclass A\n}",
			kwType: keyword.Node,
			want: ast.Container{
				Kind:       ast.ContainerNode,
				Identifier: identRef("mynode"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "namespace with body",
			input:  "namespace myns {\nclass A\n}",
			kwType: keyword.Namespace,
			want: ast.Container{
				Kind:       ast.ContainerNamespace,
				Identifier: identRef("myns"),
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
		{
			name:   "folder empty body",
			input:  "folder myfolder {}",
			kwType: keyword.Folder,
			want: ast.Container{
				Kind:       ast.ContainerFolder,
				Identifier: identRef("myfolder"),
			},
		},
		{
			name:   "namespace with alias and stereotype",
			input:  `namespace myns as "My Namespace" <<API>>` + "\n",
			kwType: keyword.Namespace,
			want: ast.Container{
				Kind:       ast.ContainerNamespace,
				Identifier: identRef("myns"),
				Alias:      tokString("My Namespace"),
				Stereotype: tokStereo("API"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			p.stream = stream.NewTokenStream(tc.input)
			tok := p.stream.PeekAt(0)
			require.Equal(t, tc.kwType, keyword.Classify(tok.Literal))

			got, err := p.parseContainer()
			require.NoError(t, err)
			require.NotNil(t, got)
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseContainer_Errors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		kwType      keyword.KeywordKind
		bs          expectedBlockState
		errContains string
		want        *ast.Container
	}{
		{
			name:        "package incomplete alias",
			input:       "package mypkg as\n",
			kwType:      keyword.Package,
			bs:          expectNoBlock,
			errContains: "Expected identifier or string for container alias",
			want:        nil,
		},
		{
			name:        "package unclosed stereotype",
			input:       "package mypkg <<Service\n",
			kwType:      keyword.Package,
			bs:          expectNoBlock,
			errContains: "unexpected EOF",
			want:        nil,
		},
		{
			name:        "package unclosed body",
			input:       "package mypkg {\nclass A",
			kwType:      keyword.Package,
			bs:          expectBlockUnclosed,
			errContains: "unclosed package: expected }",
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{
					&ast.Entity{
						Identifier: identRef("A"),
						Kind:       ast.EntityClass,
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}
			tok := p.stream.PeekAt(0)
			require.Equal(t, tc.kwType, keyword.Classify(tok.Literal))

			got, err := p.parseContainer()
			if tc.want == nil {
				require.Error(t, err)
				require.Nil(t, got)
				require.Contains(t, err.Error(), tc.errContains)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)

			switch tc.bs {
			case expectNoBlock:
				assertBlockBodyless(t, got)
			case expectBlockClosed:
				assertBlockClosed(t, got)
			case expectBlockUnclosed:
				assertBlockUnclosed(t, got)
			}

			require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")
			require.NotEmpty(t, p.ast.Diagnostics)
			require.Contains(t, p.ast.Diagnostics[0].Message, tc.errContains)
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestContainerLineBoundaries(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"package P {}", ""},
		{"package P { class A\n}", "container statements must start on a new line"},
		{"package P {\nclass A }", "closing brace must start a new line"},
		{"package P {\nA --> B }", "closing brace must start a new line"},
		{"package P {\nA }--{ B\n}", ""},
	} {
		t.Run(tc.input, func(t *testing.T) {
			diagram, err := NewParser(dialect.NewGoDialect()).Parse("@startuml\n" + tc.input + "\nclass Next\n@enduml")
			if tc.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.want)
				require.Len(t, diagram.Diagnostics, 1)
			}
			require.Len(t, diagram.Statements, 4)
			require.Equal(t, "Next", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestParseContainer_Recovery(t *testing.T) {
	innerClassStmt := &ast.Entity{
		Identifier: identRef("InnerClass"),
		Kind:       ast.EntityClass,
	}

	badTok := tokenizer.Token{
		Type:    tokenizer.AT,
		Literal: "@",
		Span: tokenizer.SourceSpan{
			Start: tokenizer.Pos{Line: 1, Col: 2},
			End:   tokenizer.Pos{Line: 1, Col: 3},
		},
	}
	unexpectedErr := NewParserError(badTok, "Unexpected token")
	unexpectedStmt := &ast.BadStatement{
		Diagnostic: &ast.Diagnostic{
			ID:       0,
			Severity: ast.SeverityError,
			Message:  unexpectedErr.Error(),
			Err:      unexpectedErr,
		},
	}

	tests := []struct {
		name   string
		input  string
		kwType keyword.KeywordKind
		bs     expectedBlockState
		want   *ast.Container
	}{
		// 1. Invalid identifier
		{
			name:   "restore to opening brace on bad name token with block",
			input:  "package 123 {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on bad name token without block",
			input:  "package 123\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},
		{
			name:   "restore to newline on bad name token with extra junk without block",
			input:  "package 123 extra junk\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},

		// 2. Invalid alias
		{
			name:   "restore to opening brace on invalid alias with block",
			input:  "package mypkg as 123 {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to opening brace on invalid alias with extra tokens before block",
			input:  "package mypkg as 123 extra junk tokens {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on invalid alias without block",
			input:  "package mypkg as 123\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},
		{
			name:   "restore to newline on invalid alias with extra tokens without block",
			input:  "package mypkg as 123 extra junk tokens\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},

		// 3. Extra junk before block
		{
			name:   "restore to opening brace on extra junk before block",
			input:  "package mypkg as \"alias\" extra junk {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Alias:      tokString("alias"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on extra junk without block",
			input:  "package mypkg as \"alias\" extra junk\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Alias:      tokString("alias"),
				Kind:       ast.ContainerPackage,
			},
		},

		// 4. Unexpected member in target ref
		{
			name:   "restore to opening brace on unexpected member in target ref with block",
			input:  "package Foo.Bar() {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on unexpected member in target ref without block",
			input:  "package Foo.Bar() extra junk\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},

		// 5. Unclosed stereotype
		{
			name:   "restore to opening brace on unclosed stereotype with block",
			input:  "package mypkg <<unclosed {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on unclosed stereotype without block",
			input:  "package mypkg <<unclosed stereotype\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
			},
		},

		// 6. Malformed tags
		{
			name:   "restore to opening brace on missing tag identifier with block",
			input:  "package mypkg $ {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on missing tag identifier without block",
			input:  "package mypkg $\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
			},
		},
		{
			name:   "restore to opening brace on invalid tag token with block",
			input:  "package mypkg $123 {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on invalid tag token without block",
			input:  "package mypkg $123\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
			},
		},

		// 7. Bad alias with tags and stereotype
		{
			name:   "restore to opening brace on bad alias with tags and stereotype",
			input:  "package mypkg as 123 $tag <<stereo>> {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on bad alias with tags and stereotype",
			input:  "package mypkg as 123 $tag <<stereo>>\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerPackage,
			},
		},

		// 8. Unclosed block
		{
			name:   "restore to opening brace on bad syntax with unclosed block",
			input:  "package mypkg as 123 {\n  class InnerClass\n",
			kwType: keyword.Package,
			bs:     expectBlockUnclosed,
			want: &ast.Container{
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to opening brace on unclosed container block",
			input:  "package mypkg {\n  class InnerClass\n",
			kwType: keyword.Package,
			bs:     expectBlockUnclosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{innerClassStmt},
			},
		},

		// 9. Other container keywords
		{
			name:   "restore to opening brace on bad name token for node with block",
			input:  "node 123 {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Node,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Kind:       ast.ContainerNode,
				Statements: []ast.Statement{innerClassStmt},
			},
		},
		{
			name:   "restore to newline on invalid alias for folder without block",
			input:  "folder myfolder as 123\nclass NextClass",
			kwType: keyword.Folder,
			bs:     expectNoBlock,
			want: &ast.Container{
				Kind: ast.ContainerFolder,
			},
		},
		{
			name:   "restore to opening brace on extra junk before block for database",
			input:  "database mydb extra junk {\n  class InnerClass\n}\nclass NextClass",
			kwType: keyword.Database,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mydb"),
				Kind:       ast.ContainerDatabase,
				Statements: []ast.Statement{innerClassStmt},
			},
		},

		// 10. Unexpected token in body
		{
			name:   "package unexpected token in body with block",
			input:  "package mypkg {\n  @invalid\n}\nclass NextClass",
			kwType: keyword.Package,
			bs:     expectBlockClosed,
			want: &ast.Container{
				Identifier: identRef("mypkg"),
				Kind:       ast.ContainerPackage,
				Statements: []ast.Statement{unexpectedStmt},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}

			// 1. Validate keyword
			tok := p.stream.PeekAt(0)
			require.Equal(t, tc.kwType, keyword.Classify(tok.Literal))

			// 2. Parse unit under test
			got, err := p.parseContainer()
			if err != nil {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
			require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")

			// 3. Verify node body state via AST helper assertions
			switch tc.bs {
			case expectNoBlock:
				assertBlockBodyless(t, got)
			case expectBlockClosed:
				assertBlockClosed(t, got)
			case expectBlockUnclosed:
				assertBlockUnclosed(t, got)
			}

			for _, stmt := range got.Statements {
				if bad, ok := stmt.(*ast.BadStatement); ok && bad.Diagnostic != nil {
					bad.Diagnostic.Node = nil
				}
			}
			testutil.SemanticEqual(t, tc.want, got)

			// 4. Verify stream position after recovery
			if tc.bs == expectBlockUnclosed {
				require.True(t, p.stream.AssertType(tokenizer.EOF), "expected stream to reach EOF on unclosed block")
			} else {
				// Next token must be the separating newline
				require.Equal(t, tokenizer.NEWLINE, p.stream.PeekAt(0).Type, "expected next token to be NEWLINE after recovery")

				// 5. Canary assertion: consume newline and parse subsequent statement
				p.stream.Emit()
				nextTok := p.stream.PeekAt(0)
				require.Equal(t, keyword.Class, keyword.Classify(nextTok.Literal))
				nextEnt, err := p.parseEntity()
				require.NoError(t, err)
				require.NotNil(t, nextEnt)
				require.Equal(t, "NextClass", nextEnt.Identifier.EntityName())
			}
		})
	}
}

func TestContainerStyle_Span(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSpan string
	}{
		{
			name:     "simple background color",
			input:    "package mypkg #green\n",
			wantSpan: "#green",
		},
		{
			name:     "gradient background color",
			input:    "package mypkg #red/blue\n",
			wantSpan: "#red/blue",
		},
		{
			name:     "key-val target styles",
			input:    "package mypkg #back:red;line:green;text:yellow\n",
			wantSpan: "#back:red;line:green;text:yellow",
		},
		{
			name:     "line style dotted",
			input:    "package mypkg #line.dotted;text:blue\n",
			wantSpan: "#line.dotted;text:blue",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}
			got, err := p.parseContainer()
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, got.Style)
			gotSpan := tc.input[got.Style.Span.Start.Offset:got.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}
