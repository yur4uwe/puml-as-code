# Parser call tree

Each branch shows direct calls. Shared routines are expanded once and marked `(see above)` or `(see below)` at other call sites. Token, trivia, span, marker and synchronization helpers are omitted.

```text
Parse
├── readStartBound (Line)
├── readEndBounds (Line)
└── parseDiagramStatement
    ├── parseStyleBlock (Stream)
    │   └── parseStyleStatement (Stream)
    │       ├── parseDirective (see below)
    │       ├── parseStyleRule
    │       │   ├── parseStyleSelectors
    │       │   └── parseStyleStatement (recursive)
    │       └── parseStyleDeclaration
    ├── parseCommonPrefix
    │   ├── parseDirective (Line)
    │   │   └── parseIncludeDirective (Line)
    │   ├── parseEntity (LineFeed)
    │   │   ├── parseEntityHeader (Line)
    │   │   │   ├── setAliasAndName (Line)
    │   │   │   │   └── parseTargetRef (tokenCursor)
    │   │   │   │       └── parseQualifiedName (tokenCursor)
    │   │   │   ├── tryReadGeneric (Line)
    │   │   │   ├── tryReadTags (tokenCursor)
    │   │   │   ├── tryParseStereotype (tokenCursor)
    │   │   │   │   └── parseStereotypeSpotColor
    │   │   │   └── parseEntityStyle (Line)
    │   │   │       └── parseColorExpr (tokenCursor)
    │   │   ├── tryInterpretClassSeparator (Line)
    │   │   └── parseFieldOrMethod (Line)
    │   │       └── tryReadModifier (Line)
    │   └── disambiguateIdent
    │       ├── parseRelationship (Line)
    │       │   ├── parseTargetRef (see above)
    │       │   ├── parseCardinality (Line)
    │       │   ├── parseArrow (Line)
    │       │   │   └── parseArrowAttributes (Line)
    │       │   └── parseRelationshipStyle (Line)
    │       │       └── parseColorExpr (see above)
    │       └── parseInlineMember (Line)
    │           ├── parseQualifiedName (see above)
    │           └── parseFieldOrMethod (see above)
    ├── parseVisibilityCommand (Line)
    ├── parseDiagDirection (Line)
    ├── parseSetCommand (Line)
    ├── parseSprite (Stream)
    │   ├── parseSVG (Stream)
    │   ├── parseRasterBytes (Stream)
    │   └── parseEncoded (Stream)
    ├── parseSkinparamRoot
    │   └── parseSkinparamStatement
    │       ├── parseSkinparamBlockMembers
    │       │   ├── parseDirective (see above)
    │       │   └── parseSkinparamStatement (recursive)
    │       └── parseSkinparamTarget
    │           └── tryParseStereotype (see above)
    ├── parseLayoutStatement (LineFeed)
    │   └── parseLayoutAlignmentToken
    ├── parseScale (Line)
    └── parseCommonKeyword
        ├── parseEntity (see above)
        ├── parseLayoutStatement (see above)
        ├── parseContainer
        │   ├── parseContainerHeader
        │   │   ├── parseContainerIdentAndAlias
        │   │   │   └── parseTargetRef (see above)
        │   │   ├── tryReadTags (see above)
        │   │   ├── tryParseStereotype (see above)
        │   │   └── parseContainerStyle
        │   │       └── parseColorExpr (see above)
        │   └── parseContainerStatement
        │       ├── parseCommonPrefix (see above)
        │       ├── parseSkinparamRoot (see above)
        │       └── parseCommonKeyword (recursive)
        └── parseNote
            ├── parseInlineIdentNote
            │   ├── parseQualifiedName (see above)
            │   └── parseNoteStyle
            │       └── parseColorExpr (see above)
            ├── parseDirectedNote
            │   ├── parseTargetRef (see above)
            │   └── parseNoteStyle (see above)
            ├── parseLinkNote
            │   └── parseNoteStyle (see above)
            ├── parseMultilineAliasNote
            │   ├── parseQualifiedName (see above)
            │   └── parseNoteStyle (see above)
            └── parseNoteBody
```

## Statement boundaries

- [EmitLine](pkg/stream/line.go) consumes the terminator. `Line.Span` and
  `Line.Raw` start at the first raw token and include the original line ending.
  Leading whitespace is skipped. Layout bodies use a single source slice
  between the opener and closer to preserve indentation. Use
  `tokenizer.TokenSliceSpan(l.Tokens)` for syntax metadata.
- A whole-line procedure checks `AssertEnd()` or consumes the remaining text.
  Complete statements consume their terminating newline and leave EOF pending.
- [Recovery](pkg/parser/syncs.go) stops before enclosing markers. A recovered
  statement retains its full syntax span; its diagnostic can select a smaller
  source region. See [trivia ownership](docs/parser-trivia.md).

## Leaf-first starting points

- Entities: `parseEntityHeader` builds the entity and leaves `{` pending.
  A malformed header or opener becomes one bad statement. Parsing resumes
  on the next line. Only an empty body can share the header line.
- Members: `parseEntity` checks for a separator before calling `parseFieldOrMethod`. Inline members share the same line reader and field or method parser.
- Directives: `parseDirective` calls `parseIncludeDirective`. Style and skinparam detach fragments at their own boundaries.
- Styles: `parseColorExpr` and `parseStereotypeSpotColor` before the routines that assemble styles.
