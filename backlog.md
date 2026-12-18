# Parser backlog

**Line migration is on hold.** Both dispatch prerequisites are covered by
[parser regression tests](pkg/parser/dispatch_test.go).

## 1. Non-destructive lookahead

Looking ahead may fill the token buffer, but parsing must produce the same
result whether the caller peeks zero, one or several times.

- [x] Separate skipping blank lines from peeking. [`PeekNonEmptyLine`](pkg/parser/line.go)
  leaves newlines and comments pending.
- [x] Let [diagram](pkg/parser/parser.go) and [container](pkg/parser/parse_container.go)
  dispatch inspect only the tokens needed to choose a procedure. Avoid
  tokenizing an entire line before knowing which grammar applies.
- [x] Use the same token offsets and adjacency rules for lookahead and parsing.
  A rejected interpretation must leave input, trivia and diagnostics untouched.

**Verify:** Peek repeatedly across blank and comment-only lines, then parse.
Compare the next raw token, statement spans, comment attachment and diagnostics
with a run that never peeked. Cover EOF and a closing marker owned by the caller.

## 2. Parsing procedure entry contracts

The selected procedure starts with the first token of its syntax still pending
on its input cursor. It consumes that token itself. This applies to both a
stream and a detached line, without requiring the same function signature.

- [x] Check each dispatcher and its callees together. Find branches that
  consume the first token and pass it separately to the procedure.
- [x] Update each caller and callee together so the first token is consumed
  exactly once per cursor. Do not advance the stream again for a detached
  line already read from it.
- [x] Distinguish a rejected match from malformed input. On a rejected match,
  leave the first token pending. On an error, synchronize once and leave
  enclosing delimiters for their owners.

**Verify:** Exercise both diagram and container dispatch. Distinguish
`class Foo` from `class --> Order` and `class : +id string`. Check that
`!bogus` followed by `class Next` reports the error and preserves `Next`.

## On hold: line migration

- [ ] Check for unhandled trailing tokens before discarding a line. Validate
  block headers before accepting their bodies.
- [ ] Continue migrating line-oriented procedures. Revisit sprites and styles
  separately where the body needs a different grammar.

See [parser-design.md](parser-design.md) for design rationale and open questions.
