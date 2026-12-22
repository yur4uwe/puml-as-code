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

type expectedBlockState byte

func TestParseEntityVisibility(t *testing.T) {
	diagram, err := NewParser(dialect.LaxDialect{}).Parse(`@startuml
+class Public
-class "Private"
package domain {
  #class Protected
  ~abstract class Internal
}
Public --> Private
@enduml
`)
	require.NoError(t, err)
	require.Equal(t, ast.VisibilityPublic, diagram.Statements[1].(*ast.Entity).Visibility)
	require.Equal(t, ast.VisibilityPrivate, diagram.Statements[2].(*ast.Entity).Visibility)
	children := diagram.Statements[3].(*ast.Container).Statements
	require.Equal(t, ast.VisibilityProtected, children[0].(*ast.Entity).Visibility)
	require.Equal(t, ast.VisibilityPackage, children[1].(*ast.Entity).Visibility)
	require.Equal(t, ast.EntityAbstractClass, children[1].(*ast.Entity).Kind)
	require.IsType(t, &ast.Relationship{}, diagram.Statements[4])
}

const (
	expectNoBlock expectedBlockState = iota
	expectBlockClosed
	expectBlockUnclosed
)

func TestParseEntity(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		bs     expectedBlockState
		kwType keyword.KeywordKind
		want   ast.Statement
	}{
		{
			name:   "simple class",
			input:  "class MyClass",
			kwType: keyword.Class,
			bs:     expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:   "abstract class",
			input:  "abstract class MyAbstractClass",
			kwType: keyword.Abstract,
			want: &ast.Entity{
				Identifier: identRef("MyAbstractClass"),
				Kind:       ast.EntityAbstractClass,
			},
		},
		{
			name:   "class with alias",
			input:  "class MyClass as \"MC\"",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Alias:      tokString("MC"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:   "class with stereotype",
			input:  "class MyClass <<Service>>",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Stereotype: tokStereo("Service"),
			},
		},
		{
			name:   "class with color",
			input:  "class MyClass #FF0000",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Style:      simpleEntStyle("FF0000"),
			},
		},
		{
			name:   "class with empty body",
			input:  "class MyClass {\n}",
			kwType: keyword.Class,
			bs:     expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:   "class def with all modifiers",
			input:  "class MyClass as \"MC\" <T> <<Database>> #FF0000",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Alias:      tokString("MC"),
				Kind:       ast.EntityClass,
				Generic:    "T",
				Stereotype: tokStereo("Database"),
				Style:      simpleEntStyle("FF0000"),
			},
		},
		{
			name:   "class with field member",
			input:  "class MyClass {\n  +field int\n}",
			kwType: keyword.Class,
			bs:     expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members: []ast.Member{
					&ast.FieldDeclaration{
						Visibility: ast.VisibilityPublic,
						Field: &dialect.GoField{
							Name: "field",
							Type: dialect.NamedRef("int"),
						},
					},
				},
			},
		},
		{
			name:   "class with package separator",
			input:  "class net.http.Client\n",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("Client", "net", "http"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:   "sketch field inside body",
			input:  "class MyClass {\n  untypedField\n}",
			kwType: keyword.Class,
			bs:     expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members: []ast.Member{
					&ast.FieldDeclaration{
						Field: &dialect.GoField{
							Name: "untypedField",
							Type: nil,
						},
					},
				},
			},
		},
		{
			name:   "class with generic",
			input:  "class List<T>",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("List"),
				Kind:       ast.EntityClass,
				Generic:    "T",
			},
		},
		{
			name:   "class with multiple generics",
			input:  "class Map<K, V>",
			kwType: keyword.Class,
			want: &ast.Entity{
				Identifier: identRef("Map"),
				Kind:       ast.EntityClass,
				Generic:    "K, V",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			p.stream = stream.NewTokenStream(tc.input)
			tok := p.stream.PeekAt(0)
			require.Equal(t, tc.kwType, keyword.Classify(tok.Literal))

			got, err := p.parseEntity()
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

			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseEntity_Errors(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		bs        expectedBlockState
		wantDiags []expectedDiag
		want      *ast.Entity
	}{
		{
			name:  "class with invalid alias (not a string)",
			input: "class MyClass as MC",
			bs:    expectNoBlock,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "entity name already set",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 17, Offset: 17},
						End:   tokenizer.Pos{Line: 0, Col: 18, Offset: 19},
					},
				},
			},
			want: nil,
		},
		{
			name:  "invalid alias",
			input: "class MyClass as",
			bs:    expectNoBlock,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected token for entity identifier or alias",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 15, Offset: 16},
						End:   tokenizer.Pos{Line: 0, Col: 15, Offset: 16},
					},
				},
			},
			want: nil,
		},
		{
			name:  "unclosed stereotype",
			input: "class MyClass <<Stereo",
			bs:    expectNoBlock,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected EOF",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 14, Offset: 14},
						End:   tokenizer.Pos{Line: 0, Col: 21, Offset: 22},
					},
				},
			},
			want: nil,
		},
		{
			name:  "unclosed stereotype with generic already set",
			input: "class MyClass<T> <<Stereo",
			bs:    expectNoBlock,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected EOF",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 17, Offset: 17},
						End:   tokenizer.Pos{Line: 0, Col: 24, Offset: 25},
					},
				},
			},
			want: nil,
		},
		{
			name:  "unclosed body",
			input: "class MyClass {",
			bs:    expectBlockUnclosed,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unclosed class: expected }",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 14, Offset: 14},
						End:   tokenizer.Pos{Line: 0, Col: 14, Offset: 15},
					},
				},
			},
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "unclosed body with member",
			input: "class MyClass {\n  +field int\n",
			bs:    expectBlockUnclosed,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unclosed class: expected }",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Line: 0, Col: 14, Offset: 14},
						End:   tokenizer.Pos{Line: 0, Col: 15, Offset: 15},
					},
				},
			},
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members: []ast.Member{
					&ast.FieldDeclaration{
						Visibility: ast.VisibilityPublic,
						Field: &dialect.GoField{
							Name: "field",
							Type: dialect.NamedRef("int"),
						},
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
			require.Equal(t, keyword.Class, keyword.Classify(tok.Literal))

			got, err := p.parseEntity()
			if tc.want == nil {
				require.Error(t, err)
				require.Nil(t, got)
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

			assertDiagsEqual(t, tc.wantDiags, p.ast.Diagnostics, got)
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseEntity_Recovery(t *testing.T) {
	fieldMember := &ast.FieldDeclaration{
		Visibility: ast.VisibilityPublic,
		Field: &dialect.GoField{
			Name: "field",
			Type: dialect.NamedRef("int"),
		},
	}

	tests := []struct {
		name  string
		input string
		bs    expectedBlockState
		want  *ast.Entity
	}{
		{
			name:  "restore to opening brace on invalid alias with block",
			input: "class MyClass as InvalidAlias {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on invalid alias with extra tokens before block",
			input: "class MyClass as InvalidAlias extra junk tokens {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on bad name token with block",
			input: "class 123 {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Kind:    ast.EntityClass,
				Members: []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on unexpected member in target ref with block",
			input: "class Foo.Bar() {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Kind:    ast.EntityClass,
				Members: []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on unclosed stereotype with block",
			input: "class MyClass <<unclosed {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on unclosed generic with block",
			input: "class MyClass <unclosed {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on missing tag identifier with block",
			input: "class MyClass $ {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on bad alias with generic, tags, and stereotype",
			input: "class MyClass as InvalidAlias <T> $tag <<stereo>> {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace on bad syntax with unclosed block",
			input: "class MyClass as InvalidAlias {\n  +field int\n",
			bs:    expectBlockUnclosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace preserving alias on unclosed generic with block",
			input: "class MyClass as \"MC\" <unclosed {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Alias:      tokString("MC"),
				Kind:       ast.EntityClass,
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to opening brace preserving generic on unclosed stereotype with block",
			input: "class MyClass <T> <<unclosed {\n  +field int\n}\nclass NextClass",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Generic:    "T",
				Members:    []ast.Member{fieldMember},
			},
		},
		{
			name:  "restore to newline on invalid alias without block",
			input: "class MyClass as InvalidAlias\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on invalid alias with extra tokens without block",
			input: "class MyClass as InvalidAlias extra junk tokens\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on bad name token without block",
			input: "class 123 extra junk\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Kind: ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on unexpected member in target ref without block",
			input: "class Foo.Bar() extra junk\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Kind: ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on unclosed generic without block",
			input: "class MyClass <unclosed generic\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on unclosed stereotype without block",
			input: "class MyClass <<unclosed stereotype\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on missing tag identifier without block",
			input: "class MyClass $\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on invalid tag token without block",
			input: "class MyClass $123\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "restore to newline on bad alias with generic, tags, and stereotype",
			input: "class MyClass as InvalidAlias <T> $tag <<stereo>>\nclass NextClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			p.stream = stream.NewTokenStream(tc.input)
			tok := p.stream.PeekAt(0)
			require.Equal(t, keyword.Class, keyword.Classify(tok.Literal))

			got, err := p.parseEntity()
			if err != nil {
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")

			switch tc.bs {
			case expectNoBlock:
				assertBlockBodyless(t, got)
			case expectBlockClosed:
				assertBlockClosed(t, got)
			case expectBlockUnclosed:
				assertBlockUnclosed(t, got)
			}

			testutil.SemanticEqual(t, tc.want, got)

			// Verify the parser restored its state to the opening brace or newline
			if tc.bs == expectBlockUnclosed {
				require.True(t, p.stream.AssertType(tokenizer.EOF), "expected stream to reach EOF on unclosed block")
			} else {
				// The stream should now be positioned at the newline separating statements.
				require.Equal(t, tokenizer.NEWLINE, p.stream.PeekAt(0).Type, "expected next token to be NEWLINE after recovery")

				// Consume newline and verify the subsequent statement parses cleanly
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

func TestParseFieldOrMethod(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		entryType   tokenizer.TokenType
		initialName string
		want        ast.Member
		expectErr   bool
	}{
		// Terminate fields with a newline because
		// parser will only stop collection when it sees a newline
		{
			name:        "simple field",
			input:       "name int\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "name",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.NamedRef("int"),
				},
			},
		},
		{
			name:        "pointer field",
			input:       "name *MyType\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "name",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.PointerTo(dialect.NamedRef("MyType")),
				},
			},
		},
		{
			name:        "slice field",
			input:       "name []int\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "name",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.SliceOf(dialect.NamedRef("int")),
				},
			},
		},
		{
			name:        "simple method",
			input:       "Method()\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "Method",
			want: &ast.MethodDeclaration{
				Method: &dialect.GoMethod{
					Name: "Method",
				},
			},
		},
		{
			name:        "method with parameters and return",
			input:       "Method(a int) error\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "Method",
			want: &ast.MethodDeclaration{
				Method: &dialect.GoMethod{
					Name: "Method",
					Parameters: []dialect.GoParameter{
						{Name: "a", Type: dialect.NamedRef("int")},
					},
					ReturnType: []dialect.GoParameter{
						{Type: dialect.NamedRef("error")},
					},
				},
			},
		},
		{
			name:        "method defined as method modifier but no params",
			input:       "{method} Method()\n",
			entryType:   tokenizer.LBRACE,
			initialName: "",
			want: &ast.MethodDeclaration{
				Modifiers: []string{"method"},
				Method: &dialect.GoMethod{
					Name: "Method",
				},
			},
		},
		{
			name:        "both field and method modifiers",
			input:       "{field} {method} Name()\n",
			entryType:   tokenizer.LBRACE,
			initialName: "",
			want:        nil,
			expectErr:   true,
		},
		{
			name:        "sketch field without type",
			input:       "name\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "name",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: nil,
				},
			},
			expectErr: false,
		},
		{
			name:        "invalid field (invalid syntax)",
			input:       "name : int\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "name",
			want:        nil,
			expectErr:   true,
		},
		{
			name:        "invalid method (unclosed param parenthesis)",
			input:       "Method(a int\n",
			entryType:   tokenizer.IDENTIFIER,
			initialName: "Method",
			want:        nil,
			expectErr:   true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := LineFromText(tc.input)
			entryTok := l.Peek()
			require.Equal(t, tc.entryType, entryTok.Type)
			if entryTok.Type == tokenizer.IDENTIFIER {
				require.Equal(t, tc.initialName, entryTok.Literal)
			}
			got, err := parseFieldOrMethod(&l, dialect.NewGoDialect())
			if tc.expectErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				testutil.SemanticEqual(t, tc.want, got)
			}
		})
	}
}

