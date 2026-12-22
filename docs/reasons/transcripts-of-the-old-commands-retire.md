---
id: transcripts-of-the-old-commands-retire
type: reason
status: current
as-of: 2026-12-04
ruled-by: the maintainers
---

# The transcripts of the old commands retire with the commands

Before the first move of the engine's rebuild, the output of every command of the old tree, every dry run and `gen --check` was recorded as a transcript over the owner's rulebook, and each step of the move reran them and showed an empty diff (the order of the moves in the architecture). They held the move to one promise: the owner's gate, which ran the old `check` and `gen`, reads the same bytes while the code moves under it.

That promise has no consumer left. The owner's rulebook moved to a repository of its own in format 3, and gragas reads it as a pinned release. The old `check` and `gen` are deleted, and no Taskfile member, hook or workflow runs them. A transcript of a deleted command records output nobody reads, and a transcript of the kept commands over a rulebook that is no longer in this tree records a folder that is gone.

So the transcript test and its goldens are deleted with the commands, not rerun against something new.

- 126 owner transcripts (`owner-*.golden`) and the test that ran them are gone. So are the other goldens of the old `check` and `gen`, 148 goldens in all.
- Of the 545 journey goldens before the cut, 397 are kept. 386 of them keep every byte through the cut, which is the transcripts' promise, held by the goldens of the commands that stay. The other 11 are the help and menu screens, which lose the rows of the deleted commands.
- Two goldens are new: `owners-gate-check-80` and `owners-gate-preset-check-80`, the gate's own two screens over a rulebook repository. Each is held by its golden and refused one byte off without `-update`.

What replaces the contract is the rule the transcripts served, held for the commands that ship. Every built command and flag of `docs/command-tree.json` is held to a golden's command line. The known gaps are named exactly, and that list only shrinks. A registered command with no golden, and a tree with no command, are both refused by plants.

The move from here is not a carry-over of an old tree. A command's output changes in the commit that changes its golden, and the diff is what review reads.

The old commands go, and with them the transcripts that held them still.

## What was weighed instead

- Rerunning the transcripts against something new. A transcript of a deleted command records output nobody reads, and one of the kept commands over a rulebook no longer in this tree records a folder that is gone.

## Rules it serves

arch.structure.8
tests.generated.5
