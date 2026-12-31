# Parser call graph

Arrows show direct calls, not execution order. A cycle means the grammar
allows nesting. Each diagram expands one part of [statement dispatch](pkg/parser/parser.go).
Token, span, trivia and recovery helpers are omitted.

| Input | What the procedure can consume |
| --- | --- |
| [Line](pkg/stream/line.go) | Tokens on one detached line. Its cursor is independent of the stream. |
| [LineFeed](pkg/parser/line.go) | Whole lines, including blank and comment-only lines. `lineFeedWithTrivia` also exposes collected comments. |
| [TokenStream](pkg/stream/stream.go) | Individual tokens across line boundaries. Styles and sprites need this access. |

## Statement dispatch

`Parse` handles diagram bounds. For each statement, `parseDiagramStatement`
checks for a style block first, then tries the shared prefix, diagram-only
cases and finally shared keywords. A rejected prefix leaves the input pending.

```mermaid
flowchart LR
    Parse --> readStartBound
    Parse --> parseDiagramStatement
    Parse --> readEndBounds
    parseDiagramStatement --> parseCommonPrefix
    parseDiagramStatement --> parseSkinparamRoot
    parseDiagramStatement --> parseCommonKeyword
    parseCommonKeyword --> parseContainer
    parseContainer --> parseContainerStatement
    parseContainerStatement --> parseCommonPrefix
    parseContainerStatement -->|"skinparam followed by an opening brace"| parseSkinparamRoot
    parseContainerStatement --> parseCommonKeyword
```

The diagram dispatcher also handles these cases directly. Only `title`
reaches `parseLayoutStatement` this way. Other layout keywords use shared dispatch.

```mermaid
flowchart LR
    parseDiagramStatement --> parseStyleBlock
    parseDiagramStatement --> parseVisibilityCommand
    parseDiagramStatement --> parseDiagDirection
    parseDiagramStatement --> parseSetCommand
    parseDiagramStatement --> parseSprite
    parseDiagramStatement -->|title| parseLayoutStatement
    parseDiagramStatement --> parseScale
```

## Shared prefixes and keywords

[Identifier lookahead](pkg/parser/parse_ident.go) distinguishes an inline
member such as `A : +id int` from a relationship such as `A --> B`.
It can also decline both, leaving a keyword such as `hide` for the caller.

```mermaid
flowchart LR
    parseCommonPrefix --> parseDirective
    parseDirective --> parseIncludeDirective
    parseCommonPrefix -->|visibility prefix| parseEntity
    parseCommonPrefix --> disambiguateIdent
    disambiguateIdent --> parseInlineMember
    disambiguateIdent --> parseRelationship
    parseCommonKeyword --> parseEntity
    parseCommonKeyword --> parseLayoutStatement
    parseCommonKeyword --> parseContainer
    parseCommonKeyword --> parseNote
```

## Entities and containers

[Entities](pkg/parser/parse_entity.go) and [containers](pkg/parser/parse_container.go)
read a header from a detached line. Their bodies differ: entities read members,
while containers dispatch statements recursively.

```mermaid
flowchart LR
    parseEntity --> parseEntityHeader
    parseEntity --> tryInterpretClassSeparator
    parseEntity --> parseFieldOrMethod
    parseEntityHeader --> setAliasAndName
    setAliasAndName --> parseTargetRef
    parseEntityHeader --> tryReadGeneric
    parseEntityHeader --> tryReadTags
    parseEntityHeader --> tryParseStereotype
    parseEntityHeader --> parseEntityStyle
    parseEntityStyle --> parseColorExpr
    tryParseStereotype --> parseStereotypeSpotColor
```

```mermaid
flowchart LR
    parseContainer --> parseContainerHeader
    parseContainer --> parseContainerStatement
    parseContainerHeader --> parseContainerIdentAndAlias
    parseContainerIdentAndAlias --> parseQualifiedName
    parseContainerHeader --> tryReadTags
    parseContainerHeader --> tryParseStereotype
    parseContainerHeader --> parseContainerStyle
    parseContainerStyle --> parseColorExpr
```

## Relationships and inline members

Both paths stay on one line. [Target references](pkg/parser/parse_target.go)
extend qualified names with an optional member or method signature.
[Inline members](pkg/parser/parse_member.go) reuse the entity member parser.

```mermaid
flowchart LR
    parseRelationship --> parseTargetRef
    parseTargetRef --> parseQualifiedName
    parseRelationship --> parseCardinality
    parseRelationship --> parseArrow
    parseArrow --> parseArrowAttributes
    parseRelationship --> parseRelationshipStyle
    parseRelationshipStyle --> parseColorExpr
    parseInlineMember --> parseQualifiedName
    parseInlineMember --> parseFieldOrMethod
    parseFieldOrMethod --> tryReadModifier
```

## Notes and layout

[Notes](pkg/parser/parse_notes.go) and [layout statements](pkg/parser/parse_commands.go)
share a line feed for multiline text. The body is a slice of the original
source between the opening and closing lines, preserving indentation.

```mermaid
flowchart LR
    parseNote --> parseDirectedNote
    parseDirectedNote --> parseTargetRef
    parseNote --> parseQualifiedName
    parseNote --> parseColorExpr
    parseNote --> parseTextBlockBody
    parseLayoutStatement --> parseTextBlockBody
    parseLayoutStatement --> parseLayoutAlignmentToken
```

## Skinparams and styles

[Skinparams](pkg/parser/parse_skinparam.go) recurse over whole lines.
[Style rules](pkg/parser/parse_styling.go) can share a line with other rules
or declarations. The style parser detaches a directive's tokens before
calling the same line parser used by skinparams.

```mermaid
flowchart LR
    parseSkinparamRoot --> parseSkinparamStatement
    parseSkinparamStatement --> parseSkinparamStatement
    parseSkinparamStatement --> parseSkinparamTarget
    parseSkinparamTarget --> tryParseStereotype
    parseSkinparamStatement --> parseDirective
    parseStyleBlock --> parseStyleStatement
    parseStyleStatement --> parseDirective
    parseStyleStatement --> parseStyleDeclaration
    parseStyleStatement --> parseStyleRule
    parseStyleRule --> parseStyleSelectors
    parseStyleRule --> parseStyleStatement
```

## Sprites

The [sprite parser](pkg/parser/parse_sprite.go) selects a body parser from
the header. Each body parser consumes tokens up to its own boundary.

```mermaid
flowchart LR
    parseSprite --> parseSVG
    parseSprite --> parseRasterBytes
    parseSprite --> parseEncoded
```

See [consumption and recovery](parser-design.md#consumption-and-recovery)
for statement boundaries and [trivia contracts](docs/parser-trivia.md)
for comment ownership.
