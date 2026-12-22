---
id: walk-fs-ban-allows-by-name
type: reason
status: current
supersedes: walk-splits-by-what-it-walks
as-of: 2026-12-22
ruled-by: the maintainers
---

# The walk-fs ban is on, with ten packages allowed by name

The walk-fs row in `gate/shared.yaml` was `later`, so it banned nothing: any package could call `fs.WalkDir`. It is `local` now, and the lint refuses the call outside `internal/host/fs` and ten packages the row allows.

The row waited for nine product sites to call host/fs's `Tree.List`. They can't, and nor can a tenth that came after them, `internal/host/treepin`. `Tree.List` takes a root on the disk and a path in it, and it answers entries. These sites hold something else:

- An fs.FS their caller hands them: `cmd/gragas-dev`, `internal/core/api`, `internal/core/audit`, `internal/dev/gate` and `internal/dev/newcommand`. A test hands them a map or a temp folder through the same door. The two core packages may import no adapter either.
- An os.Root they opened or were given: `cmd/gragas-generate`, `internal/host/tool` and `internal/host/treepin`. No name in the walk leaves the root. An adapter imports no other adapter, so the two under `internal/host` can't reach host/fs.
- An embed.FS inside the program, which has no path on the disk: `internal/host/assets`.
- The view that is under test: `internal/port/contracttest` compares a walk of the fs.FS view with what `Tree.List` answers, so it needs both.

The wait was also out of date. It named `internal/repo/gatetest`, which walks nothing now, and it missed `internal/core/api` and a second file of `internal/core/audit`.

What the ban does not catch: an allowance is a whole package's, so a second walk inside one of the ten passes the lint. A new walk there is for the reviewer to see.

The list only shrinks. A package added to it needs a decision record the base does not hold, which the registry check asks for, and `gate/baselines.yaml` counts it. A package whose last walk goes is reported by a test until it leaves the list.

Test files stay spared, since they walk the trees and the views they build. Their reprieve waited on the same nine sites. It ends now when they list an fs.FS through one helper.

It supersedes the wait in `walk-splits-by-what-it-walks`.

## What was weighed instead

- Waiting until the product sites call host/fs's `Tree.List`. They can't: it takes a root on the disk and a path in it, and these sites hold something else.

## Rules it serves

arch.shared.8
