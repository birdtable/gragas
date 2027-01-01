---
type: spec
status: current
as-of: 2026-12-30
---

# Rules: a concern file, a rule line and a part's guide

A rule is one sentence in the imperative with the reasons behind it, where it applies, what it cites, and the bindings that check it. A rule is written in one form: a line of a concern file. The index of [the format](README.md) says how to read a table.

## The concern file

A concern file is `<layer>/<part>/rules/<concern>.jsonl`. It holds the rules of one concern of one part, one rule a line, each line one JSON object. The layer, the part and the concern are words of small letters and digits, joined by hyphens. The file has no `format` field: its version is the rulebook's. An empty line is passed over.

A line is refused, with its file, its number and its rule, where it is not one JSON object, holds a key the table below does not name, holds a key twice or writes a key in another letter case. gragas writes a line's keys in the order of the table, at every level, and leaves out a key with nothing to hold.

## The guide

A part's guide is `<layer>/<part>/guide.md`, a Markdown file of prose. gragas keeps it whole and reads no rule from it. It has no `format` field and no version of its own: its version is the rulebook's.

## The rule

The keys of a rule line, each written as the path to it: `a.b` is the key `b` of the object `a`, and `a[].b` is the key `b` of each item of the list `a`. The Required column says **yes** where a rule line, or the item that holds the key, needs it.

Keys of a rule line:

| Key | Required | Meaning |
|---|---|---|
| `id` | yes | `part.concern.number`. Frozen at birth and never reused: a rule that goes away is retired with `replaced_by`, and the id stays ([ids](ids.md)). Never starts with `gragas`, the word the engine's own check ids start with, whatever the rule's status (see [structure](structure.md)) |
| `aliases` | no | The ids the rule had before it was renumbered ([ids](ids.md#a-new-id)) |
| `statement` | yes | One sentence in the imperative. It uses terms as [terms](terms.md) defines them |
| `strength` | at bindings | `must`, `should` or `may`. Left out of a rule with no binding, it reads as `should` |
| `status` | at bindings | `proposed`, `trial`, `active` or `retired`; left out of a rule with no binding, it reads as `proposed`. Typed by people. Standing is derived from the status, the bindings and their proof, and is never a key |
| `replaced_by` | no | The id of the rule that replaced this one, on a retired rule |
| `review_by` | no | A date, `yyyy-mm-dd`. An active rule carries one |
| `zero_by` | no | A date by which a binding is to hold the rule. A `must` or `should` still planned after it is a finding |
| `origin` | at bindings | `authored`, `imported` or `migrated`. Left out of a rule with no binding, it reads as `authored` |
| `files` | no | The path patterns of the files the rule is about, or `repository` alone for the repository as a whole. Left out: not said. Where a linter reads an ending only where named, naming it here has that linter read the project's files of that ending, and nothing else here changes where the rule applies; it does narrow the changed files a review asks the rule of |
| `replaces` | no | In a project's own folder, the rule of the rulebook this one switches off, once this one is active. In a rulebook it has no effect, and `gragas validate` says so |
| `replaces.rule` | yes | That rule's id |
| `replaces.reason` | yes | Why it is switched off |
| `scopes` | no | The scope the rule applies in, by its id in the table `scopes`: a list of one. A rule applies only in its own part, the first word of its id. With no scope it applies wherever that part is. A rule's scope excludes no tag |
| `tags` | no | The tags the rule is filed under |
| `reasoning` | no | Why the rule exists |
| `reasoning.definition` | no | What the rule means |
| `reasoning.pros` | no | The reasons for it |
| `reasoning.cons` | no | The costs of it |
| `reasoning.decision` | no | The slug of the decision that settles the rule, in [decisions](decisions.md) |
| `sources` | no | What the rule cites. A rule leaves proposed only with at least one |
| `sources[].ref` | yes | A slug in [sources](sources.md) |
| `sources[].where` | no | The place inside the source |
| `sources[].says` | no | What the source says there, at most 40 words |
| `sources[].backs` | yes | What the source backs: `statement` or `check` |
| `relations` | no | How the rule stands to other rules: an object with any of `relates`, `conflicts`, `depends` and `covers`, each a list of rule ids |
| `exemptions` | no | The scopes the rule does not apply in |
| `exemptions[].scope` | yes | The id of the scope. It names no part |
| `exemptions[].reason` | yes | Why, as prose a reader acts on |
| `pairs` | no | The example pairs of the rule |
| `pairs[].number` | yes | The pair's folder, `pairs/<rule id>/<number>/`, from 1 |
| `pairs[].target` | yes | The target type the pair is written in |
| `bindings` | no | The checks that hold the rule, one per tool entry: no two have one tool, target and entry |
| `bindings[].tool` | yes | The tool's slug, a row of the table `tools` |
| `bindings[].target` | yes | The target type the tool is run on |
| `bindings[].entry` | yes | The tool's entry. At rung 6 it is the review question |
| `bindings[].value` | no | The entry's value. At rung 6, when the question applies. Any JSON value |
| `bindings[].severity` | yes | `error`, `warning`, `info` or `off`. `off` switches the tool's entry off: the binding holds nothing, so it never counts toward the rule's standing, and a rule whose only bindings are off stays planned. It ranks below `info`, so a move to `off` loosens, and two rules that bind one entry at `error` and at `off` conflict |
| `bindings[].rung` | yes | A whole number from 0 to 6: 0 an upstream preset, 1 a configured built-in, 2 a pattern, 3 an own plugin or analyzer, 4 a fact held by a policy tool, 5 a test or kit, 6 a review |
| `bindings[].run_point` | yes | When it runs: `edit`, `commit`, `push`, `land`, `review`, `release` or `deploy` |
| `bindings[].pair` | no | The number of the pair that proves the binding, one of `pairs` |
| `bindings[].pair_path` | no | The path the pair stands at in the fixture it is run in |
| `bindings[].reason` | at `off` | Why the entry is switched off, one line. Required at severity `off` and refused at any other. The audit finds the entry on against a binding at `off`, and holds it absent or off |
| `bindings[].misses` | no | What of the rule the entry does not check. Refused at severity `off` |
| `bindings[].no_tool` | no | On a review binding, why no tool can judge the rule, one line. Refused at any other rung, and on a rule with a tool's check that is not off |
| `bindings[].fills` | no | Which of the entry's options a project's places fill: the place's id by the option's path. A field of a list's item that a place which exempts would fill is left out while the project has not named the place, and the item stays with its other keys. So such a place never fills the field that names the item: the item left without it is one the tool refuses, or one that forbids more. An excluded place is written `!<place>`. For depguard's `files`, which matches the file's absolute path, it is `!<place>|base-path`: each `folder/**` of the place becomes `!${base-path}/<project's folder>/folder/**`, which is that one folder, counted from the repository's root. It is golangci-lint's own form, and takes a built file that counts its paths from that root. `|files` goes on no excluded place, since `**/folder/**` also meets the same path deeper in the project, and above it where a checkout's own path holds the folder |
| `bindings[].shown_by` | no | What shows that a project has what this entry is about, while its place is not named: a list of marks, each an object with one of `path`, a pattern of the project's files, and `dependency`, the name of a dependency in a manifest. `gragas init` says which mark it sees |
| `bindings[].options` | no | An object of the entry's options |
| `bindings[].remedy` | no | The tool's fixer, named and never run |
| `bindings[].tightens` | no | In a project's own rule, the id of the followed rule this binding tightens. A rulebook's own binding with it is a finding |
| `bindings[].checker` | no | The name of a row of `checkers.jsonl` whose check the binding's entry comes from: a row of the rulebook's own, or one a release copied from its base ([checkers](checkers.md)) |
| `bindings[].owner` | no | The rule gives what the entry bans to one place. A ban that states none holds in every file. A rulebook on a base adds none to a base's rule and changes none. An object: `what`, required, says in words what the place is; `place` is `file` (when left out) or `folder`; `per` is `repository`, the only value yet. A project names the place in `.gragas/owners.json`; `check` lists what is given to it and says where that is new or changed since the merge base, and a new or changed folder is a finding until the base has it |
| `from` | no | The rulebook the rule was written in, in a release made on a base ([on a base](composition.md)). `release` writes it, `upgrade` and `check` decide by it whether a project's line still names the same rule ([ids](ids.md#a-new-id)), and a rulebook on a base is refused an own line that has it |
| `level` | no | `report`, `warn` or `error`: how loud a rulebook on a base made the rule by its `level` line. `release` writes it, and a rulebook on a base is refused an own line that has it |

Authoring guidance, which no command holds: S24 asks for a statement that is one sentence in the imperative, within the rulebook's `budgets.statement_words`, that uses defined terms as defined, and that names no tool, organisation or project except through the rulebook's own terms and no "we". The prose lint that holds this is designed.

A binding at `off` came into format 3 with no new format version: no release of gragas had been cut, so no rulebook written to an earlier format 3 can meet an engine that reads it.

## The rule as gragas holds it

gragas holds a rule it has read in the shape of [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json), which the field reference names its fields by. No file is written in this shape: a rulebook's rules are the lines above, and a line that holds a key of this table and not of that one is refused.

Schema: [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `aliases` | no | The ids the rule had before it was renumbered, a list in the rule's line. [Ids](ids.md#a-new-id) says how |
| `bindings` | no | The checks that hold the rule |
| `bindings[].checker` | no | The row of `checkers.jsonl` the entry comes from |
| `bindings[].fills` | no | Which of the entry's values a project's places fill |
| `bindings[].key` | yes | The tool's entry, which a line writes as `entry`. At rung 6 the review question |
| `bindings[].misses` | no | What of the rule the entry does not check |
| `bindings[].no_tool` | no | Why no tool can judge the rule, on a review binding |
| `bindings[].options` | no | The entry's options |
| `bindings[].owner` | no | The one place the rule gives what the entry bans to |
| `bindings[].owner.per` | no | `repository` |
| `bindings[].owner.place` | no | `file` or `folder` |
| `bindings[].owner.what` | yes | What the place is |
| `bindings[].pair` | no | The pair that proves the binding |
| `bindings[].pair_path` | no | The path the pair stands at in its fixture |
| `bindings[].reason` | no | Why the entry is off |
| `bindings[].remedy` | no | The tool's fixer |
| `bindings[].run_point` | yes | When it runs |
| `bindings[].rung` | yes | 0 to 6 |
| `bindings[].severity` | yes | `error`, `warning`, `info` or `off` |
| `bindings[].shown_by` | no | What shows that a project has what the entry is about |
| `bindings[].shown_by[].dependency` | no | A dependency's name |
| `bindings[].shown_by[].path` | no | A path pattern |
| `bindings[].target` | yes | The target type the tool is run on |
| `bindings[].tightens` | no | The followed rule a project's own binding tightens |
| `bindings[].tool` | yes | The tool's slug |
| `bindings[].value` | no | The entry's value |
| `exemptions` | no | The scopes the rule does not apply in |
| `exemptions[].kinds` | no | The kinds of the scope a line names as `scope` |
| `exemptions[].paths` | no | The paths of that scope |
| `exemptions[].reason` | yes | Why |
| `files` | no | The files the rule is about |
| `id` | yes | `part.concern.number` |
| `origin` | at bindings | `authored`, `imported` or `migrated` |
| `owner` | no | Who answers for the rule. No line holds it |
| `pairs` | no | The example pairs |
| `pairs[].number` | yes | The pair's folder, from 1 |
| `pairs[].target` | yes | The target type the pair is written in |
| `reasoning` | no | Why the rule exists |
| `reasoning.cons` | no | The costs of it |
| `reasoning.decision` | no | The decision that settles the rule |
| `reasoning.definition` | no | What the rule means |
| `reasoning.pros` | no | The reasons for it |
| `relations` | no | How the rule stands to other rules |
| `relations.conflicts` | no | Rule ids |
| `relations.covers` | no | Rule ids |
| `relations.depends` | no | Rule ids |
| `relations.relates` | no | Rule ids |
| `replaced_by` | no | The rule that replaced this one |
| `replaces` | no | The rule of the rulebook an own rule of a project switches off |
| `replaces.reason` | yes | Why |
| `replaces.rule` | yes | Its id |
| `review_by` | no | A date |
| `scope` | no | Where the rule applies, which a line gives by the scope ids of `scopes` |
| `scope.kinds` | no | The kinds of that scope |
| `scope.parts` | no | The parts of that scope |
| `scope.paths` | no | The paths of that scope |
| `sources` | no | What the rule cites |
| `sources[].backs` | yes | `rule`, `threshold` or `check`. A line's `statement` is `rule` here |
| `sources[].ref` | yes | A slug in [sources](sources.md) |
| `sources[].says` | no | What the source says there |
| `sources[].where` | no | The place inside the source |
| `statement` | yes | The rule in one sentence |
| `status` | at bindings | `proposed`, `trial`, `active` or `retired` |
| `strength` | at bindings | `must`, `should` or `may` |
| `zero_by` | no | A date |

## Target types

A `target` is one of `source`, `config`, `migration`, `container`, `workflow`, `iac`, `api-spec`, `prose`, `commit`, `telemetry-registry`, `dependency` or `package`.

## Example pairs

A pair is the folder `pairs/<rule id>/<number>/` with one `good.<ext>` and one `bad.<ext>`, each at most 1 MiB, which a proof run places at the binding's `pair_path`. Beside `bad.<ext>` may lie further bad examples, `bad-2.<ext>`, `bad-3.<ext>` and on, numbered without a gap, with the same extension and 16 bad examples at most. The tool runs once for each, and each has to draw the binding's finding by itself.

A side may instead be a folder, named `good` or `bad`, for an entry that needs more than one file to fire: such a folder is the project's root: each of its files is placed at its own path, and `pair_path`, a file or a folder, says where the finding has to be, so one at another file does not count. A file whose name begins with a dot is taken, `.git` in any case and at any depth is not. Both sides are of one kind, and a folder `good` never stands beside `good.<ext>`. A folder holds at most 64 files and 1 MiB. A link, a path that leaves the folder, and a file that would stand where the run writes a config of its own are each refused by name. A plugin that says `pair_trees` runs such a pair, and gragas itself judges one whose binding a recorded run shows; for any other, `gragas prove` says so and leaves it unrun.

Each side of a pair for a recorded run (the tool `gragas`, an entry that begins with `record-`) is a small project: `.gragas/runs/<name>/` with its `run.json` and its outputs, the files the record cites at their own paths, and `.gragas/checks.json` where the judge measures against something, with a row for the pair's rule. `pair_path` is the record, `.gragas/runs/<name>/record.jsonl`. `run.json` leaves `tree` out: an example that names one is refused, and `gragas check` refuses a run without one, so an example never counts as a project's run. `gragas prove` starts no program for such a pair and judges it as `check` judges a run, except for what a committed example cannot know: the record's commit is held to nothing, and git is not asked, so no file counts as changed. Every run in the folder has to be judged. One that is refused or not checked, a fault in another run than the one `pair_path` names, or a side with no run, leaves the pair not run, and `prove` says why.

A pair that proves a secret scanner needs a bad example holding a token the scanner flags, and the same scanner then flags that file in the repository. An example holds such a token as parts: `@@plant:PART|PART|...@@` is placed as its parts joined, and the joined token exists only in the copy a run places, never in the repository. A part is one or more printable ASCII characters other than `|` and `@`. A marker that does not parse, with no closing `@@`, an empty part, or a part that holds another character, is a finding and leaves the pair out of the proof. The pair's digest, and so its proof cell, are of the file as committed. Write each part so that no rule of the scanner matches it alone; a text with no marker is placed as it is.

## What a rule needs to leave proposed (S24)

A rule line needs only `id` and `statement`, and with a binding `strength`, `status` and `origin` too. Where a rule with no binding leaves those three out, it reads as `should`, `proposed` and `authored`: a draft. The rest is what S24 asks of a promotion, not of the line's shape. No command promotes a rule yet. A promotion is to refuse a rule that lacks a field and to name every one that is missing, and the list says what it asks for:

- Every rule needs at least one source before it leaves proposed. The owner's own recorded decision counts as a source of kind `own-decision`.
- A `must` or `should` becomes trial or active only with a source, a decision and an example pair. A `may` becomes active with a source and a decision, and needs a pair once it is bound. Without them the promotion is refused and the rule stays where it was.
- One exception: a grandfathered import enters active with its pair on the attention list.
- A `must` or `should` enters as trial. A trial lasts at least one release. Its window is past once as many releases as `governance.trial_releases` have shipped it and it is not shown to be younger than 30 days. A rule past its window is promoted or retired; it is promoted on a decision, as any other.
- Every active rule carries a `review_by` date.

## Standing and marks

Standing is never written. It is derived from `status`, the bindings and their proof: `proposed` and `retired` mirror the status, and `enforced`, `reviewed`, `planned` and `advisory` come from the effective bindings; a binding of an active must is effective at rung 0 to 5 only at severity `error`. Four marks sit beside a standing and never replace it: trial, blocked, unproven and warns. S32 gives the whole table; the fixture's [README](../../internal/host/assets/fixture/README.md) lists the input of each.

## Examples

Two concern files of the base fixture, whole. A scope, a table of its own and the tools the bindings name stand in the fixture's other tables.

`internal/host/assets/fixture/base/language/go/rules/layout.jsonl`:

```text
{"id":"go.layout.1","statement":"Keep the program under cmd and everything else under internal.","strength":"must","status":"active","review_by":"2027-03-01","origin":"authored","tags":["go","go.layout"],"sources":[{"ref":"house-call","backs":"statement"}],"pairs":[{"number":1,"target":"prose"}],"bindings":[{"tool":"review","target":"prose","entry":"layout-reviewed","value":"a person looks","severity":"warning","rung":6,"run_point":"review","pair":1,"pair_path":"README.md"}]}
{"id":"go.layout.2","statement":"Put every package in one folder of its own.","strength":"must","status":"active","review_by":"2027-03-01","origin":"authored","tags":["go","go.layout"],"bindings":[{"tool":"golangci-lint","target":"config","entry":"wrapcheck","value":false,"severity":"error","rung":2,"run_point":"push"},{"tool":"golangci-lint","target":"dependency","entry":"depguard","value":{"list-mode":"lax"},"severity":"warning","rung":4,"run_point":"deploy"}]}
{"id":"go.layout.3","statement":"Keep a container image to one program.","strength":"should","status":"active","review_by":"2027-03-01","origin":"authored","tags":["go","go.layout"],"bindings":[{"tool":"container-lint","target":"container","entry":"one-process","severity":"info","rung":5,"run_point":"release"}]}
```

`internal/host/assets/fixture/base/language/web/rules/forms.jsonl`:

```text
{"id":"web.forms.1","statement":"Give every form field a label.","strength":"must","status":"active","review_by":"2027-03-01","origin":"authored","tags":["web","web.forms"],"sources":[{"ref":"house-call","backs":"statement"}],"pairs":[{"number":1,"target":"source"}],"bindings":[{"tool":"stylelint","target":"source","entry":"field-label","value":true,"severity":"error","rung":2,"run_point":"commit","pair":1,"pair_path":"src/form.html"}]}
{"id":"web.forms.2","statement":"Say what a field is for in its label.","strength":"should","status":"active","review_by":"2027-03-01","origin":"authored","tags":["web","web.forms"]}
{"id":"web.forms.3","statement":"Show an error beside the field it is about.","strength":"should","status":"active","review_by":"2027-03-01","origin":"imported","tags":["web","web.forms"]}
```
