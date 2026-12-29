---
type: spec
status: current
as-of: 2026-12-23
---

# Ids

A rule's id is its name for as long as the rulebook lasts. This page says how an id is made and kept. The fields are on [rules](rules.md) and [structure](structure.md).

## The id

- A rule's `id` is three words, `part.concern.number`: the definition `id` of [defs.schema.json](../../internal/host/assets/format/schema/v3/defs.schema.json) holds the shape, and [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json) requires the field. [The Go errors file of the base fixture](../../internal/host/assets/fixture/base/language/go/rules/errors.jsonl) writes `go.errors.1`.
- An id is used once. A second rule that writes it is a finding.
- An id is frozen at birth and never changes: a rule keeps it when its text, its status or its file changes. A rule that needs another id is retired with `replaced_by`, and the new rule stands beside it.
- A rule's `relations` and `replaced_by` name a rule by its id. One that names none is a finding.
- No id starts with `gragas`, and no part slug is it: [structure](structure.md) says why.

## Retiring

A rule is retired by its `status`, and may name the rule that replaces it in `replaced_by`. It stays in its file with its id. [The base fixture's naming file](../../internal/host/assets/fixture/base/core/base/rules/naming.jsonl) holds a retired rule that names `base.naming.1`. A waiver of a retired rule is not carried to the rule that replaces it: an upgrade closes it and names the replacing id.

## The list of issued ids

A rulebook may keep `rulebook/ids.lock` beside its other files, one id a line, with a line that starts with `#` left out. Where the file is there, an id it lists that no rule holds is a finding, and so is a rule whose id it lacks. `gragas rule new` adds the id it issues. No schema holds the file, and the fixture has none.
