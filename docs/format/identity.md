---
type: spec
status: current
as-of: 2026-11-09
---

# Identity: rulebook.json

The identity says what a rulebook is: its name, its version, its kind, who owns it, how it is governed, what it extends and imports, and the set it was tested with. gragas reads it from `rulebook.json`, at the root of a rulebook. The fields below are the schema's, and the file names some otherwise, such as `contract` for `format`. The index of [the format](README.md) says how to read a table.

Schema: [identity.schema.json](../../internal/host/assets/format/schema/v3/identity.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `format` | yes | The format version, always 3 here. gragas reads 3 alone: an older one is a finding, and a newer one stops it and names both |
| `name` | yes | The rulebook's slug. Its releases, pins and the overlay field of an exclusion refer to it |
| `version` | yes | A semver, declared once at init for the first release. Every later release computes its own, and `gragas release --apply` writes it here, or into the rulebook's own table in the table form. A release refuses any other version than the last release's or the one it computes |
| `kind` | yes | One of `base`, `overlay`, `companion`, `fork`, `archived`. A base stands alone; an overlay extends a parent at a pin; a companion is a base that cites a guide its owner does not control, by anchor, and never copies it; a fork records its origin; an archived rulebook is frozen, with a successor and a rule map |
| `licences` | yes | The licence of each thing the rulebook ships |
| `licences.rules` | yes | An SPDX expression for the rules and their prose |
| `licences.checker_code` | no | An SPDX expression for the hand-written checkers. Absent when the rulebook ships none |
| `licences.presets` | no | An SPDX expression for the generated presets |
| `language` | yes | The language the rulebook is written in. Translations are [designed only](designed.md) |
| `docs_url` | no | The base URL of the published pages |
| `explorer_url` | no | The base URL of an explorer the owner hosts |
| `docs_profile` | no | The docs profile taken when none is asked for, a name as `gragas docs --profile` takes one |
| `settings` | no | What the rulebook sets for the projects it judges, over gragas's own values; at least one member |
| `settings.agents_max_file_bytes` | no | The most bytes of the agent index and of each rule file for agents, at least 1. Left out: gragas's own |
| `extends` | no | The parent of an overlay, at a pin. Absent in a base |
| `extends.rulebook` | yes | The parent's short name or a full location |
| `extends.version` | yes | The pin: the parent's version |
| `extends.source` | no | Where to fetch the parent from |
| `extends.content_hash` | no | The content hash of the pinned parent release, `t2:` and 64 lower-case hexadecimal digits, the release's fingerprint. You give it: `gragas init` asks for it (`--parent-hash`) and refuses an overlay without one. A fetched release that does not hash to it is refused. Absent only until that check is built |
| `imports` | no | Parts taken from other rulebooks, each at a pin. Absent when nothing is imported |
| `imports[].rulebook` | yes | The imported rulebook |
| `imports[].version` | yes | The pin |
| `imports[].source` | no | Where to fetch it from |
| `imports[].content_hash` | no | The content hash of the pinned release, as `extends.content_hash` is. `gragas init` takes it with each `--import`; an import you add later is an edit of this file with its hash written in (S69) |
| `imports[].parts` | yes | The part slugs taken, at least one |
| `owners` | yes | The people or teams that own the rulebook, at least one. A review of checker code counts only by one of them ([checkers](checkers.md)). |
| `governance` | yes | How the rulebook takes change |
| `governance.contribution` | yes | `open`, `proposals` or `closed`: who may propose a change |
| `governance.checker_publishers` | no | Who may publish checker code |
| `governance.checker_second_reviewer` | no | Whether checker code needs a second reviewer: one of `owners` other than its publisher |
| `governance.checker_proof` | no | `isolated` or `sandboxed`: the proof level checker code from a third party must reach |
| `governance.decision_required` | yes | Whether a promotion to trial or active needs a recorded decision |
| `governance.trial_releases` | yes | The releases a trial's window takes, at least 1; the window takes 30 days too |
| `governance.review_days` | yes | The default cadence of a rule's `review_by`, in days, at least 1 |
| `tested` | no | The set a release was proven with. Proposed by the proof and fixed at the release's yes |
| `tested.tools` | no | The tools and the version of each |
| `tested.tools[].name` | yes | A tool's slug |
| `tested.tools[].version` | yes | The version, as the tool prints it. For `gragas` it is the way it judges a pair, as a proof cell names it, not its release |
| `tested.plugins` | no | The plugins and the version of each |
| `tested.plugins[].name` | yes | A plugin's slug |
| `tested.plugins[].version` | yes | The version |
| `tested.kits` | no | The test kits and the version of each |
| `tested.kits[].name` | yes | A kit's slug |
| `tested.kits[].version` | yes | The version |
| `tested.adapters` | no | The plugins and the version of each (the field keeps the name `adapters`) |
| `tested.adapters[].name` | yes | A plugin's slug |
| `tested.adapters[].version` | yes | The version |
| `tested.min_engine` | yes | The oldest engine, as a semver, that reads the rulebook |
| `budgets` | no | Word limits the prose lint holds the rules to |
| `budgets.statement_words` | no | The most words in a statement |
| `budgets.reasoning_words` | no | The most words in a rule's reasoning |
| `hand_written_presets` | no | The tools whose presets the owners write by hand, by slug, each once |
| `presets_in_tree` | no | `false`: the release makes the generated presets and none lies in the tree, so a missing one is no finding, one that is there is one, and `preset --apply` writes none. Files of `hand_written_presets` and copies a project owns are unchanged. Left out or `true`, a missing one is a finding |
| `committed_generated` | no | The generated files the repository commits, each once, by file name: `[ids.lock]`, or `[ids.lock, rules.json]` when both are; the list always holds the lock. Left out, both are |

## Rules the fields come with

- `extends` is for an overlay, and an imported rule or a parent's rule can only be tightened by a binding that names it in `tightens` (see [rules](rules.md)).
- An `imports` entry names parts by slug; ids stay namespaced by the prefix of the rulebook that owns them.
- A rulebook may be named `gragas`. That word is reserved only as a part name (see [structure](structure.md)): a rule id is three words and starts with a part, never with a rulebook's name, so no rule id meets an engine check's, such as `gragas.validate.1`.
- `budgets` sets the limits of the prose lint (S24): a statement is one sentence in the imperative within `statement_words`.
- `committed_generated` says which of the generated files the repository commits. A file the list leaves out is a build output, so a rulebook that commits only `rulebook/ids.lock` keeps `rulebook/rules.json` a build output written when asked, and two pull requests that each add a rule do not conflict in it. `rulebook/ids.lock` is never left out: a list without it is refused, since a new id that reaches the book without its lock line would be issued twice. A list that leaves out `rulebook/rules.json` while the repository tracks it is a finding at the key: list it, or stop tracking it. Tracking is read through the history, and `rulebook/rules.json` is a build output only where the history says it is not tracked: with no git, or a history that cannot be read, it is treated as listed. With the key left out, both files are committed, as before the key.
- `hand_written_presets` lists the tools whose presets the owners write by hand. No plugin is asked to rank a value of a listed tool, and the conflicts listing does not end not ready for want of one; two values of it that differ as text are a conflict, at one target: the same key at two targets is two entries for a listed tool, and one for any other. A tool a rule binds that no installed plugin serves and the list does not name still ends it not ready, so the list is never the default. A listed tool no active or trial rule binds is a finding, and so is a listed tool an installed plugin serves.

## Example

The base fixture is an overlay of a stand-in parent, with one import:

```yaml identity.schema.json
format: 3
name: fixture-base
version: 1.2.0
kind: overlay
licences:
  rules: CC-BY-4.0
  checker_code: Apache-2.0
  presets: MIT
language: en
docs_url: https://example.com/fixture-base/
explorer_url: https://example.org/fixture-base/explorer/
extends:
  rulebook: fixture-parent
  version: 0.9.0
  source: https://example.com/fixture-parent.git
  content_hash: t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640
imports:
  - rulebook: fixture-other
    version: 0.3.0
    source: https://example.org/fixture-other.git
    content_hash: t2:b77b6a5859c584ff1f1acf5fc4f59e3d19d9a213e8bcf5a944a130fb0b3fa6c2
    parts: [ui]
owners: [alex]
governance:
  contribution: proposals
  checker_publishers: [alex]
  checker_second_reviewer: true
  checker_proof: sandboxed
  decision_required: true
  trial_releases: 2
  review_days: 180
tested:
  tools:
    - {name: golangci-lint, version: 2.1.0}
    - {name: stylelint, version: 16.0.0}
  plugins:
    - {name: wrapcheck-plugin, version: 1.4.0}
  kits:
    - {name: fixture-kit, version: 0.2.0}
  adapters:
    - {name: golangci-lint, version: 1.0.0}
  min_engine: 0.1.0
budgets:
  statement_words: 30
  reasoning_words: 80
hand_written_presets: [sqlfluff]
committed_generated: [ids.lock, rules.json]
```
