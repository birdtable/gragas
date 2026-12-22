---
id: common-git-dir-waits-on-go-gitrun
type: reason
status: superseded
superseded-by: common-git-dir-read-where-used
as-of: 2026-12-03
ruled-by: the maintainers
---

# The common-git-dir row waits on go-gitrun's gitenv, not go-proc's

The common-git-dir row in `gate/shared.yaml` is `later`. It stays so while the platform library that holds gitenv does not give the common git dir. With it, the swap from the gap package that held the read is one import.

The shared libraries moved gitenv from go-proc to go-gitrun, and gragas pins go-gitrun v0.3.0. The wait it names was "go-proc's gitenv gives the common git dir", and no longer can be met, because go-proc no longer holds gitenv. It becomes "go-gitrun's gitenv gives the common git dir".

This is the same wait moved with the code, not a ban put off. The row bans no primitive before or after, its owner and export are unchanged, and it still lifts on the day the library that holds gitenv gives the helper.

The row and its package are gone since, on the record `common-git-dir-read-where-used`.

## What was weighed instead

- Leaving the wait on go-proc's gitenv. It can no longer be met, because go-proc no longer holds gitenv.

## Rules it serves

arch.shared.8
