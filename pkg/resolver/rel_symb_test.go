package resolver

import (
	"testing"

	"yur4uwe/pac/pkg/parser"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/parser/dialect"

	"github.com/stretchr/testify/require"
)

func TestResolveArrow(t *testing.T) {
	for _, tc := range []struct {
		arrow  string
		kind   ast.RelationType
		source string
	}{
		{"-->", ast.RelationAssociation, "A"},
		{"<..", ast.RelationDependency, "B"},
		{"<|--", ast.RelationInheritance, "B"},
		{"..|>", ast.RelationRealization, "A"},
		{"o--", ast.RelationAggregation, "A"},
		{"--*", ast.RelationComposition, "B"},
	} {
		t.Run(tc.arrow, func(t *testing.T) {
			diagram, err := parser.NewParser(dialect.NewGoDialect()).Parse("@startuml\nA " + tc.arrow + " B\n@enduml")
			require.NoError(t, err)
			table := ResolveSymbols(diagram)
			require.Len(t, table.Relationships, 1)
			rel := table.Relationships[0]
			require.Equal(t, tc.kind, rel.Type)
			require.Same(t, table.Lookup(tc.source), rel.Source)
		})
	}
}
