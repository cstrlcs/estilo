# estilo

Strict Go parser for CSS, SCSS and Tailwind CSS with exact byte offsets. It only parses: it does not validate properties, compile Sass or evaluate expressions.

## Principles

- **The reference decides.** Input the dialect's reference rejects reports an error; input it accepts reports none. References: CSS Syntax Level 3 Editor's Draft (`w3c/csswg-drafts` `css-syntax-3/Overview.bs`), Dart Sass 1.108.2, Tailwind 4.3.5. Read their source, not memory. Deliberate strictness gets its reason in the golden header or `testdata/css-parsing-tests/divergences.txt`.

## Commands

- Finish only when `just ready` and `GOTOOLCHAIN=go1.26.0 go test ./...` pass.
- Run golangci-lint with `--allow-parallel-runners`; without it, it refuses to run beside another instance.
- `ESTILO_UPDATE_GOLDENS=1 go test -run 'TestGoldens/^<dialect>$/^<name>$' .` rewrites one golden from the code's output; read the diff before keeping it.
- `ESTILO_UPDATE_DIVERGENCES=1 go test -run TestCSSParsingTests .` rewrites `divergences.txt`; give each new entry a reason.
- Fixtures under `testdata/*/` are regenerated with the script and pins in that folder's `README.md`.

## Architecture

- `internal/core` varies by dialect only through `Dialect` and `AtRule` fields, one behaviour per field; anything else goes in the dialect's grammar (`core.WithGrammar`).

## Testing

- A fix adds a golden that fails without it.
