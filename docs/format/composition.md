---
type: spec
status: current
as-of: 2026-12-22
---

# Overlays and imports

A rulebook can build on another in two ways: it extends one parent, or it imports parts of others. Both are written in `rulebook.json`, under `extends` and `imports`, whose fields are on [identity](identity.md) and in [identity.schema.json](../../internal/host/assets/format/schema/v3/identity.schema.json). [The base fixture's identity](../../internal/host/assets/fixture/base/rulebook.json) does both: it extends `fixture-parent` at 0.9.0 and imports the part `ui` of `fixture-other` at 0.3.0, the rulebook whose identity is in [the other fixture](../../internal/host/assets/fixture/other/rulebook.json).

## The pins

- A parent's or an import's pin, in `rulebook.json`, names an `other_rulebook` and a `version`. Its `content_hash` is the hash of that release, which the schema does not require, and `source` says where to fetch it from.
- `gragas init` refuses a `kind` of `overlay` with no parent, version and content hash. The schema alone does not ask for them.
- A pinned release that was not fetched is named in a notice with what was not checked against it. One that does not match its pin is refused, and that is a finding.
- The fixture holds no release of `fixture-parent`, so the rules below that need the parent are not checked on it.

## What an overlay may do

- It defines no rule under an id or alias of the parent's.
- It adds no rule in a part the parent holds. A part is the first word of a rule id.
- It tightens a rule of the parent or of an import with a binding of its own that names it in `tightens` ([rules](rules.md)). [The Go errors file of the base fixture](../../internal/host/assets/fixture/base/language/go/rules/errors.jsonl) tightens `std.errors.1` this way.
- `tightens` names neither one of the rulebook's own rules nor an id that two of the parent and the imports both hold. Each is a finding.
- The tighter binding wins over the parent's at the same tool, target and key when its value or severity is stricter, its options are the same and nothing in it is looser. A trial rule's binding never wins over an active rule's, however strict. Where the tighter binding does not win, the two are in conflict until a decision settles it.
- The format has no field for a note or an example set beside a parent's rule. `exclusions.yaml` is not read ([exclusions](exclusions.md)).

## What an import takes

- `parts` names at least one part by slug. A part the imported release does not hold is a finding.
- The engine reads an imported release for these checks and for the checker code it carries. It does not copy an imported rule into the book it loads.
- An imported rule keeps the id its own rulebook gave it, so `tightens` names it by that id.
