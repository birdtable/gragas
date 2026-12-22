---
type: reference
status: current
as-of: 2026-12-22
---

# Publishing pages and reading the documents

This page is for a person who puts the rules in front of others, on a docs site or in a program of their own.

## Write pages for a docs site

```text
gragas docs --profile docusaurus --out site/docs
gragas docs --profile markdown --out pages
```

In a project the pages are of the pinned release. In a rulebook they are of its own files, and each page is marked unreleased. The next export replaces the files the last one wrote, also ones edited by hand, and names them. Where the chosen profile leaves a field out, the export ends with findings until you accept that with `--accept-omissions`.

## Read what gragas writes

The documents gragas shares with other programs, such as a report or a plan, have a published shape, called the contract.

```text
gragas contract --help                       what the documents are
gragas contract fields rule                  what a rule holds, and since when
gragas contract validate bundle.json         check a document you have
gragas contract fixture --out fixture --apply    example documents to test against
```

The fixture goes into a folder that exists already. The check ends on findings where the schema refuses something, and not ready where the document is newer than this gragas.
