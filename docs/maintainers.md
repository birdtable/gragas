---
type: reference
status: current
as-of: 2026-12-22
---

# Maintainers

gragas is owned by `birdtable`, and this repository is its home. A maintainer is named by the role and the area, not as a person.

| Area | What it covers | Who maintains it |
|---|---|---|
| Format | the rulebook format: [the format spec](format/README.md) and its schemas in `internal/host/assets` | the maintainers of the format, `birdtable` |
| Adapters | the engine's adapters, `internal/host` behind the ports of `internal/port`, and the plugins that read and run a tool, which live in birdtable/gragas-plugins | the maintainers of the adapters, `birdtable` |
| Explorer | the explorer and the pages it shows: `explorer` | the maintainers of the explorer, `birdtable` |
| Contract | the documented data other programs read: `contract` | the maintainers of the contract, `birdtable` |
| Handbook | the engine's handbook: `internal/host/assets/handbook` | the maintainers of the handbook, `birdtable` |

## Where to ask

Ask in [the repository's issues](https://github.com/birdtable/gragas/issues), and say which area it is about. A change to the format, to the contract or to an adapter's shape is a proposal under [the proposal template](process/proposal-template.md).

Report a vulnerability as [the security policy](../SECURITY.md) says, never in an issue.

No response time is promised.

## Who decides

A decision is recorded in `docs/reasons/`, one record for each, with the role that ruled it: the owner or the maintainers.
