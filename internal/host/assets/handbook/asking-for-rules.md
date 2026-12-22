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

A path that no part of the rulebook covers is answered with no rules. An entry that no rule explains is named as unmapped, with its tool.

`gragas explain` can fetch the pinned release into the cache when the cache has no copy of it, and it holds what it fetched to the pin's content hash ([pinning a release](pinning-a-release.md)).
