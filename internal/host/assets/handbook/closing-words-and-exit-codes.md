---
type: reference
status: current
as-of: 2026-12-22
---

# Closing words and exit codes

Every run ends on one of {{closing-words}} closing words. A person reads the word, and a script reads the exit code.

| Word | Exit code | What it means |
| --- | --- | --- |
| done | 0 | the command finished. In a project `gragas check` can list findings and still end done |
| failed | 1 | gragas itself failed. The run's id is printed |
| findings | 1 | something the command counts as failing was found |
| usage | 2 | the command or its words were not understood |
| busy | 3 | another run holds the lock |
| not ready | 4 | something the command needs is not there |
| refused | 5 | gragas will not do it, and says why |
| declined | 6 | a plan was shown and not applied |

`failed` and `findings` share an exit code. The word tells them apart, and so does the document `--json` prints.

A run that did not end done says what to type next, where there is something to type.
