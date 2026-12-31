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
- An id is frozen at birth: a rule keeps it when its text, its status or its file changes. There is one exception, [a new id](#a-new-id) for the same rule. Where another rule takes a rule's place, it is retired with `replaced_by`, and the new rule stands beside it.
- A rule's `relations` and `replaced_by` name a rule by its id. One that names none is a finding.
- No id starts with `gragas`, and no part slug is it: [structure](structure.md) says why.

## A new id

A rule whose id has to change, and which stays the same rule, gets the new one in `id` and keeps the old one in `aliases`, a list in its line. A maintainer writes both by hand, and puts the new id in each place of the rulebook that names the rule; `gragas validate` names every place left. A project's lines that name the old id still hold after `gragas upgrade`, whose plan says that the rule is re-keyed. A skip comment in code is not rewritten: the plan names it by file and line. In a project where git tracks nothing, and there is no commit yet or `HEAD` lists no file of the project, the comments are not read, and the plan says so.

Two rules of two releases are one rule where both were born in the same rulebook (`from`) and have one id, or the newer release has the older one's id among the rule's old ids; or where they have one id and everything else they say is the same. `upgrade` refuses, by name, each line or record of a project that would then stand for another rule, by an old id or a current one. `switch` follows no old id: it refuses a line that names a rule of its target by one. Take the line out and write it again for the rule meant. `check` finds a line that names a rule by an old id alone after the pin and lock were moved by hand.

`release` holds itself to the release before. It refuses an id, current or old, that stood there on another rule, and an old id dropped from a rule that is still there; an old id goes when its rule goes. A rule that goes to another layer keeps its content for one release and changes in the next.

`validate` and `release` refuse an old id that is any rule's `id`, a retired one's too, and an old id on two rules. Where the rulebook keeps `rulebook/ids.lock`, an old id it lacks is refused too. The first word of an old id is free, so a whole part can be renamed.

## Retiring

A rule is retired by its `status`, and may name the rule that replaces it in `replaced_by`. It stays in its file with its id. [The base fixture's naming file](../../internal/host/assets/fixture/base/core/base/rules/naming.jsonl) holds a retired rule that names `base.naming.1`. A waiver of a retired rule is not carried to the rule that replaces it: an upgrade closes it and names the replacing id.

## The list of issued ids

A rulebook may keep `rulebook/ids.lock` beside its other files, one id a line, with a line that starts with `#` left out. Where the file is there, an id it lists that no rule holds, as its id or an old one, is a finding, and so is a rule whose id or old id it lacks. `gragas rule new` adds the id it issues. No schema holds the file, and the fixture has none.
