package stream

import (
	"testing"

	"github.com/stretchr/testify/require"

	"yur4uwe/pac/pkg/tokenizer"
)

func TestNewTokenStream(t *testing.T) {
	ts := NewTokenStream("")
	require.NotNil(t, ts)
	tok := ts.PeekRawTokenAt(0)
	require.Equal(t, tokenizer.EOF, tok.Type)
}

func TestPeekTokenAt(t *testing.T) {
	ts := NewTokenStream("package .\nset separator ::\npackage :: .")
	seq := []tokenizer.Token{
		{Type: tokenizer.IDENTIFIER, Literal: "package"},
		{Type: tokenizer.DOT, Literal: "."},
		{Type: tokenizer.NEWLINE, Literal: "\n"},
		{Type: tokenizer.IDENTIFIER, Literal: "set"},
		{Type: tokenizer.IDENTIFIER, Literal: "separator"},
		{Type: tokenizer.COLON, Literal: ":"},
		{Type: tokenizer.COLON, Literal: ":"},
		{Type: tokenizer.NEWLINE, Literal: "\n"},
		{Type: tokenizer.IDENTIFIER, Literal: "package"},
		{Type: tokenizer.COLON, Literal: ":"},
		{Type: tokenizer.COLON, Literal: ":"},
		{Type: tokenizer.DOT, Literal: "."},
	}

	for i, e := range seq {
		tok := ts.PeekRawTokenAt(i)
		require.Equal(t, e.Type, tok.Type, "Expected %d to be %s", i, e.Type.String())
		require.Equal(t, e.Literal, tok.Literal, "Expected %d to be %s", i, e.Literal)
	}
}

func TestStreamEmitRaw(t *testing.T) {
	ts := NewTokenStream("A /' comment '/ B")
	tokA := ts.EmitRaw()
	require.Equal(t, tokenizer.IDENTIFIER, tokA.Type)
	require.Equal(t, "A", tokA.Literal)

	tokC := ts.EmitRaw()
	require.Equal(t, tokenizer.COMMENT, tokC.Type)
	require.Equal(t, "comment", tokC.Literal)

	tokB := ts.EmitRaw()
	require.Equal(t, tokenizer.IDENTIFIER, tokB.Type)
	require.Equal(t, "B", tokB.Literal)
}
