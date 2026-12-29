package parser

import (
	"strings"
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"

	"github.com/stretchr/testify/require"
)

func TestVisibilityConsumesTarget(t *testing.T) {
	l, _ := stream.NewTokenStream("hide empty  members").EmitLine()
	cmd, err := parseVisibilityCommand(&l)
	require.NoError(t, err)
	require.Equal(t, "empty  members", cmd.Target)
	require.True(t, l.AssertEnd())
}

func TestScaleErrorPreservesNextStatement(t *testing.T) {
	for _, input := range []string{
		"scale", "scale max", "scale max 200", "scale ? extra", "scale 200 ? extra",
		"scale max 2/3", "scale max 1.5 width", "scale 200x100 width", "scale 200x 100 extra", "scale 1E3",
	} {
		t.Run(input, func(t *testing.T) {
			p := newDirectParser(input + "\nclass Next")
			stmt, err := p.parseDiagramStatement()
			require.Error(t, err)
			require.Nil(t, stmt)
			if i := strings.IndexByte(input, '?'); i >= 0 {
				require.Equal(t, uint(i), err.(ParserError).Span.Start.Offset)
			}
			require.Equal(t, "class", p.stream.PeekAt(0).Literal)
			next, err := p.parseDiagramStatement()
			require.NoError(t, err)
			require.Equal(t, "Next", next.(*ast.Entity).Identifier.EntityName())
		})
	}
}

func TestParseScaleCommand_Valid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ast.ScaleCommand
	}{
		// bare integer factor
		{
			name:  "scale 200",
			input: "scale 200",
			want:  ast.ScaleCommand{Lhs: "200"},
		},
		// decimal factors, digits preserved verbatim
		{
			name:  "scale 1.5",
			input: "scale 1.5",
			want:  ast.ScaleCommand{Lhs: "1", Sep: ".", Rhs: "5"},
		},
		{
			name:  "scale 1.50 keeps trailing zero",
			input: "scale 1.50",
			want:  ast.ScaleCommand{Lhs: "1", Sep: ".", Rhs: "50"},
		},
		{
			name:  "scale 1.05 keeps leading zero",
			input: "scale 1.05",
			want:  ast.ScaleCommand{Lhs: "1", Sep: ".", Rhs: "05"},
		},
		// fraction factor
		{
			name:  "scale 2/3",
			input: "scale 2/3",
			want:  ast.ScaleCommand{Lhs: "2", Sep: "/", Rhs: "3"},
		},
		// single dimension
		{
			name:  "scale 200 width",
			input: "scale 200 width",
			want:  ast.ScaleCommand{Lhs: "200", Unit: "width"},
		},
		{
			name:  "scale 200 height",
			input: "scale 200 height",
			want:  ast.ScaleCommand{Lhs: "200", Unit: "height"},
		},
		// boxes, both separators
		{
			name:  "scale 200*100",
			input: "scale 200*100",
			want:  ast.ScaleCommand{Lhs: "200", Sep: "*", Rhs: "100"},
		},
		{
			name:  "scale 200x100",
			input: "scale 200x100",
			want:  ast.ScaleCommand{Lhs: "200", Sep: "x", Rhs: "100"},
		},
		// scale with 'x' box edge cases
		{
			name:  "scale 200x 100",
			input: "scale 200x 100",
			want:  ast.ScaleCommand{Lhs: "200", Sep: "x", Rhs: "100"},
		},
		{
			name:  "scale 200 x100",
			input: "scale 200 x100",
			want:  ast.ScaleCommand{Lhs: "200", Sep: "x", Rhs: "100"},
		},
		// max variants
		{
			name:  "scale max 300*200",
			input: "scale max 300*200",
			want:  ast.ScaleCommand{IsMax: true, Lhs: "300", Sep: "*", Rhs: "200"},
		},
		{
			name:  "scale max 300x200",
			input: "scale max 300x200",
			want:  ast.ScaleCommand{IsMax: true, Lhs: "300", Sep: "x", Rhs: "200"},
		},
		{
			name:  "scale max 1024 width",
			input: "scale max 1024 width",
			want:  ast.ScaleCommand{IsMax: true, Lhs: "1024", Unit: "width"},
		},
		{
			name:  "scale max 800 height",
			input: "scale max 800 height",
			want:  ast.ScaleCommand{IsMax: true, Lhs: "800", Unit: "height"},
		},
		// whitespace tolerance
		{
			name:  "extra spaces",
			input: "scale   max   1024   width",
			want:  ast.ScaleCommand{IsMax: true, Lhs: "1024", Unit: "width"},
		},
		{name: "leading dot", input: "scale .5", want: ast.ScaleCommand{Lhs: ".5"}},
		{name: "trailing dot", input: "scale 1.", want: ast.ScaleCommand{Lhs: "1."}},
		{name: "trailing dot unit", input: "scale 1. width", want: ast.ScaleCommand{Lhs: "1.", Unit: "width"}},
		{name: "decimal unit", input: "scale 1.5 height", want: ast.ScaleCommand{Lhs: "1.5", Unit: "height"}},
		{name: "leading zeros", input: "scale 007", want: ast.ScaleCommand{Lhs: "007"}},
		{name: "zero width", input: "scale 0 width", want: ast.ScaleCommand{Lhs: "0", Unit: "width"}},
		{name: "spaced box", input: "scale 200 * 100", want: ast.ScaleCommand{Lhs: "200", Sep: "*", Rhs: "100"}},
		{name: "spaced x", input: "scale 200 x 100", want: ast.ScaleCommand{Lhs: "200", Sep: "x", Rhs: "100"}},
		{name: "integral decimal", input: "scale 1.00", want: ast.ScaleCommand{Lhs: "1.00"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseScale(l)
			require.NoError(t, err)
			require.Zero(t, l.Cursor)
			testutil.SemanticEqual(t, tc.want, got)
		})
	}
}

func TestParseScaleCommand_Errors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "no operand", input: "scale"},
		{name: "max without operand", input: "scale max"},
		{name: "non-numeric", input: "scale abc"},
		{name: "unknown unit", input: "scale 200 depth"},
		{name: "box with unit", input: "scale 200*100 width"},
		{name: "dangling decimal point", input: "scale ."},
		{name: "dangling slash", input: "scale 2/"},
		{name: "dangling box separator", input: "scale 200*"},
		{name: "two decimal points", input: "scale 1.2.3"},
		{name: "mixed separators", input: "scale 2/3*4"},
		{name: "hex", input: "scale 0x10"},
		{name: "scientific", input: "scale 1e3"},
		{name: "binary", input: "scale 0b11 width"},
		{name: "max integer", input: "scale max 200"},
		{name: "max decimal", input: "scale max 1.5"},
		{name: "max decimal unit", input: "scale max 1.5 width"},
		{name: "max fraction", input: "scale max 2/3"},
		{name: "compact box with unit", input: "scale 200x100 width"},
		{name: "trailing box tokens", input: "scale 200x 100 extra"},
		{name: "uppercase scientific", input: "scale 1E3"},
		{name: "decimal width", input: "scale 1.5 x 2"},
		{name: "decimal denominator", input: "scale 2/1.5"},
		{name: "leading dot with unit", input: "scale .5 width"},
		{name: "repeated x", input: "scale 2x3x4"},
		{name: "fraction unit", input: "scale 2/3 width"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseScale(l)
			require.Error(t, err)
			require.Nil(t, got)
			require.Zero(t, l.Cursor)
		})
	}
}
