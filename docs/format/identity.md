---
type: spec
status: current
as-of: 2026-12-31
---

# Identity: rulebook.json

The identity says what a rulebook is: its name, its version, its kind, who owns it, how it is governed, the base it stands on, and the set it was tested with. gragas reads it from `rulebook.json`, at the root of a rulebook. The fields below are the schema's, and the file names some otherwise, such as `contract` for `format`. The index of [the format](README.md) says how to read a table.

Schema: [identity.schema.json](../../internal/host/assets/format/schema/v3/identity.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `format` | yes | The format version, always 3 here. gragas reads 3 alone: an older one is a finding, and a newer one stops it and names both |
| `name` | yes | The rulebook's slug. Its releases and pins refer to it |
| `version` | yes | A semver, declared once at init for the first release. Every later release computes its own, and `gragas release --apply` writes it here, or into the rulebook's own table in the table form. A release refuses any other version than the last release's or the one it computes |
| `kind` | yes | One of `base`, `companion`, `fork`, `archived`. A companion is a base that cites a guide its owner does not control, by anchor, and never copies it; a fork records its origin; an archived rulebook is frozen, with a successor and a rule map |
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
| `base` | no | The rulebook this one stands on ([on a base](composition.md)). Absent without one |
| `base.name` | yes | The base's name |
| `base.version` | yes | The release of it |
| `base.source` | no | Where to fetch it from; absent for its name |
| `base.fingerprint` | no | The content hash of that release, `t2:` and 64 lower-case hexadecimal digits. Empty or left out, `release --apply` is refused and shows the fetched one |
| `base.publishers` | no | The publishers of the base's checker code said yes to |
| `bases` | no | The layers below a release made on a base; `release` writes it and no person does |
| `bases[].name` | yes | A layer's name |
| `bases[].version` | yes | The release of it |
| `bases[].source` | no | Not in a row `release` writes |
| `bases[].fingerprint` | no | The content hash of that release |
| `bases[].publishers` | no | Not in a row `release` writes |
| `bases[].lock` | no | The rules the layer locks, each by its id |
| `bases[].allow` | no | The lines that open one of them |
| `bases[].allow[].rule` | yes | The id of one rule the layer locks |
| `bases[].allow[].project` | yes | As `allow[].project` |
| `bases[].allow[].reason` | yes | Why |
| `bases[].allow[].until` | yes | The last day it opens the rule, as YYYY-MM-DD |
| `bases[].allow[].owner` | no | As on a project's line |
| `bases[].allow[].approved_by` | no | As on a project's line |
| `bases[].allow[].review_by` | no | As on a project's line |
| `bases[].require` | no | The fields the layer asks of a line of a project |
| `bases[].require_rules` | no | The rules of its release, which are those it asks them of |
| `base.take` | no | The rules or subjects of the base taken; left out: every rule |
| `base.take[].rule` | no | A rule taken; a line holds it or `subject` |
| `base.take[].subject` | no | A subject whose rules are taken |
| `skip` | no | The base's rules left out, a line each |
| `skip[].rule` | no | The rule left out; a line holds it or `subject` |
| `skip[].subject` | no | The subject left out |
| `skip[].reason` | yes | Why |
| `skip[].owner` | no | Who answers for the line |
| `skip[].approved_by` | no | Who approved it |
| `skip[].review_by` | no | The day it is looked at again |
| `change` | no | Values the rulebook gives the base's rules, a line each |
| `change[].rule` | yes | The rule |
| `change[].tool` | no | The tool of the setting, with `key` |
| `change[].key` | no | The setting, with `tool` |
| `change[].value` | yes | The value |
| `change[].reason` | yes | Why |
| `change[].owner` | no | Who answers for the line |
| `change[].approved_by` | no | Who approved it |
| `change[].review_by` | no | The day it is looked at again |
| `level` | no | How loud the base's rules are, a line each |
| `level[].for` | yes | `all`, `subject:<name>` or `rule:<id>` |
| `level[].is` | yes | `report`, `warn` or `error` |
| `level[].reason` | no | Why; a quieter line states it |
| `owners` | yes | The people or teams that own the rulebook, at least one. A review of checker code counts only by one of them ([checkers](checkers.md)). |
| `governance` | yes | How the rulebook takes change |
| `governance.contribution` | yes | `open`, `proposals` or `closed`: who may propose a change |
| `governance.checker_publishers` | no | Who may publish checker code |
| `governance.checker_second_reviewer` | no | Whether checker code needs a second reviewer: one of `owners` other than its publisher |
| `governance.checker_proof` | no | `isolated` or `sandboxed`: the proof level checker code from a third party must reach |
| `governance.decision_required` | yes | Whether a promotion to trial or active needs a recorded decision |
| `governance.trial_releases` | yes | The releases a trial's window takes, at least 1; the window takes 30 days too |
| `governance.review_days` | yes | The default cadence of a rule's `review_by`, in days, at least 1 |
| `require` | no | The fields a project's `skip`, `change` and `level` lines that touch a rule of this rulebook must hold: at least one of `reason`, `owner`, `approved_by` and `review_by`, each once (spec S39). Left out, the rulebook asks for none. An approval is a recorded name, which gragas does not verify |
| `lock` | no | The locked rules: rule ids and `subject:<name>` entries, each once, each naming an active or trial rule. A project that takes the rulebook cannot go round them (spec S77). Left out, nothing is locked; an empty list is refused |
| `allow` | no | The openings of locked rules, one a rule and project (spec S77) |
| `allow[].rule` | yes | The id of one rule that `lock` covers |
| `allow[].project` | yes | The `name` in the project's pin. The project writes it itself, so the line is a record and no proof of who asks |
| `allow[].reason` | yes | Why |
| `allow[].until` | yes | The last day it opens the rule, as YYYY-MM-DD |
| `allow[].owner` | where `require` asks | As on a project's line |
| `allow[].approved_by` | where `require` asks | As on a project's line |
| `allow[].review_by` | where `require` asks | As on a project's line |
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
| `private` | no | `true`: the rulebook is private. A project whose `.gragas/pin.json` does not say `private: true` is told a rule's number and not its text. A release over a private base is refused unless it says `true` too. Left out or `false`, the rulebook is public |
| `committed_generated` | no | The generated files the repository commits, each once, by file name: `[ids.lock]`, or `[ids.lock, rules.json]` when both are; the list always holds the lock. Left out, both are |

## Rules the fields come with

- [On a base](composition.md) says what `take`, `skip`, `change` and `level` do.
- A rulebook may be named `gragas`. That word is reserved only as a part name (see [structure](structure.md)): a rule id is three words and starts with a part, never with a rulebook's name, so no rule id meets an engine check's, such as `gragas.validate.1`.
- `budgets` sets the limits of the prose lint (S24): a statement is one sentence in the imperative within `statement_words`.
- `committed_generated` says which of the generated files the repository commits. A file the list leaves out is a build output, so a rulebook that commits only `rulebook/ids.lock` keeps `rulebook/rules.json` a build output written when asked, and two pull requests that each add a rule do not conflict in it. `rulebook/ids.lock` is never left out: a list without it is refused, since a new id that reaches the book without its lock line would be issued twice. A list that leaves out `rulebook/rules.json` while the repository tracks it is a finding at the key: list it, or stop tracking it. Tracking is read through the history, and `rulebook/rules.json` is a build output only where the history says it is not tracked: with no git, or a history that cannot be read, it is treated as listed. With the key left out, both files are committed, as before the key.
- `hand_written_presets` lists the tools whose presets the owners write by hand. No plugin is asked to rank a value of a listed tool, and the conflicts listing does not end not ready for want of one; two values of it that differ as text are a conflict, at one target: the same key at two targets is two entries for a listed tool, and one for any other. A tool a rule binds that no installed plugin serves and the list does not name still ends it not ready, so the list is never the default. A listed tool no active or trial rule binds is a finding, and so is a listed tool an installed plugin serves.

## Example

The base fixture's identity, here with a base:

```yaml identity.schema.json
format: 3
name: fixture-base
version: 1.2.0
kind: base
licences:
  rules: CC-BY-4.0
  checker_code: Apache-2.0
  presets: MIT
language: en
docs_url: https://example.com/fixture-base/
explorer_url: https://example.org/fixture-base/explorer/
base:
  name: fixture-parent
  version: 0.9.0
  source: https://example.com/fixture-parent.git
  fingerprint: t2:ab78351089603a19341bd2b875a5f7348d516b1d60335727c5e54c1e62131640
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
