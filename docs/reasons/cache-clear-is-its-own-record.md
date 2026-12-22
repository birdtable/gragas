---
type: reason
status: current
as-of: 2026-12-22
---

# A cache clear is its own record: a killed one is finished by the next

`gragas cache clear --apply` begins no run in the file journal, and its row in `gate/crash.json` is a scripted crash test.

A run is journalled so that a killed command can be rolled back to the root before it. A clear has nothing to roll back to: it writes no file of the root, and it only removes what is past its age (closed runs, oldest first, then the scratch folders of stopped runs and the tools' caches), each of which the next clear would remove too. What is left after a kill is itself the list of what is still to do, so a second record would say nothing the folders don't, and would be one more thing to clear.

A kill leaves each closed run in one of three states, and never open:

- **Whole or gone**, when it falls between two removals.
- **Closed with copies missing**, when it falls inside the removal of one run, because the file journal removes a run's copies before it takes the run out of its list. `journal restore` reads every kept copy before it prints a line, so it refuses such a run, names the missing copy and prints no line for any file of it. The next clear removes the run.

An open run is never a clear's to remove, so a clear, killed or not, leaves it to `journal recover`.

## Rules it serves

store.recovery.2
