---
type: reason
status: current
as-of: 2026-12-03
---

# The walk row splits by what it walks: a folder's path, or an fs.FS

The walk row in `gate/shared.yaml` banned two primitives, `filepath.WalkDir` and `fs.WalkDir`, and was `later`, so it banned neither. It now splits in two.

- `walk` keeps `filepath.WalkDir`, and its ban is on (`local`). The two product sites that walked a folder by its path, in `cmd/gragas-dev`, list it through host/fs's `Tree.List` now. No product file beside the owner calls it.
- `walk-fs` takes `fs.WalkDir`, and stays `later`. Nine product sites in nine files still call it, and its until names each file. Eight walk an fs.FS that `Tree.List` does not take: an embed.FS, a port's view, or a root's `FS()`. The ninth, the gate's test helper `gatetest`, walks an `os.DirFS` of a temp copy, a folder by its path. `Tree.List` could take that one, and it moves with the rest.

The check reads two widenings in this. The walk row no longer bans `fs.WalkDir`, and its test files' reprieve ends on another wait. Neither one lets anything in. `fs.WalkDir` is banned no less than before, since the walk row was `later` and banned nothing, and `walk-fs` now holds it with its own until. The test files stay spared, and only the wait's words change: the product sites the old wait named are the ones that now call `Tree.List`, or that `walk-fs` names. What the split gains is that one primitive is banned where none was.

No shared module owns a walk. go-files walks only inside its own sums, copies and removals, and exports no walk, so `walk` is `local` and not `shared`.

Decided by the host lead, 3 Dec, on the G2b walk batch: the row splits in two, the folder half's ban comes on, and the fs.FS half waits on its nine sites by file.

## Rules it serves

arch.shared.8
