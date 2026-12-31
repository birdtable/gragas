---
type: spec
status: current
as-of: 2026-12-30
---

# The rulebook format, version 3

This is the format spec of S25: the files of a rulebook, written in prose beside the schemas that hold them and the fixture rulebook that exercises them. A second implementation needs this folder, the schemas and the fixture, and nothing of the engine's code. Where the engine does something the prose and the fixture do not say, that is a gap in this spec and is added here.

The files of a rulebook are listed in [section 7.1 of the architecture](../architecture.md#71-a-rulebooks-files-the-format-spec). This folder has one page per file kind, and each page keeps one section per schema.

## What the spec covers

| Part of the format | Where |
|---|---|
| The v3 schemas of identity, structure, terms, sources, decisions, exclusions, history and rule maps | `internal/host/assets/format/schema/v3/` |
| The fixture rulebooks, the conformance suite | `internal/host/assets/fixture/` |
| The rule map toward another rulebook, `rulemap/<name>.json` | [rule maps](rulemap.md) |
| These pages and the checks that hold them to the schemas | this folder |
No page describes the `adapters/` and `profiles/` overrides, the preset, checker, proof and release folders, `.gragas/state.json` or a `migrate` command.

## The form

A rulebook is held as tables: `rulebook.json`, and one JSON Lines file for each other table. `gragas init` writes it so. A folder whose rulebook is a `rulebook.yaml` is refused by name. Beside the tables, `rulebook.yaml`, `structure.yaml`, `terms.yaml`, `sources.yaml`, `decisions.yaml`, `exclusions.yaml`, the YAML rule files and the folders of translations, proposals and bindings are read by nothing: a rulebook that holds one gets a finding.

The pages below describe what a rulebook says, each under the name of the file gragas reads it from, but for exclusions, which no build reads. Their field tables are those of the schemas, and the files gragas reads name some fields otherwise.

## The pages

| Page | File kind |
|---|---|
| [identity](identity.md) | `rulebook.json`: name, version, kind, licences, language, extends, imports, owners, governance, the tested set, budgets |
| [structure](structure.md) | `dimensions.jsonl`, `tags.jsonl`, `tag_relations.jsonl`, `tag_matchers.jsonl`: layers, parts, concerns, kinds |
| [rules](rules.md) | `<concern>.jsonl`: a concern file of a part, a rule's line, and the part's guide |
| [terms](terms.md) | `terms.jsonl`: the words a rulebook defines once, and how a statement uses them |
| [sources](sources.md) | `sources.jsonl`: what the rules cite |
| [decisions](decisions.md) | `decisions.jsonl`: what was decided and why |
| [exclusions](exclusions.md) | `exclusions.yaml`: the parent rules an overlay drops |
| [history](history.md) | `history.jsonl`: the append-only history |
| [checkers](checkers.md) | the table `checkers.jsonl`: the declaration of an artifact of checker code, by name and publisher |
| [rule maps](rulemap.md) | `rulemap/<name>.json`: what each rule becomes in another rulebook, read in one direction |
| [ids](ids.md) | how a rule's id is made and kept |
| [overlays and imports](composition.md) | how a rulebook builds on another, and what is checked |
| [attention inputs](attention.md) | what the list of rules that need a maintainer is read from |
| [designed, not built](designed.md) | translations and proposals |

## How a page reads

Every YAML file opens with `format: 3`; a table and a guide have no such field. A page of a YAML form gives, for each schema it covers, the line `Schema:` with a link to the schema file, then one table. The table has a row for every field the schema declares and for no other. A field is written as the path to it: `a.b` is the field `b` of the object `a`, and `a[].b` is the field `b` of each item of the list `a`. The Required column says **yes** when the schema requires the field in its object, and says when an absent field means something. A field that a page does not name is not in the format, and a file that carries one is refused: every object of every schema is closed.

The table of [rules](rules.md) is of the keys of a rule line, which no schema holds: a test of the engine holds it to the keys gragas reads, and the examples of that page are files of the fixture. Each page ends its sections with an example. An example is a whole document that its schema accepts, taken from the fixture rulebook `fixture-base` or `fixture-other` (every name in the fixture is a stand-in). A fence marked `text` is not a document. The checks that hold this folder are in `internal/repo/docs/format_docs_test.go`: every schema field has a row, every row names a field, the Required column agrees with the schema, and every fenced example is accepted by the schema it names.

## Shapes the schemas share

These shapes appear in many files, and a page uses them by name.

| Shape | What it is |
|---|---|
| slug | lowercase letters and digits in words joined by a hyphen, such as `go-errors` |
| part | lowercase letters only, the first word of a rule id |
| id | `part.concern.number`: a part, a concern slug and a number from 1, frozen at birth and never reused |
| text | a string of at least one character |
| date | `yyyy-mm-dd` |
| timestamp | UTC to the second, `yyyy-mm-ddThh:mm:ssZ` |
| semver | `major.minor.patch`, three numbers with no leading zero |
| digest | `sha256:` and 64 lowercase hexadecimal characters |
| language | a language tag such as `en` or `fr` |
| url | an `https://` address with no space |

## Versions

The format has its own version, apart from the engine's. The engine reads format 3 (S25); a file that names a newer version stops the reader, and the message names both.

| Version | Shape | State |
|---|---|---|
| 2 | One repository holds one rulebook as it was first written: `rulebook/parts.yaml` for layers and parts, a rules file per part, `sources.yaml` and `tools.yaml` beside it, `rulebook/ids.lock` for the ids ever issued, and generated files (`rulebook/rules.json`, the part READMEs) committed with their source. A rule had a strength of Hard, Answered, Lens, Record, Review or Session, a status that could be `later`, and checks with a class and a tier. See [the record of the move to v2](v2.md) | read by no build of gragas: the old tooling that read it is gone, and the owner's rulebook is format 3 in its own repository |
| 3 | One folder per rulebook with a file per kind, each opening `format: 3`: identity, structure, terms, a rules file per concern, sources, decisions, exclusions and a history. Translations are [designed only](designed.md). Strength is must, should or may; status is proposed, trial, active or retired, and standing is derived and never written; a rule's checks are bindings with a tool, a key and a rung; ids are frozen and a rule that needs another id is retired with `replaced_by`; history is append-only and chained by digest | this spec |

What moves between them, by file:

| v2 | v3 | Note |
|---|---|---|
| `rulebook/parts.yaml` | `structure.yaml` | layers, parts and concerns, with aliases for what was renamed; product kinds become kinds |
| a rules file of a part | `<layer>/<part>/rules/<concern>.jsonl` | one concern per file, one rule a line; a part's guide is prose and no rule is read from it |
| `sources.yaml` | `sources.yaml` | source kinds are renamed to the seven of [sources](sources.md); a locator is one text |
| `rulebook/ids.lock` | the ids in the rules | an id is frozen at birth and never reused; a rulebook that still has the file keeps it: `rule new` adds to it and `validate` holds it to the rules |
| a tool's `checks` | a rule's `bindings` | a binding names its tool, target, key, severity, rung and run point |
| none | `terms.yaml`, `decisions.yaml`, `exclusions.yaml`, `history.jsonl` | new in v3 |

The table says what moves from format 2 to format 3 and is not an algorithm. No command makes the move: the files are moved by hand.

The table names the YAML files, and `gragas init` writes tables, each one a file of its own name that ends in .jsonl. In that form `structure.yaml` is the tables `dimensions`, `tags` and `tag_relations`; a rules file stays a file a concern, and gragas reads its lines into the tables `rules`, `rule_reasoning`, `rule_sources`, `rule_relations`, `rule_scopes`, `rule_tags`, `exemptions`, `example_pairs` and `bindings`, beside `scopes`, `scope_tags` and `tools`, which are files of their own; and `sources.yaml`, `terms.yaml` and `decisions.yaml` are the tables of the same names.

## Tag matchers

The `tag_matchers` table says how a tag is given to a file or a package: by a `path`, a `file_present`, a `dependency` or a `declared` name. Some of them also show `init` and `check` that a project has a tag:

- A `file_present` or a `dependency` matcher is a sign of its tag, in every dimension the rulebook declares.
- A `path` matcher is a sign for a tag of `part` or `kind` alone. In another dimension a tag whose matchers are all paths is a set of files, which a rule's scope reads as globs and no pin declares.
- A `declared` matcher is no sign.

`init` names a tag its signs show, and ticks only parts. `check` says each one that the pin neither declares nor implies, with the line that adds it.

## The conformance suite

The fixture rulebooks under `internal/host/assets/fixture/` are the suite; its [README](../../internal/host/assets/fixture/README.md) lists what each folder exercises. The base fixture uses every field of the rulebook files, four statuses, and both source forms. A second implementation reads each fixture root as a rulebook and agrees with the schemas on every file.

`gragas contract fixture --out <dir> --apply` writes the suite with the schemas its cases name into a folder that exists, so a second implementation needs no checkout of the engine. The list of cases is cases.json in the folder it writes named fixture.

The files a project holds, such as `.gragas/pin.json`, with its lines of `skip`, `level` and `change`, are no part of the rulebook format: [section 16 of the spec](../spec.md#16-entities-and-formats) describes them.

## Changing the format

A change to the format arrives as a proposal under the [template](../process/proposal-template.md): motivation, change, compatibility, migration.
