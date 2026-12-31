---
id: test-walks-stay-by-name
type: reason
status: current
as-of: 2026-12-30
ruled-by: the maintainers
---

# A test file that walks for itself is named in the row

The `walk` row of `gate/shared.json` let every test file call `filepath.WalkDir` until the test files that walk the temp trees they build called host/fs's `Tree.List`. They do now, through `repotest.List` and `repotest.ListOrNone`, and so do the walks of the program's own source that start below the repository root.

The files left need the walk itself, and the row names each with its reason: it reads a mode, a link or a time, which an entry of `Tree.List` does not carry; it walks from the repository root, below which `node_modules` folders lie; or it walks before any test runs. The names take the place of the reprieve of every test file, so nothing grows, and they only shrink. The lint names an exclusion that spared nothing.

A walk that proves that something is not there, or that nothing changed, moves only where the listing shows all the walk showed: folders, empty ones too, links, hidden files, files git leaves out, and an error where the walk gave one.

The `walk-fs` row names its test files the same way. A test walk of an `os.DirFS` call moved to `repotest.List`; the files left walk an `fs.FS` they are handed or build, which `Tree.List` does not take.

## What was weighed instead

- A helper around `fs.WalkDir` for tests alone. It would be the same call under another name, and most of the core may not import `host/fs`.
- Keeping the whole-folder reprieve. A new test file would walk with no word, and nothing would say which walks are left.

## Rules it serves

arch.shared.8
