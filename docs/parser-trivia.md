# Parser trivia contracts

The stream collects comments. The parser that assembles a node decides which
comments belong to it. A detached [Line](../pkg/stream/line.go) owns no trivia.

## Collection

- [PeekAt](../pkg/stream/stream_mngmnt.go) skips comments without collecting
  them. `Emit` collects skipped comments. `EmitRaw` bypasses collection.
- [EmitCommentToks](../pkg/stream/stream.go) collects comments at the cursor
  without consuming the next syntax token or newline.
- `DumpCollectedTrivia` returns and clears the collected tokens. Use
  [dumpTrivia](../pkg/parser/utils.go) to convert them to `ast.Comment` with
  exact source text, delimiters and spans.
- `TokenStream.EmitLine` leaves comments on the stream. Reading
  tokens from the detached line does not collect them again. Raw source text
  can still contain comments.

## Attachment

For each [diagram statement](../pkg/parser/parser.go) or
[container child](../pkg/parser/parse_container.go):

1. Skip blank and comment-only lines, then drain leading trivia.
2. Parse the statement. On failure, use the recovered `BadStatement`.
3. The statement collects trailing comments and consumes its newline, including
   during recovery. Enclosing markers stay pending.
4. Drain trailing trivia into `SetMetadata` without reading the next line.

Drain before parsing a nested node so it cannot claim its parent's comments.
For example, [entity parsing](../pkg/parser/parse_entity.go) saves opener
comments before reading members. [SetMetadata](../pkg/parser/ast/ast.go)
replaces the span but **appends** comments, so closing comments follow opener
comments. Attach each batch once.

## Diagram selection

`Parse` discards comments from skipped lines while scanning for a diagram.
It attaches only the opener line's comments to the start bound.
The end bound follows ordinary statement attachment.

See [trivia attachment tests](../pkg/parser/trivia_test.go) and
[lookahead tests](../pkg/stream/line_test.go).
