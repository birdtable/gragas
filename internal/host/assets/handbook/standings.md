---
type: reference
status: current
as-of: 2026-12-22
---

# Standings

A rule's standing says what holds it. gragas works it out from the rule's status, its strength and its bindings, so nobody types it. There are {{standings}} standings.

| Standing | Symbol | What it means |
| --- | --- | --- |
| proposed | ? | the rule is proposed and has no standing yet |
| enforced | + | a tool, or a check that runs by itself, holds it |
| reviewed | ~ | only review holds it |
| planned | o | it says must or should, and nothing holds it yet |
| advisory | - | it says may, and nothing holds it |
| retired | x | the rule is retired |

## Marks

A mark stands beside a standing and never replaces it.

| Mark | Symbol | What it means |
| --- | --- | --- |
| trial | ^ | the rule is on trial, and a tool that can warns where it would fail |
| blocked | ! | entries of a tool's config are in conflict with each other |
| unproven | * | the proof that the tool catches the bad example is missing, failing or not run ([proving](proving-a-rulebook.md)) |

`gragas explain <id>` says a rule's standing and marks ([asking for rules](asking-for-rules.md)).
