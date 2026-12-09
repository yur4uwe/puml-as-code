# Parser call tree

Each branch shows direct calls. Shared routines are expanded once and marked `(see above)` or `(see below)` at other call sites. Token, trivia, span, and marker helpers are omitted.

```text
Parse
├── readStartBound (Line)
├── parseDiagramStatement (Line, requires parser for downstream)
│   ├── parseVisibilityCommand (Line)
│   ├── parseDiagDirection (Line)
│   ├── parseSetCommand (Line)
│   ├── parseSprite (Line)
│   │   ├── parseSVG (Line)
│   │   ├── parseRasterBytes (Line)
│   │   └── parseEncoded (Line)
│   ├── parseStyleBlock (Line)
│   │   ├── parseDirectiveL (see below)
│   │   ├── syncToLineOrBlockEnd (see below)
│   │   └── parseStyleRule (Line)
│   │       ├── parseDirectiveL (see below)
│   │       └── parseStyleRule (recursive)
│   ├── readEndBounds (Line)
│   └── parseStreamStatement (Line, requires parser for downstream)
│       ├── parseDirectiveL (Line)
│       │   └── parseIncludeDirectiveL (Line)
│       ├── parseEntity
│       │   ├── parseEntityHeader
│       │   │   ├── setAliasAndName
│       │   │   │   └── parseTargetRef
│       │   │   │       └── parseQualifiedName
│       │   │   ├── tryReadGeneric
│       │   │   ├── tryReadTags
│       │   │   ├── tryParseStereotype
│       │   │   │   └── parseStereotypeSpotColor
│       │   │   └── parseEntityStyle
│       │   │       ├── parseColorExpr
│       │   │       └── parseLineStyle
│       │   └── routeEntityMember
│       │       ├── parseEntityMember
│       │       │   ├── tryReadClassSeparator
│       │       │   ├── tryReadModifier
│       │       │   └── parseFieldOrMethod
│       │       │       └── tryReadModifier (see above)
│       │       └── syncToLineOrBlockEnd (see below)
│       ├── disambiguateIdentL (Line)
│       │   ├── parseRelationship
│       │   │   ├── parseTargetRef (see above)
│       │   │   ├── parseArrowTokens
│       │   │   │   └── parseArrowAttributes
│       │   │   │       └── parseLineStyle (see above)
│       │   │   └── parseRelationshipStyle
│       │   │       ├── parseLineStyle (see above)
│       │   │       └── parseColorExpr (see above)
│       │   ├── parseInlineMember
│       │   │   ├── parseQualifiedName (see above)
│       │   │   ├── syncToLineEnd (see below)
│       │   │   ├── tryReadModifier (see above)
│       │   │   └── parseFieldOrMethod (see above)
│       │   └── parseSkinparamRoot (see below)
│       ├── parseSkinparamRoot
│       │   └── parseSkinparamStatement
│       │       ├── parseSkinparamBlockMembers
│       │       │   ├── parseDirective (see above)
│       │       │   ├── syncToLineOrBlockEnd (see below)
│       │       │   └── parseSkinparamStatement (recursive)
│       │       └── parseSkinparamTarget
│       │           └── tryParseStereotype (see above)
│       ├── parseLayoutStatement
│       │   └── parseLayoutAlignmentToken
│       ├── parseScale (needs a good rewrite)
│       ├── parseContainer
│       │   ├── parseContainerHeader
│       │   │   ├── parseContainerIdentAndAlias
│       │   │   │   └── parseTargetRef (see above)
│       │   │   ├── tryReadTags (see above)
│       │   │   ├── tryParseStereotype (see above)
│       │   │   └── parseContainerStyle
│       │   │       ├── parseColorExpr (see above)
│       │   │       └── parseLineStyle (see above)
│       │   └── routeContainerStatement
│       │       ├── parseStreamStatement (recursive)
│       │       └── fallbackRoute (see below)
│       └── parseNote
│           ├── parseInlineIdentNote
│           │   ├── parseQualifiedName (see above)
│           │   └── parseNoteStyle
│           │       └── parseColorExpr (see above)
│           ├── parseDirectedNote
│           │   ├── parseTargetRef (see above)
│           │   └── parseNoteStyle (see above)
│           ├── parseLinkNote
│           │   └── parseNoteStyle (see above)
│           ├── parseMultilineAliasNote
│           │   ├── parseQualifiedName (see above)
│           │   └── parseNoteStyle (see above)
│           └── parseNoteBody
└── fallbackRoute
    ├── syncToLineOrBlockEnd
    └── syncToLineEnd
```

## Leaf-first starting points

- Members: `tryReadModifier` before `parseFieldOrMethod`, then `parseEntityMember` and `parseInlineMember`. `tryReadClassSeparator` is a separate leaf under `parseEntityMember`.
- Directives: `parseIncludeDirective` / `parseIncludeDirectiveL` → `parseDirective` / `parseDirectiveL`. Style and skinparam still call the stream versions.
- Styles: `parseColorExpr`, `parseLineStyle`, and `parseStereotypeSpotColor` before the routines that assemble styles. `parseLineStyle` also feeds `parseArrowAttributes`.
