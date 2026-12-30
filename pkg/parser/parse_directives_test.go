package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"
	"yur4uwe/pac/pkg/stream"

	"github.com/stretchr/testify/require"
)

func TestParseIncludeDirectives(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ast.IncludeDirective
	}{
		{
			name:  "include simple path",
			input: "!include common.puml",
			want: ast.IncludeDirective{
				Kind: ast.IncludeOnce,
				Path: "common.puml",
			},
		},
		{
			name:  "include_once with path",
			input: "!include_once ./types/models.puml",
			want: ast.IncludeDirective{
				Kind: ast.IncludeOnce,
				Path: "./types/models.puml",
			},
		},
		{
			name:  "include_many with path",
			input: "!include_many base.puml",
			want: ast.IncludeDirective{
				Kind: ast.IncludeMany,
				Path: "base.puml",
			},
		},
		{
			name:  "include with diagram tag",
			input: "!include common.puml!diagram1",
			want: ast.IncludeDirective{
				Kind: ast.IncludeOnce,
				Path: "common.puml",
				Tag:  "diagram1",
			},
		},
		{
			name:  "include_many with diagram tag index",
			input: "!include_many common.puml!0",
			want: ast.IncludeDirective{
				Kind: ast.IncludeMany,
				Path: "common.puml",
				Tag:  "0",
			},
		},
		{
			name:  "incomplete include without path",
			input: "!include",
			want: ast.IncludeDirective{
				Kind: ast.IncludeOnce,
				Path: "",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := stream.NewTokenStream(tt.input).EmitLine()
			l.Emit()
			got, err := parseIncludeDirective(&l)

			require.NoError(t, err)
			require.NotNil(t, got)
			require.Equal(t, tt.want.Kind, got.Kind)
			require.Equal(t, tt.want.Path, got.Path)
			require.Equal(t, tt.want.Tag, got.Tag)
			testutil.SemanticEqual(t, tt.want, got)
		})
	}
}

func TestParseDirectiveRecovery(t *testing.T) {
	t.Run("include tag rejects trailing tokens", func(t *testing.T) {
		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse("@startuml\n!include file.puml!tag junk\nclass Next\n@enduml")
		require.ErrorContains(t, err, "Unexpected tokens after include tag")
		require.Len(t, diag.Diagnostics, 1)
		require.Len(t, diag.Statements, 4)
		require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
		require.Equal(t, "Next", diag.Statements[2].(*ast.Entity).Identifier.EntityName())
	})

	t.Run("unsupported directive preserves the next declaration", func(t *testing.T) {
		p := NewParser(dialect.NewGoDialect())
		diag, err := p.Parse("@startuml\n!bogus\nclass Next\n@enduml")

		require.Error(t, err)
		require.Len(t, diag.Diagnostics, 1)
		require.Len(t, diag.Statements, 4)
		require.IsType(t, &ast.BadStatement{}, diag.Statements[1])
		next, ok := diag.Statements[2].(*ast.Entity)
		require.True(t, ok)
		require.Equal(t, "Next", next.Identifier.EntityName())
	})

	t.Run("bare exclamation mark records diagnostic and preserves surrounding statements", func(t *testing.T) {
		input := "!\nclass User"
		p := Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
		got, err := p.parseDiagramStatement()

		require.Error(t, err)
		require.Nil(t, got)

		userEnt, err := parseEntity(p.stream, p.separator, p.Dialect, &p.ast.Diagnostics)
		require.NoError(t, err)
		require.NotNil(t, userEnt)
		require.Equal(t, "User", userEnt.Identifier.EntityName())
	})

	t.Run("exclamation mark with space before directive name records diagnostic and preserves statement", func(t *testing.T) {
		input := "! include file.puml\nclass Order"
		p := Parser{
			stream:  stream.NewTokenStream(input),
			Dialect: dialect.NewGoDialect(),
			ast:     &ast.Diagram{},
		}
		got, err := p.parseDiagramStatement()

		require.Error(t, err)
		require.Nil(t, got)

		orderEnt, err := parseEntity(p.stream, p.separator, p.Dialect, &p.ast.Diagnostics)
		require.NoError(t, err)
		require.NotNil(t, orderEnt)
		require.Equal(t, "Order", orderEnt.Identifier.EntityName())
	})
}
