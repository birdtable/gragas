---
type: spec
status: current
as-of: 2026-12-04
---

# Rule maps: rulemap/<name>.json

A rulebook may declare what each of its rules becomes in another rulebook: a rule map, read in one direction, from this rulebook toward the one the file is named for (S28). A release publishes the map with the marks it can compute from the two rules' bindings, and takes the declared mark where it cannot compare them. The maps of two rulebooks toward each other are two maps and are never merged. The index of [the format](README.md) says how to read a table.

Schema: [rulemap.schema.json](../../internal/host/assets/format/schema/v3/rulemap.schema.json)

| Field | Required | Meaning |
|---|---|---|
| `format` | yes | The format version, always 3 here |
| `toward` | yes | The name of the mapped rulebook, a slug. The file is named for it: `rulemap/<toward>.json` |
| `rows` | yes | The declared rows, in the order written. May be empty |
| `rows[].left` | yes | The id of a rule of this rulebook |
| `rows[].arrived` | no | The id of the rule of the mapped rulebook that replaces it. Absent exactly when the mark is `none` |
| `rows[].mark` | yes | What the rule arrived at asks against the rule left: `same`, `tighter`, `weaker`, or `none` when nothing arrives |
| `rows[].reason` | yes | Why, in the author's words. Display only |

## Rules the fields come with

- A `.yaml` file beside it is not read, and the check says so.
- A file whose `toward` is not its name is a finding, and so is a rule left that two rows map.
- A row marked `none` names no rule arrived at, and a row with any other mark names one.
- A retired rule of this rulebook with `replaced_by` and no row gets one in the release, with the reason "replaced by".
- The declared mark is used only where the two rules' bindings cannot be compared; the release says which rows it took as declared.
- A row whose rule arrived at is retired in the mapped rulebook, or whose rule left is retired here with no `replaced_by`, is a finding of the release.

## Example

```json rulemap.schema.json
{
  "format": 3,
  "toward": "fixture-other",
  "rows": [
    {"left": "go.errors.1", "arrived": "go.errors.1", "mark": "weaker", "reason": "The arrival asks wrapcheck only; errorlint is not asked."},
    {"left": "go.errors.2", "arrived": "go.errors.2", "mark": "tighter", "reason": "The arrival has it active; here it is proposed."},
    {"left": "go.layout.1", "mark": "none", "reason": "The arrival has no layout rule."},
    {"left": "web.forms.1", "arrived": "ui.forms.1", "mark": "same", "reason": "The same check on the same key at the same severity."}
  ]
}
```
