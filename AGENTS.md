# AGENTS.md

## 1. Project Overview & Architecture

### Purpose

Command-line compiler/transpiler written in Go that parses PlantUML Class Diagrams and emits formatted, idiomatic source code (starting with Go, structured for multi-target language extensibility).

### Core Pipeline Flow

  1. **Lexical Analysis:** The [lexer](pkg/tokenizer) produces tokens. The [stream](pkg/stream) buffers them for lookahead and consumption.
  2. **Parsing & AST Construction:** The [recursive descent parser](pkg/parser) builds [AST nodes](pkg/parser/ast).
  3. **Include Resolution:** The [resolver](pkg/resolver) evaluates `!include` directives and resolves file dependencies and diagram tags.
  4. **Code Generation:** The [generator](pkg/generator) validates the model, renders templates, and formats the output (e.g. `go/format` for the [Go backend](pkg/generator/go)).
* **Key Invariants & Guardrails:**
  * **Parser I/O Isolation:** The parser has no direct filesystem access; all external file inclusion is deferred to the [resolver](pkg/resolver) pass.
  * **AST Node Semantics:** Preprocessor directives are classified as `*Directive` (e.g. `IncludeDirective`), whereas diagram render/visibility instructions are classified as `*Command` (e.g. `VisibilityCommand`, `DirectionCommand`).

---

## 2. Codebase & Package Structure

```
puml-as-code/
+-- cmd/
|   +-- main.go                       # Root CLI entry point
|   +-- docs-examples-gen/            # Utility tool to generate documentation examples
+-- internal/
|   +-- helpers/                      # Shared internal helper functions
+-- pkg/
|   +-- tokenizer/                    # Lexical scanner & token definitions
|   |   +-- keyword/                  # Keyword tables & classification
|   +-- stream/                       # Buffered token traversal
|   +-- parser/                       # Recursive-descent parser
|   |   +-- ast/                      # AST node definitions & enums
|   |   +-- dialect/                  # Target-language syntax parsing for members
|   +-- formatter/                    # PlantUML source formatter
|   +-- resolver/                     # Include directives & symbol resolver pass
|   +-- generator/                    # Generator factory & interface
|       +-- go/                       # Go code generator & templates
+-- input/
|   +-- integration_testdata/         # Test diagrams & golden fixtures
+-- output/                           # Target directory for generated output
+-- docs/                             # Language specs & dialect documentation
```

### Inspecting Package APIs
When detailed information is needed about package responsibilities, types, or exported functions, inspect the package doc comments and API dynamically using `go doc`:
```bash
go doc ./pkg/<package-path>
# Examples:
go doc ./pkg/parser
go doc ./pkg/parser/ast
go doc ./pkg/generator/go
```

## 3. Navigating the Codebase

- [Parser design decisions](parser-design.md) include proposals. Check the current code before assuming a proposal is implemented.
- [Parser call tree](parser-levels.md), [compatibility quirks](implementation-quirks.md), and [deferred features](unimplemented.md).

## 4. Writing Go code

- YOU MUST NOT OVERENGINEER.
- Unless an undisputed need arises, external api MUST remain the same. The addition of a helper function, method or struct field warrants a reason of why current implementation is lacking.
- Control flow must be linear as possible. You may divide the function into subfunctions to achieve better flow that `return` allows from function which `continue` or `break` may not provide sufficiently.
- Read the implementation, its callers and relevant tests before changing a contract.
- Make each dispatch decision once. Call the selected function directly instead of encoding the decision in a return value for the caller to dispatch again.
- Do not alias functions or methods to shorten calls, regardless of how long or repetitive the call sites are.
- Give each rule a single implementation. Resolve differences in input representation at the boundary where they arise.
- Use methods for behavior that depends on the receiver. Otherwise, prefer standalone functions with explicit parameters.
- Check the error before using a result. An interface containing a typed nil pointer compares unequal to `nil`.
- Extract helpers for shared logic or a distinct operation. Use comments to explain constraints and non-obvious decisions.
- Use return types to ONLY hand back successful result of the operation or error.
- You must first understand whether the change you are making is ready for backwards compatibility breaking, most changes will allow to fully rearrange function calls and mwthod names at once without bothering with aliasing, wrapping etc.
- Prefer extending existing tests to writing new ones. For example: if there exists a table test, you should add a case to it instead of creating a separate test function, unless the assertions themselves are too specific and would require additional branching to accomodate, THEN AND ONLY THEN can you create separate test function.

### Parser vocabulary

- **Physical line**: a row of source text. 
- **Line** (`Line`): a sequence of tokens up to, but excluding, the next `NEWLINE` token or end of input. A line can span several physical lines because a newline inside a string or block comment does not produce a `NEWLINE` token.
- **Statement**: a complete instruction or declaration in the diagram. A statement can occupy several lines. A line alone does not tell you whether a statement is complete.
- **Dispatch**: choosing which parsing procedure to call. 
- **Parsing procedure**: a function or method that reads one part of the syntax, such as a name, a declaration header or a whole statement. Its **caller** is the procedure that invokes it, generally other dispatching parsing procedure.
- **Cursor**: the position of the next token to read. **Consuming** a token advances that cursor. A detached `Line` has its own cursor. Reading from it does not advance the underlying token stream.
- **Trivia**: comments skipped when reading ordinary syntax but retained with their source positions. A **source span** identifies a region of the original input, from its start up to but excluding its end.
- **Recovery**: deciding where parsing can safely resume after an error. That position is the **synchronization point**.

### Parser contracts

Each parsing procedure, must be able to answer these questions:

1. **Where does it start?** Check which tokens the caller has already consumed and which cursor the procedure advances. If the caller consumed the opening keyword, the procedure must not consume it again from the same stream.
2. **What if the input does not match?** Use only enough lookahead to choose a procedure. If another procedure can still try the same input, leave its cursor unchanged and report no error or warning. Once the syntax is recognized, report malformed input as an error.
3. **Where does it stop?** Leave the cursor at the first token the caller still needs. A procedure parsing a name can leave the rest of the line to its caller. A procedure responsible for the whole line must handle or report any remaining tokens.
4. **Does lookahead agree with parsing?** Use the same rules for both. For example, if lookahead skips comments when counting tokens, parsing must skip them too. Otherwise the same token offset can refer to different input.
5. **Who recovers after an error?** Either the procedure or its caller advances to the synchronization point. If both do it, the second can skip a valid statement. Preserve the malformed input's span and trivia. Leave a closing marker for the procedure that handles the matching opener.

For example, if a style rule is missing `}` and the next line is `</style>`,
the rule procedure reports the missing brace and stops before `</style>`.
The style block procedure consumes `</style>` so the next statement remains available.

### Review and verification

- Use `go test ./... -timeout=2s -skip Golden` for general tests while in development.
- For recovery bugs, put a valid statement after the malformed input and assert that it survives. Exercise the dispatcher when the bug depends on how procedures interact.
- Regenerate stale `*_enumer.go` files with `go generate -run enumer` in the affected package. Do not edit generated code by hand.
