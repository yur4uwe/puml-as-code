package parser

import (
	"testing"

	"yur4uwe/pac/internal/testutil"
	"yur4uwe/pac/pkg/parser/ast"
	"yur4uwe/pac/pkg/stream"
	"yur4uwe/pac/pkg/tokenizer"

	"github.com/stretchr/testify/require"
)

func TestParseArrow(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		want        *ast.Arrow
		expectErr   bool
		errContains string
	}{
		{
			name:  "simple solid right arrow",
			input: "-->",
			want: &ast.Arrow{
				Body:      '-',
				Right:     '>',
				BodyCount: 2,
			},
		},
		{
			name:  "simple solid right arrow short",
			input: "->",
			want: &ast.Arrow{
				Body:      '-',
				Right:     '>',
				BodyCount: 1,
			},
		},
		{
			name:  "simple dotted right arrow",
			input: "..>",
			want: &ast.Arrow{
				Body:      '.',
				Right:     '>',
				BodyCount: 2,
			},
		},
		{
			name:  "double-headed arrow solid",
			input: "<-->",
			want: &ast.Arrow{
				Left:      '<',
				Body:      '-',
				Right:     '>',
				BodyCount: 2,
			},
		},
		{
			name:  "double-headed arrow dotted",
			input: "<..>",
			want: &ast.Arrow{
				Left:      '<',
				Body:      '.',
				Right:     '>',
				BodyCount: 2,
			},
		},
		{
			name:  "left extension solid right arrow",
			input: "<|-->",
			want: &ast.Arrow{
				Left:      '|',
				Body:      '-',
				Right:     '>',
				BodyCount: 2,
			},
		},
		{
			name:  "solid right extension arrow",
			input: "--|>",
			want: &ast.Arrow{
				Body:      '-',
				Right:     '|',
				BodyCount: 2,
			},
		},
		{
			name:  "double extension solid",
			input: "<|--|>",
			want: &ast.Arrow{
				Left:      '|',
				Body:      '-',
				Right:     '|',
				BodyCount: 2,
			},
		},
		{
			name:  "curly braces left/right",
			input: "}--{",
			want: &ast.Arrow{
				Left:      '}',
				Body:      '-',
				Right:     '{',
				BodyCount: 2,
			},
		},
		{
			name:  "curly braces dotted left/right",
			input: "}..{",
			want: &ast.Arrow{
				Left:      '}',
				Body:      '.',
				Right:     '{',
				BodyCount: 2,
			},
		},
		{
			name:  "lolipop right arrowhead",
			input: "--()",
			want: &ast.Arrow{
				Body:      '-',
				Right:     '(',
				BodyCount: 2,
			},
		},
		{
			name:        "less-than pipe greater-than diamond/extension",
			input:       "<|>",
			expectErr:   true,
			errContains: "Unexpected token as the relationship body",
		},
		{
			name:  "custom 'x' left/right",
			input: "x--x",
			want: &ast.Arrow{
				Left:      'x',
				Body:      '-',
				Right:     'x',
				BodyCount: 2,
			},
		},
		{
			name:  "custom 'o' left/right",
			input: "o--o",
			want: &ast.Arrow{
				Left:      'o',
				Body:      '-',
				Right:     'o',
				BodyCount: 2,
			},
		},
		{
			name:  "asterisk left/right",
			input: "*--*",
			want: &ast.Arrow{
				Left:      '*',
				Body:      '-',
				Right:     '*',
				BodyCount: 2,
			},
		},
		{
			name:  "plus left/right",
			input: "+--+",
			want: &ast.Arrow{
				Left:      '+',
				Body:      '-',
				Right:     '+',
				BodyCount: 2,
			},
		},
		{
			name:  "caret left/right",
			input: "^--^",
			want: &ast.Arrow{
				Left:      '^',
				Body:      '-',
				Right:     '^',
				BodyCount: 2,
			},
		},
		{
			name:  "hash left/right",
			input: "#--#",
			want: &ast.Arrow{
				Left:      '#',
				Body:      '-',
				Right:     '#',
				BodyCount: 2,
			},
		},
		{
			name:  "left direction",
			input: "-left->",
			want: &ast.Arrow{
				Body:      '-',
				Direction: ast.DirectionLeft,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "right direction",
			input: "-right->",
			want: &ast.Arrow{
				Body:      '-',
				Direction: ast.DirectionRight,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "up direction",
			input: "-up->",
			want: &ast.Arrow{
				Body:      '-',
				Direction: ast.DirectionTop,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "down direction",
			input: "-down->",
			want: &ast.Arrow{
				Body:      '-',
				Direction: ast.DirectionBottom,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "single attribute line style",
			input: "-[bold]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineStyle: ast.LineBold,
				},
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "single attribute color",
			input: "-[#red]->",
			want: &ast.Arrow{
				Body:  '-',
				Style: simpleArrowStyle("red"),
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "single attribute thickness",
			input: "-[thickness=2]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					Thickness: 2,
				},
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "multiple attributes",
			input: "-[#red,dashed,thickness=2]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineColor: simpleColor("red"),
					LineStyle: ast.LineDashed,
					Thickness: 2,
				},
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "attributes and direction",
			input: "-[bold]left->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineStyle: ast.LineBold,
				},
				Direction: ast.DirectionLeft,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "direction and attributes",
			input: "-left[bold]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineStyle: ast.LineBold,
				},
				Direction: ast.DirectionLeft,
				Right:     '>',

				BodyCount: 2,
			},
		},
		{
			name:  "plain attribute",
			input: "-[plain]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineStyle: ast.LinePlain,
				},
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "dotted attribute",
			input: "-[dotted]->",
			want: &ast.Arrow{
				Body: '-',
				Style: &ast.ArrowStyle{
					LineStyle: ast.LineDotted,
				},
				Right: '>',

				BodyCount: 2,
			},
		},
		{
			name:  "no arrowheads solid",
			input: "--",
			want: &ast.Arrow{
				Body: '-',

				BodyCount: 2,
			},
		},
		{
			name:  "no arrowheads dotted",
			input: "..",
			want: &ast.Arrow{
				Body:      '.',
				BodyCount: 2,
			},
		},
		{
			name:  "preserve body count",
			input: "----",
			want: &ast.Arrow{
				Body:      '-',
				BodyCount: 4,
			},
		},
		{
			name:        "empty input error",
			input:       "",
			expectErr:   true,
			errContains: "Unexpected token at the start of relationship definition",
		},
		{
			name:        "invalid starting token error",
			input:       "@",
			expectErr:   true,
			errContains: "Unexpected token at the start of relationship definition",
		},
		{
			name:        "missing trailing body rune error",
			input:       "-up>",
			expectErr:   true,
			errContains: "Unexpected token in body relationship definition",
		},
		{
			name:        "invalid top direction value error",
			input:       "-top->",
			expectErr:   true,
			errContains: "Unexpected direction in relationship",
		},
		{
			name:        "invalid bottom direction value error",
			input:       "-bottom->",
			expectErr:   true,
			errContains: "Unexpected direction in relationship",
		},
		{
			name:        "invalid identifier error",
			input:       "-foo->",
			expectErr:   true,
			errContains: "Unexpected identifier in relationship definition",
		},
		{
			name:        "unexpected separator inside direction error",
			input:       "-left-[foo]->",
			expectErr:   true,
			errContains: "Cannot separate direction and attributes with a body token",
		},
		{
			name:        "unclosed pipe extension error",
			input:       "--|",
			expectErr:   true,
			errContains: "Expected '|>' after relationship",
		},
		{
			name:        "lolipop right after direction error",
			input:       "-left-()",
			expectErr:   true,
			errContains: "Lollipop interface cannot contain direction or attributes",
		},
		{
			name:        "lolipop right after attributes error",
			input:       "-[bold]-()",
			expectErr:   true,
			errContains: "Lollipop interface cannot contain",
		},
		{
			name:        "mixed body types error",
			input:       "-.-",
			expectErr:   true,
			errContains: "Different body type runes in relationship",
		},
		{
			name:        "unclosed attributes at EOF error",
			input:       "-[bold",
			expectErr:   true,
			errContains: "expected an attribute terminator",
		},
		{
			name:        "unclosed attributes at newline error",
			input:       "-[bold\n",
			expectErr:   true,
			errContains: "expected an attribute terminator",
		},
		{
			name:        "unclosed attributes empty at newline error",
			input:       "-[\n",
			expectErr:   true,
			errContains: "unexpected line terminator while parsing arrow attributes",
		},
		{
			name:        "missing attribute (double comma)",
			input:       "-[bold,,dashed]->",
			expectErr:   true,
			errContains: "unexpected comma in arrow attributes",
		},
		{
			name:        "unexpected identifier in arrow attributes",
			input:       "-[invalid]->",
			expectErr:   true,
			errContains: "unexpected identifier in arrow attributes: invalid",
		},
		{
			name:        "expected equals after thickness",
			input:       "-[thickness]->",
			expectErr:   true,
			errContains: "expected '=' after 'thickness'",
		},
		{
			name:        "expected number for thickness",
			input:       "-[thickness=abc]->",
			expectErr:   true,
			errContains: "expected a number to describe thickness",
		},
		{
			name:        "expected color token after hash",
			input:       "-[#]->",
			expectErr:   true,
			errContains: "expected color token in arrow attribute",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseArrow(&l)
			if tc.expectErr {
				require.Error(t, err)
				if tc.errContains != "" {
					require.Contains(t, err.Error(), tc.errContains)
				}
			} else {
				require.NoError(t, err)
			}

			if tc.want != nil {
				testutil.SemanticEqual(t, *tc.want, got)
			}
		})
	}
}

