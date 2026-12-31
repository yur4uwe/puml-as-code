# Parser Quirks

This document contains the list of quirks that parser has due to the limitations of representation via tokens and my own laziness

**Note:** The word `space` that appears i this document refers to `0x20` ascii character.

# List

## Uml diagrams bounds quirks
- parser expects this structure of the start marker:
1. `@` symbol
2. `start` keyword
3. type of diagram (e.g. `uml`, `gantt`, etc.) without spaces between it and `start`
4. One of the following:
    - id of the diagram (e.g. `(id=tag)`)
    - options (e.g. `{filename.puml, foo bar, key=value}`)
    - filename (e.g. `filename.puml`)
Spaces are allowed but not required between `@startuml` and id or options, but are required before filename.
5. if
    - id is present then filename can still be present and so are options
    - filename is present then nothing can follow it
    - options are present then nothing can follow them

To sum up these rules:

### Valid:

```puml
@startuml(id=tag)
    OR
@startuml (id=tag)

@startuml{filename.puml, foo bar, key=value}
    OR
@startuml {filename.puml, foo bar, key=value}

@startuml filename.puml
@startuml(id=tag) filename.puml
    OR
@startuml(id=tag)filename.puml
```

### Invalid:

```puml
@startumlfilename.puml
@startuml{filename.puml, foo bar, key=value} filename.puml
```

Other related quirks:
- Caption cannot contain equal sign after a word as it will be considered as a key=value pair and parsed accordingly

## Skinparams quirks

- Parser expects any capitalization form of the target, param, and stereotype, just like the spec
- Though language spec disallows a space between param and stereotype, parser allows it
- Parser allows line comments on the same line as a style definition, which are ignored by the spec

## Relationships Quirks

- relationships too can reference overloaded methods by reusing target resolution logic

## Identifier quirks

- For now, parser only supports [A-Za-z0-9_]+ identifiers, even though the plantuml allows almost any shape for it

## Line continuation quirks

PlantUML performs textual concatenation before tokenization. This parser
supports continuation between tokens only, preserving token boundaries.

```puml
class Foo \
    <<Stereo>>
```

The following does not produce a single `Foo` identifier, unlike PlantUML:

```puml
class Fo\
o
```
