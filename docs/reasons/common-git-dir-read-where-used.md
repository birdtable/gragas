---
id: common-git-dir-read-where-used
type: reason
status: current
supersedes: common-git-dir-waits-on-go-gitrun
as-of: 2026-12-03
ruled-by: the maintainers
---

# The common-git-dir row goes: the common git dir is read where it is used

The common-git-dir row in `gate/shared.yaml` is removed, with its package and the platformgap layer that held it.

The row waited for go-gitrun's gitenv to give the common git dir, so that the swap from the gap package would be one import. Nothing waits on that any more. go-gitrun v0.3.0 reads the common git dir inside its own verbs, where it needs it. gragas's one other user, a docs test, reads it itself, in the environment gitenv gives: no `GIT_` name of the caller's, no system or global config, with git reading the folder alone and answering the path absolute.

So no copy of the read stands where a shared row would ban it. The row banned no primitive, so removing it lets nothing in.

It supersedes the wait in `common-git-dir-waits-on-go-gitrun`.

## What was weighed instead

- Keeping the row waiting for go-gitrun's gitenv. Nothing waits on that any more: go-gitrun reads the common git dir inside its own verbs, and gragas's one other user reads it itself.

## Rules it serves

arch.shared.8