func TestParseRelationship_Valid(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ast.Relationship
	}{
		{
			name:  "composition left-headed without right arrowhead",
			input: "Car *-- Engine",
			want: ast.Relationship{
				LHS: identRef("Car"),
				RHS: identRef("Engine"),
				Arrow: ast.Arrow{
					Left:      '*',
					Body:      '-',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "aggregation left-headed without right arrowhead",
			input: "Car o-- Wheel",
			want: ast.Relationship{
				LHS: identRef("Car"),
				RHS: identRef("Wheel"),
				Arrow: ast.Arrow{
					Left:      'o',
					Body:      '-',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "inheritance left-headed without right arrowhead",
			input: "Vehicle <|-- Car",
			want: ast.Relationship{
				LHS: identRef("Vehicle"),
				RHS: identRef("Car"),
				Arrow: ast.Arrow{
					Left:      '|',
					Body:      '-',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "composition with multiplicity on target",
			input: "Car *-- \"1..*\" Engine",
			want: ast.Relationship{
				LHS:     identRef("Car"),
				MultRHS: ast.Cardinality{Raw: "1..*", Min: 1, Max: -1},
				RHS:     identRef("Engine"),
				Arrow: ast.Arrow{
					Left:      '*',
					Body:      '-',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with label",
			input: "User --> Service : uses",
			want: ast.Relationship{
				LHS:   identRef("User"),
				RHS:   identRef("Service"),
				Label: "uses",
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "realization with right arrowhead",
			input: "User ..|> Greeter",
			want: ast.Relationship{
				LHS: identRef("User"),
				RHS: identRef("Greeter"),
				Arrow: ast.Arrow{
					Body:      '.',
					Right:     '|',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "relationship with trailing colon and empty label",
			input: "A --> B : ",
			want: ast.Relationship{
				LHS:   identRef("A"),
				RHS:   identRef("B"),
				Label: "",
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 3, Offset: 2},
						End:   tokenizer.Pos{Col: 5, Offset: 4},
					},
				},
			},
		},
		{
			name:  "association with simple named color",
			input: "A --> B #green",
			want: ast.Relationship{
				LHS:   identRef("A"),
				RHS:   identRef("B"),
				Style: simpleRelStyle("green"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with simple hex color",
			input: "A --> B #FF0000",
			want: ast.Relationship{
				LHS:   identRef("A"),
				RHS:   identRef("B"),
				Style: simpleRelStyle("FF0000"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with style and label",
			input: "A --> B #green : connects",
			want: ast.Relationship{
				LHS:   identRef("A"),
				RHS:   identRef("B"),
				Style: simpleRelStyle("green"),
				Label: "connects",
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with key-val line color and text color",
			input: "A --> B #line:blue;text:red",
			want: ast.Relationship{
				LHS: identRef("A"),
				RHS: identRef("B"),
				Style: &ast.RelationshipStyle{
					LineColor: simpleColor("blue"),
					TextColor: simpleColor("red"),
				},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with line style and text color",
			input: "A --> B #line.dotted;text:blue",
			want: ast.Relationship{
				LHS: identRef("A"),
				RHS: identRef("B"),
				Style: &ast.RelationshipStyle{
					LineStyle: ast.LineDotted,
					TextColor: simpleColor("blue"),
				},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with bare color, line style and text color",
			input: "A --> B #green;line.dashed;text:green",
			want: ast.Relationship{
				LHS: identRef("A"),
				RHS: identRef("B"),
				Style: &ast.RelationshipStyle{
					LineColor: simpleColor("green"),
					LineStyle: ast.LineDashed,
					TextColor: simpleColor("green"),
				},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with line color, line style, text color and label",
			input: "A --> B #line:red;line.bold;text:red : red bold",
			want: ast.Relationship{
				LHS: identRef("A"),
				RHS: identRef("B"),
				Style: &ast.RelationshipStyle{
					LineColor: simpleColor("red"),
					LineStyle: ast.LineBold,
					TextColor: simpleColor("red"),
				},
				Label: "red bold",
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
				},
			},
		},
		{
			name:  "association with arrow attribute color",
			input: "Car -[#red]-> Engine",
			want: ast.Relationship{
				LHS: identRef("Car"),
				RHS: identRef("Engine"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Style:     simpleArrowStyle("red"),
				},
			},
		},
		{
			name:  "association with arrow attribute style and thickness",
			input: "Car -[bold,thickness=2]-> Engine",
			want: ast.Relationship{
				LHS: identRef("Car"),
				RHS: identRef("Engine"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Style: &ast.ArrowStyle{
						LineStyle: ast.LineBold,
						Thickness: 2,
					},
				},
			},
		},
		{
			name:  "association with arrow attribute color, style, thickness and label",
			input: "Car -[#red,dashed,thickness=2]-> Engine : drives",
			want: ast.Relationship{
				LHS:   identRef("Car"),
				RHS:   identRef("Engine"),
				Label: "drives",
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Style: &ast.ArrowStyle{
						LineColor: simpleColor("red"),
						LineStyle: ast.LineDashed,
						Thickness: 2,
					},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			rel, err := parseRelationship(&l, ".", &ast.DiagnosticList{})
			require.NoError(t, err)
			testutil.SemanticEqual(t, tc.want, rel)
		})
	}
}

func TestParseRelationship_Invalid(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      *ast.Relationship
		wantDiags []expectedDiag
	}{
		{
			name:  "trailing single dash without RHS (A -)",
			input: "A -",
			want: &ast.Relationship{
				LHS: identRef("A"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 2, Offset: 2},
						End:   tokenizer.Pos{Col: 2, Offset: 2},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Expected identifier or string after relationship",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 2, Offset: 3},
						End:   tokenizer.Pos{Col: 2, Offset: 3},
					},
				},
			},
		},
		{
			name:  "unclosed color attribute in arrow (A -[#red)",
			input: "A -[#red",
			want: &ast.Relationship{
				LHS: identRef("A"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 2, Offset: 2},
						End:   tokenizer.Pos{Col: 2, Offset: 2},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected an attribute terminator",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 7, Offset: 8},
						End:   tokenizer.Pos{Col: 7, Offset: 8},
					},
				},
			},
		},
		{
			name:  "unknown direction between dashes (A -unknown- B)",
			input: "A -unknown- B",
			want: &ast.Relationship{
				LHS: identRef("A"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 2, Offset: 2},
						End:   tokenizer.Pos{Col: 2, Offset: 2},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Unexpected identifier in relationship definition, did you mean to write a direction?",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 3, Offset: 3},
						End:   tokenizer.Pos{Col: 10, Offset: 10},
					},
				},
			},
		},
		{
			name:  "missing RHS after multiplicities (A \"1\" --> \"*\")",
			input: `A "1" --> "*"`,
			want: &ast.Relationship{
				LHS:     identRef("A"),
				MultLHS: ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				MultRHS: ast.Cardinality{Raw: "*", Min: 0, Max: -1},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 6, Offset: 6},
						End:   tokenizer.Pos{Col: 8, Offset: 8},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Expected identifier or string after relationship",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 12, Offset: 13},
						End:   tokenizer.Pos{Col: 12, Offset: 13},
					},
				},
			},
		},
		{
			name:  "no relationship RHS",
			input: "User -->",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Expected identifier or string after relationship",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 7, Offset: 8},
						End:   tokenizer.Pos{Col: 7, Offset: 8},
					},
				},
			},
		},
		{
			name:  "different body runes in arrow",
			input: "User --..> Order",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Different body type runes in relationship",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 7, Offset: 7},
						End:   tokenizer.Pos{Col: 8, Offset: 8},
					},
				},
			},
		},
		{
			name:  "misspelled direction in arrow",
			input: "User -leftt-> Order",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 6, Offset: 6},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Unexpected identifier in relationship definition, did you mean to write a direction?",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 6, Offset: 6},
						End:   tokenizer.Pos{Col: 11, Offset: 11},
					},
				},
			},
		},
		{
			name:  "unclosed bracket in arrow attributes",
			input: "User -[bold",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 6, Offset: 6},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected an attribute terminator",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 10, Offset: 11},
						End:   tokenizer.Pos{Col: 10, Offset: 11},
					},
				},
			},
		},
		{
			name:  "invalid multiplicity syntax emits info diagnostic and continues",
			input: `User "invalid_mult" --> "1" Order`,
			want: &ast.Relationship{
				LHS:     identRef("User"),
				MultLHS: ast.UnknownCardinality,
				MultRHS: ast.Cardinality{Raw: "1", Min: 1, Max: 1},
				RHS:     identRef("Order"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 20, Offset: 20},
						End:   tokenizer.Pos{Col: 22, Offset: 22},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityInfo,
					Msg:      "incorrect multiplicity syntax",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 19, Offset: 19},
					},
				},
			},
		},
		{
			name:  "trailing junk after relationship",
			input: "User --> Order extra_junk",
			want: &ast.Relationship{
				LHS: identRef("User"),
				RHS: identRef("Order"),
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "Expected newline or colon after relationship",
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 15, Offset: 15},
						End:   tokenizer.Pos{Col: 24, Offset: 25},
					},
				},
			},
		},
		{
			name:  "invalid style token after hash",
			input: "User --> Order #:",
			want: &ast.Relationship{
				LHS:   identRef("User"),
				RHS:   identRef("Order"),
				Style: &ast.RelationshipStyle{},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected token in style declaration",
				},
			},
		},
		{
			name:  "unexpected value for color target specifier in relationship style",
			input: "User --> Order #red;unknown:green",
			want: &ast.Relationship{
				LHS: identRef("User"),
				RHS: identRef("Order"),
				Style: &ast.RelationshipStyle{
					LineColor: simpleColor("red"),
				},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected value for color target specifier: unknown",
				},
			},
		},
		{
			name:  "missing colon after specified color target in relationship style",
			input: "User --> Order #text",
			want: &ast.Relationship{
				LHS:   identRef("User"),
				RHS:   identRef("Order"),
				Style: &ast.RelationshipStyle{},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "missing colon after specified color target",
				},
			},
		},
		{
			name:  "unexpected token describing line style in relationship style",
			input: "User --> Order #line.",
			want: &ast.Relationship{
				LHS:   identRef("User"),
				RHS:   identRef("Order"),
				Style: &ast.RelationshipStyle{},
				Arrow: ast.Arrow{
					Body:      '-',
					Right:     '>',
					BodyCount: 2,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 7, Offset: 7},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected token describing line style",
				},
			},
		},
		{
			name:  "unexpected identifier in arrow attributes",
			input: "User -[invalid]-> Order",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 6, Offset: 6},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected identifier in arrow attributes: invalid",
				},
			},
		},
		{
			name:  "missing equals after thickness in arrow attributes",
			input: "User -[thickness]-> Order",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 6, Offset: 6},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "expected '=' after 'thickness'",
				},
			},
		},
		{
			name:  "unexpected comma in arrow attributes",
			input: "User -[bold,,dashed]-> Order",
			want: &ast.Relationship{
				LHS: identRef("User"),
				Arrow: ast.Arrow{
					Body:      '-',
					BodyCount: 1,
					Span: tokenizer.SourceSpan{
						Start: tokenizer.Pos{Col: 5, Offset: 5},
						End:   tokenizer.Pos{Col: 6, Offset: 6},
					},
				},
			},
			wantDiags: []expectedDiag{
				{
					Severity: ast.SeverityError,
					Msg:      "unexpected comma in arrow attributes",
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			var diagnostics ast.DiagnosticList
			rel, err := parseRelationship(&l, ".", &diagnostics)
			if tc.name == "invalid multiplicity syntax emits info diagnostic and continues" {
				require.NoError(t, err)
				testutil.SemanticEqual(t, tc.want, rel)
				assertDiagsEqual(t, tc.wantDiags, diagnostics, rel)
				return
			}
			require.Error(t, err)
			require.Nil(t, rel)
		})
	}
}

