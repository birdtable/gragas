---
type: reference
status: current
as-of: 2026-12-22
---

# When a run goes wrong

This page is for a person whose run stopped, or who wants to undo one, or to report a fault.

## Undo a run

A copy of every file that gragas replaces is kept.

```text
gragas journal --help               what the record is
gragas journal list                 each run, and how it ended
gragas journal recover --apply      roll back the runs that were interrupted
gragas journal restore <run>        print the lines that put one run's files back
```

A run that was stopped is rolled back, not finished: plan it again. `restore` runs nothing. In a POSIX shell you read its lines and paste them. For PowerShell or cmd it prints no line: it says each step in words.

## Free the space

```text
gragas cache --help           what is kept on this machine
gragas cache list             how much, and how old
gragas cache clear --apply    remove old closed runs, left scratch folders and caches
```

A run that never closed is never removed, since a roll back may need it. `cache clear --apply` also empties the tools' caches of every project of this account, so a step that runs meanwhile, in any project, may fail. Of the journal it clears the old runs of this folder alone.

## Report a fault

Say which build you run, and give the run's id where gragas printed one.

```text
gragas version
```

These pages are in the program, so you can read them with no network:

```text
gragas handbook                       the chapters
gragas handbook pinning-a-release     one chapter
```
