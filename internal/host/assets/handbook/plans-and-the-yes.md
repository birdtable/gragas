---
type: reference
status: current
as-of: 2026-12-22
---

# Plans and the yes

A command that changes something shows its plan first. Nothing is written until you say yes, and the yes is the same command again with `--apply`. The plan ends on the line to type.

## What a plan shows

- what changes, with each rule's standing before and after,
- what the people who use the rules have to do about it,
- what is written where, file by file,
- the waivers and baselines the change moves or leaves without a rule,
- the files that are made again from the rules,
- the question.

A part with nothing to say is left out.

## What the yes records

A yes adds a line to a history, the rulebook's own in a rulebook and `.gragas/history.jsonl` in a project, with who said it, when, and the digest of the plan. Where a command asks for more than `--apply`, the plan names it: a plugin's approval takes the digest of its bytes, a withdrawal the release's name after `--confirm`, and an archive the rulebook's own.

## Without a yes

A plan that is shown and not applied ends "declined". A script reads that as its own exit code, so a dry run never looks like a change that was made ([closing words](closing-words-and-exit-codes.md)).