func TestParseEntityMember(t *testing.T) {
	tt := []struct {
		name      string
		input     string
		want      ast.Member
		expectErr bool
	}{
		{
			name:  "class separator dots",
			input: ".. separator ..",
			want: &ast.ClassSeparator{
				Label:     "separator",
				Type:      '.',
				TypeCount: 4,
			},
		},
		{
			name:  "class separator hyphens",
			input: "-- section --",
			want: &ast.ClassSeparator{
				Label:     "section",
				Type:      '-',
				TypeCount: 4,
			},
		},
		{
			name:  "public field member",
			input: "+field int\n",
			want: &ast.FieldDeclaration{
				Visibility: ast.VisibilityPublic,
				Field: &dialect.GoField{
					Name: "field",
					Type: dialect.NamedRef("int"),
				},
			},
		},
		{
			name:  "private method member",
			input: "-Method()\n",
			want: &ast.MethodDeclaration{
				Visibility: ast.VisibilityPrivate,
				Method: &dialect.GoMethod{
					Name: "Method",
				},
			},
		},
		{
			name:  "field with modifier",
			input: "{field} myField int\n",
			want: &ast.FieldDeclaration{
				Modifiers: []string{"field"},
				Field: &dialect.GoField{
					Name: "myField",
					Type: dialect.NamedRef("int"),
				},
			},
		},
		{
			name:      "unclosed modifier",
			input:     "{field myField int",
			expectErr: true,
		},
		{
			name:      "unexpected token in body",
			input:     "@invalid",
			expectErr: true,
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			input := "@startuml\nclass Example {\n" + tc.input + "\nnext int\n}\n@enduml"
			diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.NotNil(t, diagram)
			members := diagram.Statements[1].(*ast.Entity).Members
			require.Len(t, members, 2)
			require.Equal(t, "next", members[1].(*ast.FieldDeclaration).Field.(*dialect.GoField).Name)
			if tc.expectErr {
				require.Error(t, err)
				require.IsType(t, &ast.BadMember{}, members[0])
			} else {
				require.NoError(t, err)
				testutil.SemanticEqual(t, tc.want, members[0])
			}
		})
	}
}

