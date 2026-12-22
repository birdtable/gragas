---
type: spec
status: current
as-of: 2026-12-22
---

# Designed, not built

The specification describes two things that the format does not have yet. Neither has a schema in format 3, no fixture file holds one, and a rulebook cannot use either.

## Translations

The design is a translation of a rulebook's text per language, each with the hash of the text it translated. What is built is `language` in [identity.schema.json](../../internal/host/assets/format/schema/v3/identity.schema.json), the language the rulebook is written in; [the base fixture's identity](../../internal/host/assets/fixture/base/rulebook.yaml) says `en`. No build reads a translations folder: in a rulebook kept as tables it is a finding, and in one kept as YAML files it is passed over.

## Proposals

The design is a structured change that an overlay or a project carries to the rulebook it builds on. What is built is `governance.contribution` in [identity.schema.json](../../internal/host/assets/format/schema/v3/identity.schema.json), which says whether changes are open, proposals or closed; [the base fixture's identity](../../internal/host/assets/fixture/base/rulebook.yaml) says `proposals`. No command writes or reads a proposal, and a proposals folder in a rulebook is a finding.