func TestParseTargetRef(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  ast.TargetRef
	}{
		{
			name:  "simple entity",
			input: "Client",
			want:  identRef("Client"),
		},
		{
			name:  "package path and entity",
			input: "net.http.Client",
			want:  identRef("Client", "net", "http"),
		},
		{
			name:  "entity and simple member",
			input: "Client::Do",
			want:  identRefMember("Client", "Do"),
		},
		{
			name:  "entity and method parens",
			input: "Client::Do()",
			want: identRefMethod("Client", "Do", []tokenizer.Token{
				{Type: tokenizer.LPAREN, Literal: "("},
				{Type: tokenizer.RPAREN, Literal: ")"},
			}),
		},
		{
			name:  "entity and method with parameters",
			input: `Client::"Do(req Request)"`,
			want:  identRefStringMember("Client", "Do(req Request)"),
		},
		{
			name:  "package path entity and method in quotes",
			input: `net.http.Client::"Do(Context)"`,
			want:  identRefStringMember("Client", "Do(Context)", "net", "http"),
		},
		{
			name:  "package separator follows the entity but not a part of it",
			input: "Foo ..|> Bar",
			want:  identRef("Foo"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			for _, c := range []tokenCursor{stream.NewTokenStream(tc.input), &l} {
				got, err := parseTargetRef(c, ".")
				require.NoError(t, err)
				testutil.SemanticEqual(t, tc.want, got)
			}
		})
	}
}

