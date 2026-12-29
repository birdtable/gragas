---
type: spec
status: current
as-of: 2026-12-28
---

# Attention inputs

Attention is what a maintainer has to look at. It is derived from the rulebook, never written in it, so no schema has an attention field. This page lists what it reads.

## What is built

Two things read the rulebook this way, and their rules differ.

### The number a release states

`attention-size` is how many rules have at least one of the items below, counting a rule once. Dates are compared with the release date and never with a clock.

| Item | Read from | Asked of |
|---|---|---|
| An unproven or blocked binding | the proof run and the conflicts between `bindings`, not a field | every rule |
| No source | the rule's `sources` | rules whose `status` is trial or active |
| No example pair | the rule's `pairs` | rules whose `status` is trial or active |
| No decision | a history entry's `decision` for the rule | rules whose `status` is trial or active |
| Review overdue | the rule's `review_by` is before the release date | every rule |
| Planned too long | the rule's `zero_by` is before the release date and its standing is planned | every rule |

The fields are in [rule.schema.json](../../internal/host/assets/format/schema/v3/rule.schema.json) and [history.schema.json](../../internal/host/assets/format/schema/v3/history.schema.json). [The Go errors file of the base fixture](../../internal/host/assets/fixture/base/language/go/rules/errors.jsonl) has sources, pairs and a `review_by`, and [the base fixture's history](../../internal/host/assets/fixture/base/history.jsonl) has entries that name a `decision`.

### The explorer's view

The explorer's attention view lists the items rule by rule, from a release's bundle. It compares dates with the reader's day, and lists no retired rule. Where it differs from the table above:

- It asks for a source, an example pair and a decision of every rule it lists, a proposed one too. A may needs a pair only once it has a binding, and a decision is asked only where `governance.decision_required` says so.
- A review is overdue for an active rule only.
- It also lists a trial past its window, one that has shipped in as many releases as `governance.trial_releases` and whose earliest trial entry in the history is at least 30 days old (where there is none, or one has a time that cannot be read or lies after the day, the releases alone decide), and a rule a linter now holds that the agent or review text of the last release still shows as not enforced.

## What is designed only

The override rate needs two batches of reports, which a bundle does not carry, so the view shows that kind as absent. The specification also gives a command for each mend, which the view does not offer.
