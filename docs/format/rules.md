---
type: spec
status: current
as-of: 2026-11-09
---

# Rules: a concern file, a rule and a guide's block

A rule is one sentence in the imperative with the reasons behind it, where it applies, what it cites, and the bindings that check it. A rule is written in one of two forms, and both are the same rule: as an item of a concern file in YAML, or inside a fenced block of a part's guide in Markdown. The index of [the format](README.md) says how to read a table.

## The concern file

A concern file is `<layer>/<part>/rules/<concern>.yaml`. It holds the rules of one concern of one part.

Schema: [rules.schema.json](../../internal/host/assets/format/schema/v3/rules.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `format` | yes | The format version, always 3 here |
| `part` | yes | The part's slug, equal to the part's folder |
| `concern` | yes | The concern's slug, equal to the file's name |
| `rules` | yes | The rules of the concern, each as the next table gives it. May be empty |

## The guide

A part's guide is a Markdown file of prose. The engine reads only the fenced blocks whose info string is `gragas` and leaves every other byte of the guide alone, so a guide keeps its prose, its links and its order. A block holds the YAML of one or more rules under the anchor of the section it sits in. The guide has no `format` field and no version of its own: its version is the rulebook's.

Schema: [block.schema.json](../../internal/host/assets/format/schema/v3/block.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `anchor` | yes | The section's anchor, written once in the guide. It may change without a rule's id changing |
| `rules` | yes | The rules of the section, at least one, each as the next table gives it |

## The rule

The same table holds a rule in a concern file and a rule in a block.

Schema: [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | `part.concern.number`. Frozen at birth and never reused: a rule that moves or goes away is retired with `replaced_by`, and the id stays. Never starts with `gragas`, the word the engine's own check ids start with, whatever the rule's status (see [structure](structure.md)) |
| `aliases` | no | Ids the rule had before it was renumbered |
| `statement` | yes | One sentence in the imperative. It uses terms as [terms](terms.md) defines them |
| `strength` | yes | `must`, `should` or `may` |
| `status` | yes | `proposed`, `trial`, `active` or `retired`. Typed by people. Standing is derived from the status, the bindings and their proof, and is never a field |
| `scope` | no | Where the rule applies. It applies only in its own part, the first word of its id. With no scope it applies wherever that part is. Within a scope, a field given holds for one of its values (one of its parts, one of its kinds, one of its paths), every field given must hold, and an absent field holds |
| `scope.parts` | no | The part slugs the rule applies to |
| `scope.paths` | no | Slash-separated globs from the repository's root. They judge files, never a package: a glob holds for a file when it matches the file's path or its folder's, so `**/*_test.go` holds for each test file and `gen/**` for each file under `gen`. A rule scoped by paths alone applies to a package in the files the globs match, and is never out of scope for it |
| `scope.kinds` | no | Kind slugs of the rulebook's structure |
| `exemptions` | no | Exceptions to the scope, each by path or kind, each with a reason |
| `exemptions[].paths` | no | Slash-separated globs from the repository's root. An exemption by paths lifts the rule from the files they match, not from the package that holds them |
| `exemptions[].kinds` | no | Kind slugs of the rulebook's structure |
| `exemptions[].reason` | yes | Prose a reader acts on. An exemption names `paths`, `kinds` or both |
| `reasoning` | no | Why the rule exists, at least one of its four parts |
| `reasoning.definition` | no | What the rule means |
| `reasoning.pros` | no | The reasons for it, at least one |
| `reasoning.cons` | no | The costs of it, at least one |
| `reasoning.decision` | no | The slug of the decision that settles the rule, in [decisions](decisions.md) |
| `pairs` | no | The example pairs of the rule |
| `pairs[].number` | yes | The pair's folder, `pairs/<rule id>/<number>/`, from 1 |
| `pairs[].target` | yes | The target type the pair is written in |
| `owner` | no | Who answers for the rule |
| `review_by` | no | A date. An active rule carries one |
| `zero_by` | no | A date, optional, for a planned rule |
| `relations` | no | How the rule stands to other rules, at least one of the four |
| `relations.relates` | no | Ids of related rules |
| `relations.conflicts` | no | Ids of rules it conflicts with |
| `relations.depends` | no | Ids of rules it depends on |
| `relations.covers` | no | Ids of rules it covers |
| `origin` | yes | `authored`, `imported` or `migrated` |
| `sources` | no | What the rule cites. A rule leaves proposed only with at least one |
| `sources[].ref` | yes | A slug in [sources](sources.md) |
| `sources[].where` | no | The place inside the source |
| `sources[].says` | no | What the source says there, at most 40 words |
| `sources[].backs` | yes | What the source backs: `rule`, `threshold` or `check` |
| `bindings` | no | The checks that hold the rule, one per tool entry |
| `bindings[].tool` | yes | The tool's slug |
| `bindings[].target` | yes | The target type the tool is run on |
| `bindings[].key` | yes | The tool's entry. At rung 6 it is the review question |
| `bindings[].value` | no | The entry's value. At rung 6, when the question applies. It is any YAML value |
| `bindings[].options` | no | A mapping of the entry's options |
| `bindings[].severity` | yes | `error`, `warning`, `info` or `off`. `off` switches the tool's entry off: the binding holds nothing, so it never counts toward the rule's standing, and a rule whose only bindings are off stays planned. It ranks below `info`, so a move to `off` loosens, and two rules that bind one entry at `error` and at `off` conflict |
| `bindings[].reason` | at `off` | Why the entry is switched off, required at `off` and refused at any other severity. The audit finds the entry on against a binding at `off`, and holds it absent or off |
| `bindings[].rung` | yes | A whole number from 0 to 6: 0 an upstream preset, 1 a configured built-in, 2 a pattern, 3 an own plugin or analyzer, 4 a fact held by a policy tool, 5 a test or kit, 6 a review |
| `bindings[].run_point` | yes | When it runs: `edit`, `commit`, `push`, `land`, `review`, `release` or `deploy` |
| `bindings[].remedy` | no | The tool's fixer, named and never run |
| `bindings[].misses` | no | What of the rule the entry does not check. Refused at severity `off` |
| `bindings[].fills` | no | Which of the entry's values a project's places fill |
| `bindings[].shown_by` | no | What shows that a project has what this entry is about, while its place is not named: a list of marks, each with one of the two fields below. `gragas init` says which mark it sees |
| `bindings[].shown_by[].path` | no | A pattern of the project's files |
| `bindings[].shown_by[].dependency` | no | The name of a dependency in a manifest |
| `bindings[].pair` | no | The number of the pair that proves the binding |
| `bindings[].pair_path` | no | The path the pair stands at in the fixture it is run in |
| `bindings[].tightens` | no | In an overlay or an importer, the id of the parent's or imported rule this binding tightens |
| `bindings[].checker` | no | The name of the rulebook's checker-code declaration, `checkers/<name>/`, the binding's entry comes from: the rulebook's own plugin or analyzer, or an import's that the rulebook declares ([checkers](checkers.md)) |
| `bindings[].owner` | no | The rule itself gives what the entry bans to one place. A ban that states none holds in every file. An importer or an overlay adds none and changes none. A project names the place in `.gragas/owners.json`; `check` lists what is given to it and says where that is new or changed since the merge base, and a new or changed folder is a finding until the base has it |
| `bindings[].owner.what` | yes, with `owner` | What the place is, in words |
| `bindings[].owner.place` | no | `file` (when left out) or `folder`: what the place may be |
| `bindings[].owner.per` | no | `repository`, the only value yet: one place in the repository |
| `replaced_by` | no | The id of the rule that replaced this one, on a retired rule |

Authoring guidance, not held by the schema (a statement is a text of at least one character): S24 asks for a statement that is one sentence in the imperative, within the rulebook's `budgets.statement_words`, that uses defined terms as defined, and that names no tool, organisation or project except through the rulebook's own terms and no "we". The prose lint that holds this is designed.

A binding at `off` came into format 3 with no new format version: no release of gragas had been cut, so no rulebook written to an earlier format 3 can meet an engine that reads it.

## Target types

A `target` is one of `source`, `config`, `migration`, `container`, `workflow`, `iac`, `api-spec`, `prose`, `commit`, `telemetry-registry`, `dependency` or `package`.

## Example pairs

A pair is the folder `pairs/<rule id>/<number>/` with one `good.<ext>` and one `bad.<ext>`, each at most 1 MiB, which a proof run places at the binding's `pair_path`. Beside `bad.<ext>` may lie further bad examples, `bad-2.<ext>`, `bad-3.<ext>` and on, numbered without a gap, with the same extension and 16 bad examples at most. The tool runs once for each, and each has to draw the binding's finding by itself.

A side may instead be a folder, named `good` or `bad`, for an entry that needs more than one file to fire: such a folder is the project's root: each of its files is placed at its own path, and `pair_path`, a file or a folder, says where the finding has to be, so one at another file does not count. A file whose name begins with a dot is taken, `.git` in any case and at any depth is not. Both sides are of one kind, and a folder `good` never stands beside `good.<ext>`. A folder holds at most 64 files and 1 MiB. A link, a path that leaves the folder, and a file that would stand where the run writes a config of its own are each refused by name. A plugin that says `pair_trees` runs such a pair, and gragas itself judges one whose binding a recorded run shows; for any other, `gragas prove` says so and leaves it unrun.

Each side of a pair for a recorded run (the tool `gragas`, an entry that begins with `record-`) is a small project: `.gragas/runs/<name>/` with its `run.json` and its outputs, the files the record cites at their own paths, and `.gragas/checks.json` where the judge measures against something, with a row for the pair's rule. `pair_path` is the record, `.gragas/runs/<name>/record.jsonl`. `run.json` leaves `tree` out: an example that names one is refused, and `gragas check` refuses a run without one, so an example never counts as a project's run. `gragas prove` starts no program for such a pair and judges it as `check` judges a run, except for what a committed example cannot know: the record's commit is held to nothing, and git is not asked, so no file counts as changed. Every run in the folder has to be judged. One that is refused or not checked, a fault in another run than the one `pair_path` names, or a side with no run, leaves the pair not run, and `prove` says why.

A pair that proves a secret scanner needs a bad example holding a token the scanner flags, and the same scanner then flags that file in the repository. An example holds such a token as parts: `@@plant:PART|PART|...@@` is placed as its parts joined, and the joined token exists only in the copy a run places, never in the repository. A part is one or more printable ASCII characters other than `|` and `@`. A marker that does not parse, with no closing `@@`, an empty part, or a part that holds another character, is a finding and leaves the pair out of the proof. The pair's digest, and so its proof cell, are of the file as committed. Write each part so that no rule of the scanner matches it alone; a text with no marker is placed as it is.

## What a rule needs to leave proposed (S24)

The schema takes a rule with only `id`, `statement`, `strength`, `status` and `origin`. The rest is what S24 asks of a promotion, not of the file's shape. No command promotes a rule yet. A promotion is to refuse a rule that lacks a field and to name every one that is missing, and the list says what it asks for:

- Every rule needs at least one source before it leaves proposed. The owner's own recorded decision counts as a source of kind `own-decision`.
- A `must` or `should` becomes trial or active only with a source, a decision and an example pair. A `may` becomes active with a source and a decision, and needs a pair once it is bound. Without them the promotion is refused and the rule stays where it was.
- One exception: a grandfathered import enters active with its pair on the attention list.
- A `must` or `should` enters as trial. A trial lasts at least one release. Its window is past once as many releases as `governance.trial_releases` have shipped it and it is not shown to be younger than 30 days. A rule past its window is promoted or retired; it is promoted on a decision, as any other.
- Every active rule carries a `review_by` date.

## Standing and marks

Standing is never written. It is derived from `status`, the bindings and their proof: `proposed` and `retired` mirror the status, and `enforced`, `reviewed`, `planned` and `advisory` come from the effective bindings; a binding of an active must is effective at rung 0 to 5 only at severity `error`. Four marks sit beside a standing and never replace it: trial, blocked, unproven and warns. S32 gives the whole table; the fixture's [README](../../internal/host/assets/fixture/README.md) lists the input of each.

## Examples

A concern file of the base fixture, with a rule of each kind of binding:

```yaml rules.schema.json
format: 3
part: go
concern: layout
rules:
  - id: go.layout.1
    statement: Keep the program under cmd and everything else under internal.
    strength: must
    status: active
    owner: alex
    review_by: "2027-03-01"
    origin: authored
    sources:
      - {ref: house-call, backs: rule}
    bindings:
      - tool: review
        target: prose
        key: layout-reviewed
        value: "a person looks"
        severity: warning
        rung: 6
        run_point: review
        pair: 1
        pair_path: README.md
    pairs:
      - {number: 1, target: prose}
  - id: go.layout.2
    statement: Put every package in one folder of its own.
    strength: must
    status: active
    owner: alex
    review_by: "2027-03-01"
    origin: authored
    bindings:
      - tool: golangci-lint
        target: config
        key: wrapcheck
        value: false
        severity: error
        rung: 2
        run_point: push
      - tool: golangci-lint
        target: dependency
        key: depguard
        value: {list-mode: lax}
        severity: warning
        rung: 4
        run_point: deploy
  - id: go.layout.3
    statement: Keep a container image to one program.
    strength: should
    status: active
    owner: alex
    review_by: "2027-03-01"
    origin: authored
    bindings:
      - tool: container-lint
        target: container
        key: one-process
        severity: info
        rung: 5
        run_point: release
```

The block of a guide, the YAML inside its `gragas` fence:

```yaml block.schema.json
anchor: forms
rules:
  - id: web.forms.1
    statement: Give every form field a label.
    strength: must
    status: active
    owner: alex
    review_by: "2027-03-01"
    origin: authored
    sources:
      - {ref: house-call, backs: rule}
    bindings:
      - tool: stylelint
        target: source
        key: field-label
        value: true
        severity: error
        rung: 2
        run_point: commit
        pair: 1
        pair_path: src/form.html
    pairs:
      - {number: 1, target: source}
  - id: web.forms.2
    statement: Say what a field is for in its label.
    strength: should
    status: active
    owner: alex
    review_by: "2027-03-01"
    origin: authored
```