func TestRelationshipStyle_Span(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSpan string
	}{
		{
			name:     "simple line color",
			input:    "Foo --> Bar #red\n",
			wantSpan: "#red",
		},
		{
			name:     "simple hex line color",
			input:    "Foo --> Bar #FF0000\n",
			wantSpan: "#FF0000",
		},
		{
			name:     "key-val target styles",
			input:    "Foo --> Bar #line:green;text:yellow\n",
			wantSpan: "#line:green;text:yellow",
		},
		{
			name:     "line style dotted",
			input:    "Foo --> Bar #line.dotted;text:blue\n",
			wantSpan: "#line.dotted;text:blue",
		},
		{
			name:     "bare color and line style",
			input:    "Foo --> Bar #green;line.dashed;text:green\n",
			wantSpan: "#green;line.dashed;text:green",
		},
		{
			name:     "style with label",
			input:    "Foo --> Bar #line:red;line.bold;text:red : red bold\n",
			wantSpan: "#line:red;line.bold;text:red",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseRelationship(&l, ".", &ast.DiagnosticList{})
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, got.Style)
			gotSpan := tc.input[got.Style.Span.Start.Offset:got.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}

func TestArrowStyle_Span(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantSpan string
	}{
		{
			name:     "bracket line color",
			input:    "Foo -[#red]-> Bar\n",
			wantSpan: "[#red]",
		},
		{
			name:     "bracket line style and color",
			input:    "Foo -[bold,#blue]-> Bar\n",
			wantSpan: "[bold,#blue]",
		},
		{
			name:     "bracket style with thickness",
			input:    "Foo -[#blue,thickness=2]-> Bar\n",
			wantSpan: "[#blue,thickness=2]",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l, _ := stream.NewTokenStream(tc.input).EmitLine()
			got, err := parseRelationship(&l, ".", &ast.DiagnosticList{})
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, got.Arrow.Style)
			gotSpan := tc.input[got.Arrow.Style.Span.Start.Offset:got.Arrow.Style.Span.End.Offset]
			require.Equal(t, tc.wantSpan, gotSpan)
		})
	}
}

