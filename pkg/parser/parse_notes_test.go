package parser

import (
	"testing"

	"github.com/stretchr/testify/require"
	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer/keyword"
)

func TestParseNote(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  *ast.Note
	}{
		// 1. Relative/Directed Notes
		{
			name:  "relative note left with colon",
			input: "note left : some note text\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionLeft,
			},
		},
		{
			name:  "relative note right of target with colon",
			input: "note right of MyClass : some note text\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionRight,
				Target:    identRefPtr("MyClass"),
			},
		},
		{
			name:  "relative note top of target with package path and colon",
			input: "note top of pkg.MyClass : some note text\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionTop,
				Target:    identRefPtr("MyClass", "pkg"),
			},
		},
		{
			name:  "relative note top of target with color and colon",
			input: "note top of MyClass #green : some note text\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionTop,
				Target:    identRefPtr("MyClass"),
				Style:     simpleNoteStyle("green"),
			},
		},
		{
			name:  "relative note left with multiline",
			input: "note left\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionLeft,
			},
		},
		{
			name:  "relative note left of target multiline",
			input: "note left of MyClass\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionLeft,
				Target:    identRefPtr("MyClass"),
			},
		},
		{
			name:  "relative note right of target with color multiline",
			input: "note right of MyClass #blue\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:      ast.NoteRelative,
				Text:      "some note text",
				Direction: ast.DirectionRight,
				Target:    identRefPtr("MyClass"),
				Style:     simpleNoteStyle("blue"),
			},
		},

		// 2. Inline Alias Notes
		{
			name:  "inline alias note",
			input: `note "some note text" as N1` + "\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1"),
			},
		},
		{
			name:  "inline alias note with color",
			input: `note "some note text" as N1 #blue` + "\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1"),
				Style:      simpleNoteStyle("blue"),
			},
		},
		{
			name:  "inline alias note with qualified identifier",
			input: `note "some note text" as pkg.N1` + "\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1", "pkg"),
			},
		},

		// 3. Multiline Alias Notes
		{
			name:  "multiline alias note with newline",
			input: "note as N1\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1"),
			},
		},
		{
			name:  "multiline alias note with color",
			input: "note as N1 #red\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1"),
				Style:      simpleNoteStyle("red"),
			},
		},
		{
			name:  "multiline alias note with qualified identifier",
			input: "note as pkg.N1\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:       ast.NoteAlias,
				Text:       "some note text",
				Identifier: identRef("N1", "pkg"),
			},
		},

		// 4. Link Notes
		{
			name:  "link note on link with colon",
			input: "note on link : some note text\n",
			want: &ast.Note{
				Kind:   ast.NoteLink,
				Text:   "some note text",
				Target: identRefPtr("link"),
			},
		},
		{
			name:  "link note on link with color and colon",
			input: "note on link #yellow : some note text\n",
			want: &ast.Note{
				Kind:   ast.NoteLink,
				Text:   "some note text",
				Target: identRefPtr("link"),
				Style:  simpleNoteStyle("yellow"),
			},
		},
		{
			name:  "link note on link multiline",
			input: "note on link\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:   ast.NoteLink,
				Text:   "some note text",
				Target: identRefPtr("link"),
			},
		},
		{
			name:  "link note on link multiline with color",
			input: "note on link #cyan\nsome note text\nend note\n",
			want: &ast.Note{
				Kind:   ast.NoteLink,
				Text:   "some note text",
				Target: identRefPtr("link"),
				Style:  simpleNoteStyle("cyan"),
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			p.stream = stream.NewTokenStream(tc.input)
			tok := p.stream.PeekAt(0)
			require.Equal(t, keyword.Note, keyword.Classify(tok.Literal), "First token must be 'note' for test input: %q", tc.input)

			got, err := parseNote(p.stream, p.separator, &p.ast.Diagnostics)
			require.NoError(t, err)
			require.NotNil(t, got)
			require.False(t, p.ast.HasErrors(), "expected no diagnostics for valid note definition")
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseNote_Errors(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantDiags []expectedDiag
		want      *ast.Note
	}{
		// 1. Directed note errors
		{
			name:  "relative note invalid identifier after direction",
			input: "note left invalid : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected identifier after direction",
				},
			},
		},
		{
			name:  "relative note expected identifier for target",
			input: "note left of : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected identifier for target",
				},
			},
		},
		{
			name:  "relative note unexpected identifier for link target",
			input: "note left on MyClass : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected identifier for a note link target",
				},
			},
		},
		{
			name:  "relative note warning on link direction ignored",
			input: "note left on link : text\n",
			want: &ast.Note{
				Kind:      ast.NoteLink,
				Direction: ast.DirectionLeft,
				Target:    identRefPtr("link"),
				Text:      "text",
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityWarning,
					Msg:      "direction \"left\" is ignored for note on links",
				},
			},
		},

		// 2. Inline alias note errors
		{
			name:  "inline alias note missing as",
			input: "note \"some note text\" N1\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected alias keyword after note text",
				},
			},
		},
		{
			name:  "inline alias note missing identifier",
			input: "note \"some note text\" as\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected identifier after alias keyword",
				},
			},
		},
		{
			name:  "inline alias note unexpected tokens after alias",
			input: "note \"some note text\" as N1 extra tokens\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected tokens after inline alias note",
				},
			},
		},

		// 3. Multiline alias note errors
		{
			name:  "multiline alias note missing identifier with closed body",
			input: "note as\nsome note text\nend note\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected identifier after alias keyword",
				},
			},
		},
		{
			name:  "multiline alias note missing identifier and unclosed body",
			input: "note as\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected identifier after alias keyword",
				},
			},
		},
		{
			name:  "multiline alias note with colon (invalid newline) and closed body",
			input: "note as N1 : some note text\nbody\nend note\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected newline after alias note declaration",
				},
			},
		},
		{
			name:  "multiline alias note with colon and color (invalid) and closed body",
			input: "note as N1 #red : some note text\nbody\nend note\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected newline after alias note declaration",
				},
			},
		},

		// 4. Link note errors
		{
			name:  "unexpected identifier after note (link note invalid position)",
			input: "note of link : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected identifier after 'note'",
				},
			},
		},
		{
			name:  "link note expected link after note on with colon",
			input: "note on invalid : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected 'link' after 'note on'",
				},
			},
		},
		{
			name:  "link note expected link after note on with block",
			input: "note on invalid\ntext\nend note\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected 'link' after 'note on'",
				},
			},
		},
		{
			name:  "link note missing target and unclosed body",
			input: "note on\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected 'link' after 'note on'",
				},
			},
		},

		// 5. Entry point & Body errors
		{
			name:  "parseNote unexpected starting keyword",
			input: "note class : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected direction (left, right etc.), position or alias (as) after 'note', got class",
				},
			},
		},
		{
			name:  "parseNote unexpected starting token type",
			input: "note 123 : text\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected token in note definition",
				},
			},
		},
		{
			name:  "parseNoteBody unexpected body definition token",
			input: "note left @invalid\n",
			want:  nil,
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected ':' or newline after note definition",
				},
			},
		},
		{
			name:  "parseNoteBody unclosed multiline block",
			input: "note left\nsome unclosed text\n",
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unclosed note: expected end note",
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
			require.Equal(t, keyword.Note, keyword.Classify(tok.Literal))

			got, err := parseNote(p.stream, p.separator, &p.ast.Diagnostics)
			if tc.want == nil {
				require.ErrorContains(t, err, tc.wantDiags[0].Msg)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			require.True(t, p.ast.HasErrors(), "expected parser to record diagnostics on bad syntax")
			assertDiagsEqual(t, tc.wantDiags, p.ast.Diagnostics, got)
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseNote_Recovery(t *testing.T) {
	for _, input := range []string{
		"note left invalid : text\nclass NextClass",
		"note left invalid\nsome multiline text\nend note\nclass NextClass",
		"note left of : text\nclass NextClass",
		"note left of\nsome multiline text\nend note\nclass NextClass",
		"note left on MyClass : text\nclass NextClass",
		"note left on MyClass\nsome multiline text\nend note\nclass NextClass",
		"note \"some text\" as 123\nclass NextClass",
		"note \"some text\" N1\nclass NextClass",
		"note \"some text\" as N1 extra tokens\nclass NextClass",
		"note as 123\nsome note text\nend note\nclass NextClass",
		"note as N1 : invalid\nsome note text\nend note\nclass NextClass",
		"note on invalid : text\nclass NextClass",
		"note on invalid\nsome multiline text\nend note\nclass NextClass",
		"note 123 : text\nclass NextClass",
		"note class\nclass NextClass",
	} {
		t.Run(input, func(t *testing.T) {
			p := NewParser(dialect.NewGoDialect())
			diag, err := p.Parse("@startuml\n" + input + "\n@enduml")
			require.Error(t, err)
			require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
			next := diag.Statements[len(diag.Statements)-2]
			require.IsType(t, &ast.Entity{}, next)
			require.Equal(t, "NextClass", next.(*ast.Entity).Identifier.EntityName())
		})
	}

	for _, kind := range []string{"uml", "def"} {
		p := NewParser(dialect.NewGoDialect())
		input := "@start" + kind + "\nnote left ' comment\nsome text\nclass Foo\n@end" + kind
		diag, err := p.Parse(input)
		require.Error(t, err)
		require.Len(t, diag.Diagnostics, 1)
		require.ErrorIs(t, diag.Diagnostics[0], ast.ErrUnclosedBlock)
		require.Len(t, diag.Statements, 3)
		require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
		bad := diag.Statements[1].(*ast.BadStatement)
		require.Len(t, bad.TrailingTrivia, 1)
		require.Equal(t, "note left ' comment\nsome text\nclass Foo", input[bad.NodeSpan.Start.Offset:bad.NodeSpan.End.Offset])
		require.IsType(t, &ast.DiagramBound{}, diag.Statements[2])
	}
}

func TestParseNoteBody(t *testing.T) {
	body := "\r\n  first  \r\n}\r\n@enduml is text\r\n  ' comment\r\nlast\r\n"
	ts := stream.NewTokenStream("note left\r\n" + body + "\r\n  endnote\r\nclass A")
	note, err := parseNote(ts, ".", nil)
	require.NoError(t, err)
	require.Equal(t, body, note.Text)
	require.Equal(t, "class", ts.PeekAt(0).Literal)
}

func TestNoteStyle_Span(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSpan string
	}{
		{
			name:     "simple color",
			input:    "note left of Foo #red : text\n",
			wantSpan: "#red",
		},
		{
			name:     "gradient color",
			input:    "note right of Foo #red/blue : text\n",
			wantSpan: "#red/blue",
		},
		{
			name:     "inline alias note",
			input:    "note \"hello\" as N1 #green\n",
			wantSpan: "#green",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := Parser{
				stream:  stream.NewTokenStream(tc.input),
				Dialect: dialect.NewGoDialect(),
				ast:     &ast.Diagram{},
			}
			note, err := parseNote(p.stream, p.separator, &p.ast.Diagnostics)
			require.NoError(t, err)
			require.NotNil(t, note.Style)
			gotSpan := tc.input[note.Style.Span.Start.Offset:note.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}
