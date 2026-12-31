# Parser design decisions

The line migration is complete. The [parser call graph](parser-levels.md)
shows where the parser uses detached lines, line feeds and continuous token
traversal. The [trivia migration](#planned-trivia-migration) is separate.

## Settled decisions

### A line is a detached sequence of tokens

A [Line](pkg/stream/line.go) contains semantic tokens up to a lexer-emitted
`NEWLINE` or EOF. A physical newline inside a string or block comment does not
end the line. A logical line can therefore span several physical lines.

- Materialize the tokens so a procedure can inspect the entire line, iterate
  over the slice, split it or copy the cursor for speculative parsing.
- Keep the cursor local. Advancing it cannot consume the next statement or
  change the source position. A copied line shares the token storage.
- Keep traversal operations such as `Peek`, `Emit` and `AssertType` familiar
  to callers of [TokenStream](pkg/stream/stream.go). API parity reduces the
  changes needed to move a procedure off `p.stream`.
- [Qualified names and target references](pkg/parser/parse_target.go) use
  `*stream.Line`. Only [end-marker lookahead](pkg/parser/parse_bounds.go)
  shares `tokenCursor` between lines and streams. It needs only `PeekAt`.
- Treat exhaustion of a non-empty line as `EOL`. A procedure parsing one line
  should not have to check for `NEWLINE` after every token.

An eligible trailing `\` immediately followed by a newline continues the
line **between tokens**. Handle this before handing the line to the procedure.
Keep original source coordinates and treat the join as a gap for adjacency
checks. Unlike PlantUML, we do not merge identifier fragments across the join.
See [line continuation quirks](implementation-quirks.md#line-continuation-quirks).

### Let the grammar determine how to read the input

Use a line for a relationship, declaration header or member. Use a sequence of
lines for a body whose members are line-oriented. Keep continuous traversal
available when a line would hide or discard information the grammar needs.

- [Style blocks](pkg/parser/parse_styling.go) use `TokenStream` because rules
  and declarations can share a line. A semicolon or newline ends a declaration.
  A closing `}` also ends the value but belongs to the enclosing rule.
- [Sprites](pkg/parser/parse_sprite.go) use `TokenStream` for the header and
  body. Encoded data ends at a newline, raster rows end at newlines inside
  `{ ... }`, and SVG markup ends at `</svg>`. The SVG parser matches the
  closing tokens and slices the original source to preserve the markup.
- A procedure can discover its closing delimiter as it parses. The caller
  need not identify the entire region in advance.

The reader owns one authoritative source position. Lexer lookahead may run
ahead of it, but must not commit consumption or attach comments.

Slicing the source still requires the lexer to recognize the closing tag.
An apostrophe in an SVG attribute can start a PUML comment that hides `</svg>`.
If raw reading is introduced, discard speculative tokens at the switch and
resume tokenization with absolute source coordinates.

### Consumption and recovery

- The procedure that understands a production owns its closing delimiter and
  synchronization points. On success or error, it must make progress or stop
  at EOF or a boundary owned by its caller.
- An unclosed entity must leave `@enduml` for the diagram parser. An unclosed
  style rule must likewise leave `</style>` for the style block parser.
- Give a procedure only the input it needs. A single-line procedure can accept
  a `Line` without a `*Parser` receiver. Only procedures that need more input
  require access to a feed or stream.

`PeekLine()` leaves the input pending. Once [identifier dispatch](pkg/parser/parse_ident.go)
recognizes malformed syntax, it must consume that line. `EmitLine()` already
consumes the terminating newline, so a caller that receives an error must
not skip another line. Styles and sprites use [stream synchronization](pkg/parser/syncs.go)
when they have consumed only part of a line.

### Statement spans

The enclosing procedure records the start before dispatch and reads
`LastSemanticTokenEnd()` afterwards. This works for a single line, a nested
block or a recovered `BadStatement`. The diagnostic can highlight a smaller
region. A concrete parser can return its own node type without returning
metadata separately.

The [line feed](pkg/parser/line.go) restricts access to the underlying
`TokenStream`. `LastSemanticTokenEnd()` is the exclusive end of consumed
syntax, not the cursor position. Comments, newlines and EOF do not move it.

For example, after emitting `class Foo ' comment` and its newline:

- `LastSemanticTokenEnd()` points just past `Foo`.
- `Line.Span.End` is past the newline.
- The next `PeekLine()` inspects the following line.

`Line.Span.Start` includes a leading block comment if it is the first raw
token. `Line.Peek().Span.Start` at the initial cursor skips that comment.
Container and skinparam children currently use the raw start, while diagram
statements use the first semantic token.

## Planned trivia migration

The [current parser](docs/parser-trivia.md) drains comments with `dumpTrivia`
and attaches them through `BaseNode.SetMetadata`. The following design
replaces that contract.

### Comment retrieval and classification

Keep comments out of semantic token traversal. Collect them once in source
order as `[]tokenizer.Token` on the stream, including comments on lines with
no semantic tokens. Do not drain the collection when a procedure returns.

- Retrieve comments fully contained in a `tokenizer.SourceSpan` by binary
  searching both ends and returning a subslice. The requested region must
  already have been read.
- The enclosing procedure chooses the spans and classifies the comments.
  The stream does not need to know about AST nodes.
- Preserve both the end of the last semantic token and the line boundary.
  The former alone cannot locate trailing comments.

For example:

```puml
class Foo { ' A
    ' B
    +id string ' C
    ' D
} ' E
' F
class Bar
```

| Comments | Source region |
| --- | --- |
| A, C, E | After the opening brace, member or closing brace through the end of its line |
| B, F | After the previous line ends and before the next member or statement starts |
| D | After the last member's line ends and before the closing brace |

For an empty body, use the opening line in place of the last member's line.
Comments between tokens of a statement remain available by position. A query
over a whole container also finds its children's comments, so containment
alone does not establish ownership.

### AST envelopes

Have the enclosing procedure wrap each statement or member in
[`ast.Spanned[T]`](pkg/parser/ast/ast.go). Collections such as
`[]Spanned[Statement]` and `[]Spanned[Member]` expose `Span`, `Leading` and
`Trailing` directly while keeping the payload polymorphic. This follows the pattern of
[`FieldDeclaration`](pkg/parser/ast/class_member.go): the dialect supplies a
field, and the enclosing parser adds visibility and modifiers.

The broader replacement of `Node` and `BaseNode` remains open. Internal
syntax positions such as braces still belong to the production. How to
represent comments inside an empty body is separate from how to retrieve them.

### Verification

Check opener, member and closer comments in nested, empty and unclosed blocks.
Follow malformed input with a valid statement. Verify that it survives, the
bad statement retains its span and trivia, and the enclosing parser receives
its closing marker. Check [formatter output](pkg/formatter/comments.go) for
missing or duplicated comments. Run `go test ./...` including golden tests.

## Open questions

### Boundary-respecting line feeds

If nested grammars need protected boundaries, decide whether to scope the
feed or pass stop conditions per call. Leave the delimiter pending for its
owner. Dispatch must still allow styles and sprites to start reading from
the opening token.

### Configuration

Keep the package separator as a single field. Revisit how to group and pass
configuration only when additional settings are needed.

### Deferred questions

- **Source reconstruction:** Review `SliceInput`, `SliceInputEnclosingTokens`
  and `StringifyRemaining` at their call sites. Distinguish verbatim text,
  comment-free text and normalized spacing only where needed. Check whether
  token adjacency can replace spacing heuristics, including across comments
  and continuations. Raw slices can reintroduce comments skipped by traversal.
- **Package organization:** Which parser branches can move into separate Go
  packages without depending on the parent parser?
- **Domain model:** Review how well the AST represents PlantUML independently
  of how procedures consume input.