func TestEntityMemberDialectFallback(t *testing.T) {
	diagram, err := NewParser(dialect.LaxDialect{}).Parse(`@startuml
class Example {
-- Foo
@custom
-- Public -- Methods ---
{static} name
}
@enduml`)
	require.NoError(t, err)
	members := diagram.Statements[1].(*ast.Entity).Members
	require.Len(t, members, 4)
	testutil.SemanticEqual(t, &ast.FieldDeclaration{
		Visibility: ast.VisibilityPrivate,
		Field:      &dialect.LaxField{Text: "- Foo"},
	}, members[0])
	testutil.SemanticEqual(t, &ast.FieldDeclaration{Field: &dialect.LaxField{Text: "@custom"}}, members[1])
	testutil.SemanticEqual(t, &ast.ClassSeparator{Type: '-', TypeCount: 4, Label: "Public -- Methods -"}, members[2])
	testutil.SemanticEqual(t, &ast.FieldDeclaration{
		Modifiers: []string{"static"},
		Field:     &dialect.LaxField{Text: "name"},
	}, members[3])
}

func TestEntityMemberLineBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"class Foo {}", ""},
		{"class Foo { name int\n}", "entity members must start on a new line"},
		{"class Foo {\n{static} name int }", "closing brace must start a new line"},
		{"class Foo { name int }", "entity members must start on a new line"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			diagram, err := NewParser(dialect.LaxDialect{}).Parse("@startuml\n" + tc.input + "\nclass Next\n@enduml")
			if tc.want == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.want)
			}
			require.Len(t, diagram.Statements, 4)
			require.Equal(t, "Next", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestInlineMemberRejectsClosingBrace(t *testing.T) {
	diagram, err := NewParser(dialect.LaxDialect{}).Parse("@startuml\npackage Foo {\nUser : +id int }\nclass Next\n@enduml")
	require.ErrorContains(t, err, "closing brace must start a new line")
	require.Len(t, diagram.Diagnostics, 1)
	require.Len(t, diagram.Statements, 4)
	require.Equal(t, "Next", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
}

func TestInlineMemberMetadata(t *testing.T) {
	const input = `@startuml
"User Account" /' target '/ : +id int ' field
net.http.Client : +data [] ' broken
Empty :
class Next
@enduml`
	diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
	require.Error(t, err)
	require.Len(t, diagram.Statements, 6)
	require.Len(t, diagram.Diagnostics, 2)
	im := diagram.Statements[1].(*ast.InlineMember)
	require.Equal(t, `"User Account" /' target '/ : +id int`, input[im.Span().Start.Offset:im.Span().End.Offset])
	span := im.Member.Span()
	require.Equal(t, "+id int", input[span.Start.Offset:span.End.Offset])
	require.Len(t, im.Member.GetLeadingTrivia(), 2)

	broken := diagram.Statements[2].(*ast.InlineMember)
	require.Nil(t, broken.Member)
	require.Len(t, broken.TrailingTrivia, 1)
	require.Same(t, broken, diagram.Diagnostics[0].Node)
	span = diagram.Diagnostics[0].Span
	require.Equal(t, "+data []", input[span.Start.Offset:span.End.Offset])

	empty := diagram.Statements[3].(*ast.InlineMember)
	require.Same(t, empty, diagram.Diagnostics[1].Node)
	require.Equal(t, 1, diagram.Diagnostics[1].ID)
	require.Equal(t, tokenizer.SourceSpan{Start: empty.Span().End, End: empty.Span().End}, diagram.Diagnostics[1].Span)
	require.Equal(t, "Next", diagram.Statements[4].(*ast.Entity).Identifier.EntityName())
}

func TestParseInlineMember(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		wantTargetName string
		wantMethod     bool
		wantField      bool
		wantModifiers  []string
		wantVisibility ast.VisibilityKind
	}{
		{
			name:           "field with visibility",
			input:          "Foo : +id string\n",
			wantTargetName: "Foo",
			wantField:      true,
			wantVisibility: ast.VisibilityPublic,
		},
		{
			name:           "method with visibility and params",
			input:          "Foo : +DoWork(ctx Context) error\n",
			wantTargetName: "Foo",
			wantMethod:     true,
			wantVisibility: ast.VisibilityPublic,
		},
		{
			name:           "field with static modifier",
			input:          "Foo : {static} count int\n",
			wantTargetName: "Foo",
			wantField:      true,
			wantModifiers: []string{
				"static",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var diagnostics ast.DiagnosticList
			member := parseInlineMember(LineFromText(tc.input), ".", dialect.NewGoDialect(), &diagnostics)
			require.Empty(t, diagnostics)
			require.Equal(t, tc.wantTargetName, member.Target.EntityName(), "expected entity %q but got %q", tc.wantTargetName, member.Target.EntityName())
			if tc.wantMethod {
				method, ok := member.Member.(*ast.MethodDeclaration)
				require.True(t, ok)
				require.Equal(t, tc.wantModifiers, method.Modifiers)
				require.Equal(t, tc.wantVisibility, method.Visibility)
			} else {
				field, ok := member.Member.(*ast.FieldDeclaration)
				require.True(t, ok)
				require.Equal(t, tc.wantModifiers, field.Modifiers)
				require.Equal(t, tc.wantVisibility, field.Visibility)
			}
		})
	}
}

func TestParseInlineMember_Errors(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		errContains string
	}{
		{
			name:        "missing colon after target identifier",
			input:       "Foo +id string\n",
			errContains: "Expected ':' after entity identifier",
		},
		{
			name:        "empty member after colon",
			input:       "Foo :\n",
			errContains: "expected at least one token",
		},
		{
			name:        "conflicting field and method modifiers",
			input:       "Foo : {field} {method} id int\n",
			errContains: "Cannot be field and method at the same time",
		},
		{
			name:        "unclosed method parameter list in GoDialect",
			input:       "Foo : +Execute(ctx Context\n",
			errContains: "parsing parameter list",
		},
		{
			name:        "invalid slice type in GoDialect",
			input:       "Foo : +data []\n",
			errContains: "expected type, got end of tokens",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var diagnostics ast.DiagnosticList
			im := parseInlineMember(LineFromText(tc.input), ".", dialect.NewGoDialect(), &diagnostics)
			require.Equal(t, "Foo", im.Target.EntityName())
			require.Nil(t, im.Member)
			require.Len(t, diagnostics, 1)
			require.Same(t, im, diagnostics[0].Node)
			require.Contains(t, diagnostics[0].Message, tc.errContains)
		})
	}
}

