# The parent's book, a stand-in

`book.json` is the book of `fixture-parent` 0.9.0 as the model holds it, the
parent the base fixture (`internal/host/assets/fixture/base`) pins in its
`extends`. A test that runs no store puts it in its release's `rulebook.json`
and has the stand-in store load it. It is written by hand, and JSON has no
comment, so this file says it.

`release/` is the same parent 0.9.0 as a release: `rulebook.json`, the tables
of its tags and tools, and its rules one a line, bindings inside the line, in
`core/std/rules/errors.jsonl`. It holds nothing else, so a test takes the folder
whole and its fingerprint is that of these files. It is written by hand and
says what `book.json` says of the five rules and their two bindings.

| Rule | Status | Binding | Used by |
|---|---|---|---|
| `std.errors.1` | active | golangci-lint source wrapcheck, warning, rung 1, commit | tightened to error by the base fixture's `bindings/std-errors-1.yaml`; bind and rebind in the journeys |
| `std.errors.2` | active | | excluded by the base fixture |
| `std.errors.3` | active | | excluded, then lifted, by the base fixture |
| `std.errors.4` | active | golangci-lint source errorlint, error, rung 1, commit | exclude, then include, in the journeys; a weakening rebind is refused |
| `std.errors.5` | retired | | include ends not ready |

The bindings are what an overlay's own binding of a parent's rule is held to
(S34, S70): the overlay may tighten them by a record of its `bindings/`, and a
change that weakens one, moves it, or changes its rung or run point is
refused.
