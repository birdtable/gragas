---
type: spec
status: current
as-of: 2026-12-22
---

# Ids and aliases

A rule's id is its name for as long as the rulebook lasts. This page says how an id is made, kept and changed. The fields are on [rules](rules.md) and [structure](structure.md).

## The id

- A rule's `id` is three words, `part.concern.number`: the definition `id` of [common.schema.json](../../internal/host/assets/format/schema/v3/common.schema.json) holds the shape, and [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json) requires the field. [The Go errors file of the base fixture](../../internal/host/assets/fixture/base/language/go/rules/errors.yaml) writes `go.errors.1`.
- An id is used once. A second rule that writes it, as its `id` or among its `aliases`, is a finding.
- An id is frozen at birth: a rule keeps it when its text, its status or its file changes.

## Renumbering and renaming

- A renumbered rule writes its old id in `aliases`. [The Go errors file of the base fixture](../../internal/host/assets/fixture/base/language/go/rules/errors.yaml) gives `go.errors.1` an alias, the id it had before.
- A rule's `relations` and `replaced_by` may name a rule by its id or by an alias. One that names neither is a finding.
- A renamed layer, part or concern writes its old slug in `aliases`, and the ids of its rules do not change. [The base fixture's structure file](../../internal/host/assets/fixture/base/structure.yaml) does this for the layer `core`, the part `base` and the concern `errors`.
- No id or alias starts with `gragas`, and no part slug or part alias is it: [structure](structure.md) says why.

## Retiring

A rule is retired by its `status`, and may name the rule that replaces it in `replaced_by`. It stays in its file with its id. [The base fixture's naming file](../../internal/host/assets/fixture/base/core/base/rules/naming.yaml) holds a retired rule that names `base.naming.1`.

## The list of issued ids

A rulebook may keep `rulebook/ids.lock` beside its other files, one id a line, with a line that starts with `#` left out. Where the file is there, an id it lists that no rule holds as its id or an alias is a finding, and so is a rule whose id it lacks. `gragas rule new` adds the id it issues. No schema holds the file, and the fixture has none.
