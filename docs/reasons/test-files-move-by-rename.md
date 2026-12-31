---
id: test-files-move-by-rename
type: reason
status: current
as-of: 2026-12-30
ruled-by: the maintainers
---

# Test files call os.Rename, and no longer os.CreateTemp

The `atomic-write` row of `gate/shared.json` spared test files both of its calls until they moved onto go-files' write helper. The row now spares them `os.Rename` alone, for good, and refuses `os.CreateTemp` there as in product files.

A test calls `os.Rename` to move a file or a folder that exists: to set a state up, or to swap it under a reader that holds it. The owner's helper, `Writer.Replace` over go-files' `write.FileIn`, writes content and moves nothing, so the wait the row named could not end.

## What was weighed instead

- Naming each test file that renames. Nothing can take the call's place, so each new test that moves a file would need a new name, and the list would only grow.
- A move helper for tests. It would be `os.Rename` under another name.

## Rules it serves

arch.shared.8
