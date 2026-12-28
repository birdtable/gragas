---
type: reference
status: current
as-of: 2026-12-22
---

# Asking for rules

This page is for a person or an agent working in a project that uses a rulebook. These commands read, and change none of your files.

```text
gragas status                  what applies to the project, and where it stands
gragas explain <path>          the rules a file is held to, also before it is written
gragas explain <id>            one rule: its statement, its reasoning and an example pair
gragas explain <tool> <key>    the rules that hold one entry of a tool's config
```

Add `--json` to get the same as one document.

In a rulebook, `gragas explain <id> <id> ...` answers several rules in one call, in the order asked, and reads the rulebook once.

A path that no part of the rulebook covers is answered with no rules. An entry that no rule explains is named as unmapped, with its tool.

## Search and count

`gragas query` answers one SELECT over the rules, or a saved query by its name. `gragas schema` says which tables there are and what each column holds. `gragas coverage` shows which rules a check holds and which have none.

```text
gragas schema                                             the tables
gragas schema rules                                       one table's columns
gragas query "SELECT rule_id, statement FROM rules"       your own question
gragas query --file a/x.go                                the rules for a file
gragas query find --param words="error handling"          the closest matches
gragas coverage                                           rules and the entries that hold them
```

A query only reads. An answer that is too long is cut at a row, and the run prints the command for the next part.

## Where a pinned release is fetched

`gragas explain` can fetch the pinned release into the cache when the cache has no copy of it, and it holds what it fetched to the fingerprint the lock records ([pinning a release](pinning-a-release.md)).