func TestParseInlineMember_Recovery(t *testing.T) {
	t.Run("statement level recovers past malformed inline member", func(t *testing.T) {
		input := "User : !@#$ invalid syntax\nValidB : +name string\n"

		p := Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
		stmt, err := p.parseDiagramStatement()
		require.NoError(t, err)
		imUser := stmt.(*ast.InlineMember)
		require.Equal(t, "User", imUser.Target.EntityName())
		testutil.SemanticEqual(t, identRef("User"), imUser.Target)
		require.Nil(t, imUser.Member)
		require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")
		require.Len(t, p.ast.Diagnostics, 1)

		// The stream should now be positioned at the newline separating statements.
		require.Equal(t, tokenizer.NEWLINE, p.stream.PeekAt(0).Type, "expected next token to be NEWLINE after recovery")

		// Consume newline and verify the subsequent statement parses cleanly
		p.stream.Emit()
		stmt, err = p.parseDiagramStatement()
		require.NoError(t, err)
		imB := stmt.(*ast.InlineMember)
		require.Equal(t, "ValidB", imB.Target.EntityName())
		require.NotNil(t, imB.Member)
	})

	t.Run("container level recovers past malformed inline member in body", func(t *testing.T) {
		input := `package mypkg {
  First : +a int
  User : !@#$ invalid
  Second : +b string
}`

		p := Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
		cont, err := p.parseContainer()
		require.NoError(t, err)

		require.NotNil(t, cont)
		require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax in container")
		require.Len(t, p.ast.Diagnostics, 1)

		require.Len(t, cont.Statements, 3)

		imFirst, ok := cont.Statements[0].(*ast.InlineMember)
		require.True(t, ok)
		require.Equal(t, "First", imFirst.Target.EntityName())

		imUser, ok := cont.Statements[1].(*ast.InlineMember)
		require.True(t, ok, "malformed inline member in container should be preserved as *ast.InlineMember")
		require.Equal(t, "User", imUser.Target.EntityName())
		require.Nil(t, imUser.Member)

		imSecond, ok := cont.Statements[2].(*ast.InlineMember)
		require.True(t, ok)
		require.Equal(t, "Second", imSecond.Target.EntityName())
	})

	t.Run("empty inline member at newline records diagnostic and parses subsequent entity", func(t *testing.T) {
		input := "User :\nclass Order\n"

		p := Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
		stmt, err := p.parseDiagramStatement()
		require.NoError(t, err)
		imUser := stmt.(*ast.InlineMember)
		require.Equal(t, "User", imUser.Target.EntityName())
		testutil.SemanticEqual(t, identRef("User"), imUser.Target)
		require.Nil(t, imUser.Member)
		require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")
		require.Len(t, p.ast.Diagnostics, 1)

		// The stream should now be positioned at the newline separating statements.
		require.Equal(t, tokenizer.NEWLINE, p.stream.PeekAt(0).Type, "expected next token to be NEWLINE after recovery")

		// Consume newline and verify the subsequent statement parses cleanly
		p.stream.Emit()
		nextTok := p.stream.PeekAt(0)
		require.Equal(t, keyword.Class, keyword.Classify(nextTok.Literal))
		nextEnt, err := p.parseEntity()
		require.NoError(t, err)
		require.NotNil(t, nextEnt)
		require.Equal(t, "Order", nextEnt.Identifier.EntityName())
	})

	t.Run("qualified target inline member error recovers to parse subsequent statement", func(t *testing.T) {
		input := "net.http.Client : !@#$ bad\nclass Server\n"

		p := NewParser(dialect.NewGoDialect())
		p.stream = stream.NewTokenStream(input)
		stmt, err := p.parseDiagramStatement()
		require.NoError(t, err)
		imClient := stmt.(*ast.InlineMember)
		require.Equal(t, "Client", imClient.Target.EntityName())
		testutil.SemanticEqual(t, identRef("Client", "net", "http"), imClient.Target)
		require.Nil(t, imClient.Member)
		require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")
		require.Len(t, p.ast.Diagnostics, 1)

		// The stream should now be positioned at the newline separating statements.
		require.Equal(t, tokenizer.NEWLINE, p.stream.PeekAt(0).Type, "expected next token to be NEWLINE after recovery")

		// Consume newline and verify the subsequent statement parses cleanly
		p.stream.Emit()
		nextTok := p.stream.PeekAt(0)
		require.Equal(t, keyword.Class, keyword.Classify(nextTok.Literal))
		nextEnt, err := p.parseEntity()
		require.NoError(t, err)
		require.NotNil(t, nextEnt)
		require.Equal(t, "Server", nextEnt.Identifier.EntityName())
	})
}

