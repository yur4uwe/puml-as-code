package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"

	"github.com/stretchr/testify/require"
)

type expectedBlockState byte

func TestEntityHeaderLeavesBodyPending(t *testing.T) {
	l := stream.NewTokenStream(`~abstract class pkg::Item<T, U> $tag <<Service>> #red {}`).EmitLine()
	ent, err := parseEntityHeader(&l, "::")
	require.NoError(t, err)
	require.Equal(t, ast.VisibilityPackage, ent.Visibility)
	require.Equal(t, ast.EntityAbstractClass, ent.Kind)
	testutil.SemanticEqual(t, identRef("Item", "pkg"), ent.Identifier)
	require.Equal(t, "T, U", ent.Generic)
	require.Equal(t, "Service", ent.Stereotype.Value.Literal)
	require.Equal(t, []string{"tag"}, ent.Tags)
	require.Equal(t, "#red", l.Raw[ent.Style.Span.Start.Offset:ent.Style.Span.End.Offset])
	require.True(t, l.AssertType(tokenizer.LBRACE))
}

func TestBadEntityDoesNotCloseContainer(t *testing.T) {
	for _, input := range []string{
		"class A as 123 }",
		"class A }",
		"class A {\n} }",
	} {
		t.Run(input, func(t *testing.T) {
			source := "@startuml\npackage P {\n" + input + "\nclass Next\n@enduml"
			diagram, err := NewParser(dialect.LaxDialect{}).Parse(source)
			require.Error(t, err)
			require.Len(t, diagram.Diagnostics, 2)
			require.Len(t, diagram.Statements, 3)
			pkg := diagram.Statements[1].(*ast.Container)
			require.Len(t, pkg.Statements, 2)
			require.IsType(t, &ast.BadStatement{}, pkg.Statements[0])
			span := pkg.Statements[0].Span()
			require.Equal(t, input, source[span.Start.Offset:span.End.Offset])
			require.Same(t, pkg.Statements[0], diagram.Diagnostics[0].Node)
			if input == "class A }" {
				require.Contains(t, diagram.Diagnostics[0].Message, "unexpected trailing tokens")
			}
			require.Equal(t, "Next", pkg.Statements[1].(*ast.Entity).Identifier.EntityName())
			require.ErrorIs(t, diagram.Diagnostics[1], ast.ErrUnclosedBlock)
			require.Same(t, pkg, diagram.Diagnostics[1].Node)
			require.Zero(t, pkg.RBrace)
		})
	}
}

