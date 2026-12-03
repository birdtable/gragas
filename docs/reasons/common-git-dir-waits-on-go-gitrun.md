---
type: reason
status: current
as-of: 2026-12-03
---

# The common-git-dir row waits on go-gitrun's gitenv, not go-proc's

The common-git-dir row in `gate/shared.yaml` is `later`. It waits until the platform library that holds gitenv gives the common git dir. Then the swap from `internal/platformgap/goproc/commondir` is one import.

Platform moved gitenv from go-proc to go-gitrun, and gragas PR 80 pins go-gitrun v0.3.0. The wait it names was "go-proc's gitenv gives the common git dir", and no longer can be met, because go-proc no longer holds gitenv. It becomes "go-gitrun's gitenv gives the common git dir".

This is the same wait moved with the code, not a ban put off. The row bans no primitive before or after, its owner and export are unchanged, and it still lifts on the day the library that holds gitenv gives the helper.

Decided by the gate lead, 3 Dec, on the gate review's CHANGES item 8 on gragas PR 80.

The row and its package are gone since. The one user, a docs test, reads the common git dir itself in gitenv's environment, so nothing waits on the helper, and the wait this record moved has no row to stand in.

## Rules it serves

arch.shared.8
