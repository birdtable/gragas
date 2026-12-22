---
id: journal-copy-kept-by-the-file-journal
type: reason
status: current
as-of: 2026-12-13
ruled-by: the maintainers
---

# The journal-copy row goes: the file journal keeps each copy and puts it back

The journal-copy row in `gate/shared.yaml` is removed, with the export it named, `Journal.Keep` of `internal/host/fs`.

The row was later while go-files had no form that keeps a file and puts it back over two roots, the project's and the held state folder. The write path no longer needs one. Every write of a root's files now goes through go-files' file journal, as `port.FileJournal`: it keeps the old bytes of each file in its own state folder before the file changes, and a roll-back puts them back. host/fs adapts that journal and keeps no copy and no restore of its own, so no copy of the primitive stands outside the library, and `Journal.Keep` is gone.

The row banned no primitive, so removing it lets nothing in.

## Rules it serves

arch.shared.8