func TestParseEntityAndContainerTags(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		wantStereo *ast.Stereotype
		wantTags   []string
	}{
		{
			name:       "pre-stereotype tags",
			input:      "class Foo $tag1 $tag2 <<stereo>>\n",
			wantStereo: tokStereo("stereo"),
			wantTags:   []string{"tag1", "tag2"},
		},
		{
			name:       "post-stereotype tags",
			input:      "class Foo <<stereo>> $tag3\n",
			wantStereo: tokStereo("stereo"),
			wantTags:   []string{"tag3"},
		},
		{
			name:       "precedence: pre-stereotype tags override post-stereotype tags",
			input:      "class Foo $pre <<stereo>> $post\n",
			wantStereo: tokStereo("stereo"),
			wantTags:   []string{"pre"},
		},
		{
			name:       "standalone tag without stereotype",
			input:      "class Foo $alone\n",
			wantStereo: nil,
			wantTags:   []string{"alone"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}
			got, err := p.parseEntity()
			require.NoError(t, err)
			require.NotNil(t, got)
			testutil.SemanticEqual(t, tc.wantStereo, got.Stereotype)
			require.Equal(t, tc.wantTags, got.Tags)
		})
	}
}

func TestEntityStyle_Span(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSpan string
	}{
		{
			name:     "simple background color",
			input:    "class Foo #red\n",
			wantSpan: "#red",
		},
		{
			name:     "gradient background color",
			input:    "class Foo #red/blue\n",
			wantSpan: "#red/blue",
		},
		{
			name:     "key-val target styles",
			input:    "class Foo #back:red;header:blue;line:green;text:yellow\n",
			wantSpan: "#back:red;header:blue;line:green;text:yellow",
		},
		{
			name:     "line style dotted",
			input:    "class Foo #line.dotted;text:blue\n",
			wantSpan: "#line.dotted;text:blue",
		},
		{
			name:     "composite trailing line color",
			input:    "class Foo #red ##blue\n",
			wantSpan: "#red ##blue",
		},
		{
			name:     "composite trailing line style and color",
			input:    "class Foo #red ##[dashed]blue\n",
			wantSpan: "#red ##[dashed]blue",
		},
		{
			name:     "standalone double hash style",
			input:    "class Foo ##[bold]green\n",
			wantSpan: "##[bold]green",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}
			got, err := p.parseEntity()
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, got.Style)
			gotSpan := tc.input[got.Style.Span.Start.Offset:got.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}