func TestEntityHeaderErrorAtLineEnd(t *testing.T) {
	const input = "@startuml\nclass A as ' missing alias\nclass Next\n@enduml"
	diagram, err := NewParser(dialect.LaxDialect{}).Parse(input)
	require.ErrorContains(t, err, "expected token for entity identifier or alias")
	require.Len(t, diagram.Diagnostics, 1)
	span := diagram.Diagnostics[0].Span
	bad := diagram.Statements[1].(*ast.BadStatement)
	require.Equal(t, tokenizer.SourceSpan{Start: bad.Span().End, End: bad.Span().End}, span)
	require.Equal(t, "class A as", input[bad.Span().Start.Offset:bad.Span().End.Offset])
	require.Len(t, bad.TrailingTrivia, 1)
	require.Equal(t, "Next", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
}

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
		name      string
		input     string
		bs        expectedBlockState
		want      *ast.Entity
		wantDiags []expectedDiag
	}{
		{
			name:  "simple class",
			input: "class MyClass",
			bs:    expectNoBlock,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "abstract class",
			input: "abstract class MyAbstractClass",
			want: &ast.Entity{
				Identifier: identRef("MyAbstractClass"),
				Kind:       ast.EntityAbstractClass,
			},
		},
		{
			name:  "class with alias",
			input: "class MyClass as \"MC\"",
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Alias:      tokString("MC"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "class with stereotype",
			input: "class MyClass <<Service>>",
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Stereotype: tokStereo("Service"),
			},
		},
		{
			name:  "class with color",
			input: "class MyClass #FF0000",
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
				Style:      simpleEntStyle("FF0000"),
			},
		},
		{
			name:  "single-line empty body",
			input: "class Next {}",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("Next"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "class with empty body",
			input: "class MyClass {\n}",
			bs:    expectBlockClosed,
			want: &ast.Entity{
				Identifier: identRef("MyClass"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "class def with all modifiers",
			input: "class MyClass as \"MC\" <T> <<Database>> #FF0000",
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
			name:  "class with field member",
			input: "class MyClass {\n  +field int\n}",
			bs:    expectBlockClosed,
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
			name:  "class with package separator",
			input: "class net.http.Client\n",
			want: &ast.Entity{
				Identifier: identRef("Client", "net", "http"),
				Kind:       ast.EntityClass,
			},
		},
		{
			name:  "sketch field inside body",
			input: "class MyClass {\n  untypedField\n}",
			bs:    expectBlockClosed,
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
			name:  "class with generic",
			input: "class List<T>",
			want: &ast.Entity{
				Identifier: identRef("List"),
				Kind:       ast.EntityClass,
				Generic:    "T",
			},
		},
		{
			name:  "class with multiple generics",
			input: "class Map<K, V>",
			want: &ast.Entity{
				Identifier: identRef("Map"),
				Kind:       ast.EntityClass,
				Generic:    "K, V",
			},
		},
		{
			name:  "pre-stereotype tags",
			input: "class Foo $tag1 $tag2 <<stereo>>",
			want: &ast.Entity{
				Identifier: identRef("Foo"),
				Kind:       ast.EntityClass,
				Tags:       []string{"tag1", "tag2"},
				Stereotype: tokStereo("stereo"),
			},
		},
		{
			name:  "post-stereotype tags",
			input: "class Foo <<stereo>> $tag3",
			want: &ast.Entity{
				Identifier: identRef("Foo"),
				Kind:       ast.EntityClass,
				Tags:       []string{"tag3"},
				Stereotype: tokStereo("stereo"),
			},
		},
		{
			name:  "pre-stereotype tags take precedence",
			input: "class Foo $pre <<stereo>> $post",
			want: &ast.Entity{
				Identifier: identRef("Foo"),
				Kind:       ast.EntityClass,
				Tags:       []string{"pre"},
				Stereotype: tokStereo("stereo"),
			},
		},
		{
			name:  "standalone tag",
			input: "class Foo $alone",
			want: &ast.Entity{
				Identifier: identRef("Foo"),
				Kind:       ast.EntityClass,
				Tags:       []string{"alone"},
			},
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
			var diagnostics ast.DiagnosticList
			got, err := parseEntity(stream.NewTokenStream(tc.input), ".", dialect.NewGoDialect(), &diagnostics)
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
			assertDiagsEqual(t, tc.wantDiags, diagnostics, got)

			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseEntity_Recovery(t *testing.T) {
	for _, tc := range []struct{ input, message, highlight string }{
		{"class MyClass as MC", "entity name already set", "MC"},
		{"class MyClass as", "expected token for entity identifier or alias", ""},
		{"class MyClass as InvalidAlias {", "entity name already set", "InvalidAlias"},
		{"class 123 {", "expected token for entity identifier or alias", "123"},
		{"class Foo.Bar() {", "entity name contains unexpected member", "Foo"},
		{"class MyClass <<unclosed {", "unexpected EOF", "class MyClass <<unclosed {"},
		{"class MyClass <unclosed {", "unexpected EOF", "class MyClass <unclosed {"},
		{"class MyClass $ {", "expected identifier", "$"},
		{"class MyClass <unclosed generic", "unexpected EOF", "class MyClass <unclosed generic"},
		{"class MyClass <<Stereo", "unexpected EOF", "class MyClass <<Stereo"},
		{"class MyClass<T> <<Stereo", "unexpected EOF", "class MyClass<T> <<Stereo"},
		{"class MyClass $", "expected identifier", "$"},
		{"class MyClass $123", "expected identifier", "$"},
		{"class A @enduml", "unexpected trailing tokens", "@enduml"},
		{"class A { id int }", "entity members must start on a new line", "id"},
		{"class A { {static}", "entity members must start on a new line", "{"},
		{"class A { id int", "entity members must start on a new line", "id"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			input := "@startuml\n" + tc.input + "\nclass NextClass\n@enduml"
			diagram, err := NewParser(dialect.NewGoDialect()).Parse(input)
			require.ErrorContains(t, err, tc.message)
			require.Len(t, diagram.Diagnostics, 1)
			require.Len(t, diagram.Statements, 4)
			bad := diagram.Statements[1].(*ast.BadStatement)
			require.Equal(t, tc.input, input[bad.Span().Start.Offset:bad.Span().End.Offset])
			diag := diagram.Diagnostics[0]
			require.Same(t, bad, diag.Node)
			require.Equal(t, ast.SeverityError, diag.Severity)
			require.Equal(t, tc.highlight, input[diag.Span.Start.Offset:diag.Span.End.Offset])
			require.Equal(t, "NextClass", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestParseFieldOrMethod(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      ast.Member
		expectErr bool
	}{
		{
			name:  "simple field",
			input: "name int\n",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.NamedRef("int"),
				},
			},
		},
		{
			name:  "pointer field",
			input: "name *MyType\n",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.PointerTo(dialect.NamedRef("MyType")),
				},
			},
		},
		{
			name:  "slice field",
			input: "name []int\n",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: dialect.SliceOf(dialect.NamedRef("int")),
				},
			},
		},
		{
			name:  "simple method",
			input: "Method()\n",
			want: &ast.MethodDeclaration{
				Method: &dialect.GoMethod{
					Name: "Method",
				},
			},
		},
		{
			name:  "method with parameters and return",
			input: "Method(a int) error\n",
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
			name:  "method defined as method modifier but no params",
			input: "{method} Method()\n",
			want: &ast.MethodDeclaration{
				Modifiers: []string{"method"},
				Method: &dialect.GoMethod{
					Name: "Method",
				},
			},
		},
		{
			name:      "both field and method modifiers",
			input:     "{field} {method} Name()\n",
			want:      nil,
			expectErr: true,
		},
		{
			name:  "sketch field without type",
			input: "name\n",
			want: &ast.FieldDeclaration{
				Field: &dialect.GoField{
					Name: "name",
					Type: nil,
				},
			},
			expectErr: false,
		},
		{
			name:      "invalid field (invalid syntax)",
			input:     "name : int\n",
			want:      nil,
			expectErr: true,
		},
		{
			name:      "invalid method (unclosed param parenthesis)",
			input:     "Method(a int\n",
			want:      nil,
			expectErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := stream.NewTokenStream(tc.input).EmitLine()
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
		name    string
		input   string
		want    ast.Member
		wantErr string
		errText string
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
			name:    "unclosed modifier",
			input:   "{field myField int",
			wantErr: "unexpected EOF",
		},
		{
			name:    "unexpected token in body",
			input:   "@invalid",
			wantErr: "expected identifier for a field name",
		},
		{
			name:    "misplaced closing brace",
			input:   "{static} name int }",
			wantErr: "closing brace must start a new line",
			errText: "}",
		},
	}

	for _, tc := range tt {
		t.Run(tc.name, func(t *testing.T) {
			input := "class Example {\n" + tc.input + "\nnext int\n}\nclass Next {}"
			ts := stream.NewTokenStream(input)
			var diagnostics ast.DiagnosticList
			ent, err := parseEntity(ts, ".", dialect.NewGoDialect(), &diagnostics)
			require.NoError(t, err)
			assertBlockClosed(t, ent)
			require.Equal(t, "class Next {}", ts.PeekLine().Raw)
			members := ent.Members
			require.Len(t, members, 2)
			require.Equal(t, "next", members[1].(*ast.FieldDeclaration).Field.(*dialect.GoField).Name)
			if tc.wantErr != "" {
				require.Len(t, diagnostics, 1)
				require.Contains(t, diagnostics[0].Message, tc.wantErr)
				require.IsType(t, &ast.BadMember{}, members[0])
				require.Same(t, members[0], diagnostics[0].Node)
				if tc.errText != "" {
					span := diagnostics[0].Span
					require.Equal(t, tc.errText, input[span.Start.Offset:span.End.Offset])
					require.Equal(t, tc.input, input[members[0].Span().Start.Offset:members[0].Span().End.Offset])
				}
			} else {
				require.Empty(t, diagnostics)
				testutil.SemanticEqual(t, tc.want, members[0])
			}
		})
	}
}

func TestEntityMemberDialectFallback(t *testing.T) {
	ts := stream.NewTokenStream(`class Example {
-- Foo
@custom
-- Public -- Methods ---
{static} name
}`)
	var diagnostics ast.DiagnosticList
	ent, err := parseEntity(ts, ".", dialect.LaxDialect{}, &diagnostics)
	require.NoError(t, err)
	require.Empty(t, diagnostics)
	members := ent.Members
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

func TestInlineMemberRejectsClosingBrace(t *testing.T) {
	diagram, err := NewParser(dialect.LaxDialect{}).Parse("@startuml\npackage Foo {\nUser : +id int }\n}\nclass Next\n@enduml")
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
			l := stream.NewTokenStream(tc.input).EmitLine()
			member := parseInlineMember(l, ".", dialect.NewGoDialect(), &diagnostics)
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
			l := stream.NewTokenStream(tc.input).EmitLine()
			im := parseInlineMember(l, ".", dialect.NewGoDialect(), &diagnostics)
			require.Equal(t, "Foo", im.Target.EntityName())
			require.Nil(t, im.Member)
			require.Len(t, diagnostics, 1)
			require.Same(t, im, diagnostics[0].Node)
			require.Contains(t, diagnostics[0].Message, tc.errContains)
		})
	}
}

