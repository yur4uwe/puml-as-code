# Parser design decisions

This records design choices, including ones the parser does not yet implement.
See the [parser call tree](parser-levels.md) for the current split between
line-based and stream-based procedures.

## Settled decisions

### A line is a detached sequence of tokens

A [Line](pkg/parser/line.go) contains semantic tokens up to a lexer-emitted
`NEWLINE` or EOF. A physical newline inside a string or block comment does not
end the line. A logical line can therefore span several physical lines.

- Materialize the tokens so a procedure can inspect the entire line, iterate
  over the slice, split it or copy the cursor for speculative parsing.
- Keep the cursor local. Advancing it cannot consume the next statement or
  change the source position. A copied line shares the token storage.
- Keep traversal operations such as `Peek`, `Emit` and `AssertType` familiar
  to callers of [TokenStream](pkg/stream/stream.go). API parity reduces the
  changes needed to move a procedure off `p.stream`.
- A single-line procedure shared by a detached `Line` and the live stream during
  the migration takes only the narrow `tokenCursor` interface in
  [token_cursor](pkg/parser/token_cursor.go). This is a migration seam, not a general cursor
  abstraction: once its stream callers are line-based, it should accept `*Line`
  directly.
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

## Cleanup after line migration

Revisit these items after migrating [notes](pkg/parser/parse_notes.go),
[containers](pkg/parser/parse_container.go), [identifier lookahead](pkg/parser/parse_ident.go)
and [statement dispatch](pkg/parser/parser.go). Styles and sprites still need
continuous token traversal.

1. **Narrow cursor arguments.** Check each `tokenCursor` helper and its callers.
   Switch to `*stream.Line` once only detached lines reach it. Check
   [end-marker lookahead](pkg/parser/parse_bounds.go) separately: keep the
   shared implementation while both lines and streams use it.
2. **Remove redundant recovery.** After `EmitLine()`, a syntax error on that
   line must not advance the feed again. Remove unused [synchronization
   helpers](pkg/parser/syncs.go) after checking stream callers. Styles and
   sprites still use `consumeStatementEnd`.
3. **Make statement spans explicit.** [Skinparam](pkg/parser/parse_skinparam.go)
   uses `LastSemanticToken()` because a recursive call can consume several
   lines. Have the procedure that consumes the statement establish its syntax
   span, including on error. Once callers can attach metadata without reading
   the stream's last token, remove `LastSemanticToken()` from
   [`lineFeedWithTrivia`](pkg/parser/line.go).
4. **Replace destructive trivia collection.** Follow [comment retrieval and
   classification](#comment-retrieval-and-classification). Retire `dumpTrivia`
   once enclosing procedures can assign comments by source span. Check opener,
   member and closer comments, including empty and unclosed blocks.
5. **Verify recovery and update the [call tree](parser-levels.md).** Put a
   valid statement after malformed input. Check that it survives, the bad
   statement retains its span and trivia, and the enclosing parser receives
   its closing marker. Run `go test ./...` including golden tests.

## Proposed interfaces and open questions

### Boundary-respecting line feeds

The current [dispatcher](pkg/parser/parser.go) peeks because some branches
still consume the underlying stream. Once dispatch can consume a whole line
up front, `NextSemanticLine() (Line, bool)` could replace `EmitNonEmptyLine`,
`PeekNonEmptyLine` and the separate `consumeLine` step.

- Return `false` at EOF or a protected boundary without consuming the boundary.
  The owning procedure must still be able to read its delimiter.
- Decide whether nested boundaries need scoped feeds or per-call stop
  conditions. A separate `feed.AssertEnd()` may be redundant.
- `l.AssertEnd()` could express `l.Remaining() == 0` locally.
- Define how to hand off an opening line already consumed by the dispatcher
  when an embedded grammar starts midway through it. Flushing lookahead alone
  cannot recover input already committed.

### AST envelopes

Prefer the enclosing procedure supplying metadata through
[`ast.Spanned[T]`](pkg/parser/ast/ast.go). For example, `[]Spanned[Member]`
would expose `Span`, `Leading` and `Trailing` directly while keeping the
payload polymorphic. This follows the pattern of
[`FieldDeclaration`](pkg/parser/ast/class_member.go): the dialect supplies a
field, and the enclosing parser adds visibility and modifiers.

The broader replacement of `Node` and `BaseNode` remains open. Internal
syntax positions such as braces still belong to the production. How to
represent comments inside an empty body is separate from how to retrieve them.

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
