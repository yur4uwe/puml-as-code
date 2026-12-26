# Parser call tree

Each branch shows direct calls. Shared routines are expanded once and marked `(see above)` or `(see below)` at other call sites. Token, trivia, span, marker and synchronization helpers are omitted.

```text
Parse
├── readStartBound (Line)
└── parseDiagramStatement
    ├── readEndBounds (Line)
    ├── parseStyleBlock
    │   └── parseStyleStatement
    │       ├── parseDirectiveL (see below)
    │       ├── parseStyleRule
    │       │   ├── parseStyleSelectors
    │       │   └── parseStyleStatement (recursive)
    │       └── parseStyleDeclaration
    ├── parseCommonPrefix
    │   ├── parseDirectiveL (Line)
    │   │   └── parseIncludeDirectiveL (Line)
    │   ├── parseEntity
    │   │   ├── parseEntityHeader
    │   │   │   ├── setAliasAndName
    │   │   │   │   └── parseTargetRef (tokenCursor)
    │   │   │   │       └── parseQualifiedName (tokenCursor)
    │   │   │   ├── tryReadGeneric
    │   │   │   ├── tryReadTags
    │   │   │   ├── tryParseStereotype
    │   │   │   │   └── parseStereotypeSpotColor
    │   │   │   └── parseEntityStyle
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
    │       │   ├── parseDirective
    │       │   │   └── parseIncludeDirective
    │       │   └── parseSkinparamStatement (recursive)
    │       └── parseSkinparamTarget
    │           └── tryParseStereotype (see above)
    ├── parseLayoutStatement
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

## Leaf-first starting points

- Members: `parseEntity` checks for a separator before calling `parseFieldOrMethod`. Inline members share the same line reader and field or method parser.
- Directives: `parseIncludeDirective` / `parseIncludeDirectiveL` → `parseDirective` / `parseDirectiveL`. Style rules use detached lines; skinparam uses the stream.
- Styles: `parseColorExpr` and `parseStereotypeSpotColor` before the routines that assemble styles.