func TestParseInlineMember_Recovery(t *testing.T) {
	for _, tc := range []struct {
		input  string
		target ast.TargetRef
		next   string
	}{
		{"User : !@#$ invalid syntax", identRef("User"), "ValidB : +name string"},
		{"User :", identRef("User"), "class Order"},
		{"net.http.Client : !@#$ bad", identRef("Client", "net", "http"), "class Order"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			diagram, err := NewParser(dialect.NewGoDialect()).Parse("@startuml\n" + tc.input + "\n" + tc.next + "\n@enduml")
			require.Error(t, err)
			require.Len(t, diagram.Diagnostics, 1)
			require.Len(t, diagram.Statements, 4)
			im := diagram.Statements[1].(*ast.InlineMember)
			testutil.SemanticEqual(t, tc.target, im.Target)
			require.Nil(t, im.Member)
			require.Same(t, im, diagram.Diagnostics[0].Node)
			if tc.next == "class Order" {
				require.Equal(t, "Order", diagram.Statements[2].(*ast.Entity).Identifier.EntityName())
			} else {
				next := diagram.Statements[2].(*ast.InlineMember)
				require.Equal(t, "ValidB", next.Target.EntityName())
				require.NotNil(t, next.Member)
			}
		})
	}
}

func TestContainerInlineMemberRecovery(t *testing.T) {
	input := `package mypkg {
  First : +a int
  User : !@#$ invalid
  Second : +b string
}`

	var diagnostics ast.DiagnosticList
	ctx := parsingContext{dialect: dialect.NewGoDialect(), diagnostics: &diagnostics}
	cont, err := parseContainer(stream.NewTokenStream(input), ctx)
	require.NoError(t, err)

	require.NotNil(t, cont)
	require.Len(t, diagnostics, 1)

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
			l := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseEntityHeader(&l, ".")
			require.NoError(t, err)
			require.True(t, l.AssertEnd())
			require.NotNil(t, got)
			require.NotNil(t, got.Style)
			gotSpan := tc.input[got.Style.Span.Start.Offset:got.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}
