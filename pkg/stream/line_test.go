package stream

import (
	"testing"

	"github.com/stretchr/testify/require"
	"yur4uwe/pac/pkg/tokenizer"
)

func TestEmitLineBoundaries(t *testing.T) {
	for _, tc := range []struct {
		input string
		lines []string
	}{
		{"", nil},
		{"\n", []string{"\n"}},
		{"\n\n", []string{"\n", "\n"}},
		{"Foo", []string{"Foo"}},
		{"Foo\n", []string{"Foo\n"}},
		{"Foo\n\n", []string{"Foo\n", "\n"}},
		{"Foo\nBar", []string{"Foo\n", "Bar"}},
		{"Foo\nBar\n", []string{"Foo\n", "Bar\n"}},
		{"Foo\r\n \t", []string{"Foo\r\n"}},
		{"  \t\n  Foo  ", []string{"\n", "Foo  "}},
		{"  /' a\nb '/\n' tail", []string{"/' a\nb '/\n", "' tail"}},
	} {
		t.Run(tc.input, func(t *testing.T) {
			ts := NewTokenStream(tc.input)
			for _, raw := range tc.lines {
				// verify cursor of token stream hasn't moved
				before := ts.PeekRawTokenAt(0)
				peek := ts.PeekLine()
				require.False(t, peek.IsEOF())
				require.Equal(t, before, ts.PeekRawTokenAt(0))

				// verify that emit actually emits the same line that was peeked
				// AND that it corresponds to the actual source 1:1
				line := ts.EmitLine()
				require.False(t, line.IsEOF())
				require.Equal(t, peek, line)
				require.Equal(t, before.Span.Start, line.Span.Start)
				require.Equal(t, raw, line.Raw)
				require.Equal(t, raw, tc.input[line.Span.Start.Offset:line.Span.End.Offset])
			}
			require.True(t, ts.PeekLine().IsEOF())
			require.Zero(t, ts.EmitLine())
			require.True(t, ts.EmitLine().IsEOF())
			require.True(t, ts.AssertType(tokenizer.EOF))
		})
	}
}

func TestEmitLineAfterToken(t *testing.T) {
	input := "prefix  first  last ' tail\r\nnext"
	ts := NewTokenStream(input)
	ts.Emit()
	peek := ts.PeekLine()
	require.False(t, peek.IsEOF())
	require.Empty(t, ts.DumpCollectedTrivia())
	line := ts.EmitLine()
	require.False(t, line.IsEOF())
	require.Equal(t, peek, line)
	require.Equal(t, line.Tokens[0].Span.Start, line.Span.Start)
	require.Equal(t, "first  last ' tail\r\n", line.Raw)
	require.Equal(t, "first  last", line.ConsumeRemainingText())
	require.False(t, line.IsEOF())
	require.Equal(t, line.Tokens[1].Span.End, line.Peek().Span.Start)
	require.Len(t, ts.DumpCollectedTrivia(), 1)
	require.Equal(t, "next", ts.PeekAt(0).Literal)
}