func TestRelationship_BothArrowStyleAndTrailingStyle(t *testing.T) {
	input := "Foo -[dashed,#red,thickness=2]-> Bar #line:green;text:blue\n"
	l, _ := stream.NewTokenStream(input).EmitLine()
	got, err := parseRelationship(&l, ".", &ast.DiagnosticList{})
	require.NoError(t, err)
	require.NotNil(t, got)
	require.Equal(t, "-[dashed,#red,thickness=2]->", input[got.Arrow.Span.Start.Offset:got.Arrow.Span.End.Offset])

	require.NotNil(t, got.Arrow.Style)
	require.Equal(t, ast.LineDashed, got.Arrow.Style.LineStyle)
	require.Equal(t, "red", got.Arrow.Style.LineColor.Literal)
	require.Equal(t, 2, got.Arrow.Style.Thickness)

	require.NotNil(t, got.Style)
	lc, ok := got.Style.LineColor.(*ast.ColorRef)
	require.True(t, ok)
	require.Equal(t, "green", lc.Literal)
	tc, ok := got.Style.TextColor.(*ast.ColorRef)
	require.True(t, ok)
	require.Equal(t, "blue", tc.Literal)
}

func TestRelationshipStyleErrorSpan(t *testing.T) {
	for _, input := range []string{"#line:;", "#line:red/;", "#line.;", "#text;", "#red;;"} {
		t.Run(input, func(t *testing.T) {
			l, _ := stream.NewTokenStream(input).EmitLine()
			style, err := parseRelationshipStyle(&l)
			require.Nil(t, style)
			var parseErr ParserError
			require.ErrorAs(t, err, &parseErr)
			require.Equal(t, ";", input[parseErr.Span.Start.Offset:parseErr.Span.End.Offset])
		})
	}
}
