# Parser call tree

Each branch shows direct calls. Shared routines are expanded once and marked `(see above)` or `(see below)` at other call sites. Token, trivia, span, marker and synchronization helpers are omitted.

```text
Parse
├── readStartBound (Line)
└── parseDiagramStatement
    ├── readEndBounds (Line)
    ├── parseStyleBlock (Line)
    │   ├── parseDirectiveL (see below)
    │   └── parseStyleRule (Line)
    │       ├── parseDirectiveL (see below)
    │       └── parseStyleRule (recursive)
    ├── parseCommonPrefix
    │   ├── parseDirectiveL (Line)
    │   │   └── parseIncludeDirectiveL (Line)
    │   ├── parseEntity
    │   │   ├── parseEntityHeader
    │   │   │   ├── setAliasAndName
    │   │   │   │   └── parseTargetRef
    │   │   │   │       └── parseQualifiedName
    │   │   │   ├── tryReadGeneric
    │   │   │   ├── tryReadTags
    │   │   │   ├── tryParseStereotype
    │   │   │   │   └── parseStereotypeSpotColor
    │   │   │   └── parseEntityStyle
    │   │   │       ├── parseColorExpr
    │   │   │       └── parseLineStyle
    │   │   └── routeEntityMember
    │   │       └── parseEntityMember
    │   │           ├── tryReadClassSeparator
    │   │           └── parseFieldOrMethod
    │   │               └── tryReadModifier
    │   └── disambiguateIdent
    │       ├── parseRelationship
    │       │   ├── parseTargetRef (see above)
    │       │   ├── parseArrowTokens
    │       │   │   └── parseArrowAttributes
    │       │   │       └── parseLineStyle (see above)
    │       │   └── parseRelationshipStyle
    │       │       ├── parseLineStyle (see above)
    │       │       └── parseColorExpr (see above)
    │       └── parseInlineMember
    │           ├── parseQualifiedName (see above)
    │           └── parseFieldOrMethod (see above)
    ├── parseVisibilityCommand (Line)
    ├── parseDiagDirection (Line)
    ├── parseSetCommand (Line)
    ├── parseSprite (Line)
    │   ├── parseSVG (Line)
    │   ├── parseRasterBytes (Line)
    │   └── parseEncoded (Line)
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
    ├── parseScale (needs a good rewrite)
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
        │   │       ├── parseColorExpr (see above)
        │   │       └── parseLineStyle (see above)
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

- Members: `tryReadModifier` before `parseFieldOrMethod`, then `parseEntityMember` and `parseInlineMember`. `tryReadClassSeparator` is a separate leaf under `parseEntityMember`.
- Directives: `parseIncludeDirective` / `parseIncludeDirectiveL` → `parseDirective` / `parseDirectiveL`. Style rules use detached lines; skinparam uses the stream.
- Styles: `parseColorExpr`, `parseLineStyle`, and `parseStereotypeSpotColor` before the routines that assemble styles. `parseLineStyle` also feeds `parseArrowAttributes`.
