# The contract

The contract is the data gragas emits: JSON documents described by one set of JSON Schemas per major version. It has its own version, major.minor, which each document names in `contract`. The [field reference](field-reference.md) lists every field, and the [fixture documents](fixture/) show them.

## Compatibility promise

The words of the [spec](../docs/spec.md), section 9:

> The contract has its own semantic version. A minor adds fields and enum values with defaults. Before a major removes or changes a meaning, both shapes are emitted for two minors. Consumers may pin; the engine and the explorer read their own major only, and a document of another major is not ready; a validator checks any document of the current major.

One exception, in 2.6: a SARIF document names its contract version in `properties.contract`, because SARIF 2.1.0 has no such member at the top, so a document holding one is no valid SARIF; writing it in both places would keep that fault for two versions, and a new major would shut out every other document. It is an exception for this one member and no new rule.

## Schemas

Each schema of a release is at

`https://raw.githubusercontent.com/birdtable/gragas/<tag>/internal/host/assets/contract/schema/v<major>/<name>.schema.json`

where `<tag>` is the release's tag, `<major>` the contract's major version, and `<name>` `document-<document>`, `entity-<entity>` or `common`.

## Changelog

| Version | Change | What a consumer does |
|---|---|---|
| 3.0 | A rulebook is written and released as a folder of `rulebook.json`, tables and rule files at `<layer>/<part>/rules/<concern>.jsonl`, a rule a line, and a release states `contract` 3. The documents keep the fields of 2.6, and the trials document is gone. | Update gragas to 0.7.0 or later, and release a rulebook again with it: a gragas of contract 3 does not read a release or a document of contract 2, and an earlier gragas answers that it is not ready to read one of 3.0. Set the rulebook's `min_engine` to 0.7.0 or later. |
| 2.6 | A rule's `layout` binding and a project's `.gragas/layout.json` give file sets, which `gragas check` holds. The report of `check` lists each set it judged in `file_sets`, with the rule, the glob and how many folders it matched. A binding of a bundle may hold `owner`, the one place the rule gives a banned thing to: `what` and, where the rulebook says them, `place` (a file or a folder) and `per`; the `bindings` table has a column of that name. A SARIF document names its contract in `properties.contract`, where it had a `contract` member at the top that SARIF 2.1.0 does not allow. Each file's `uri` in it is a URI reference, percent-encoded, where it was the bare path. A document of 2.5 and before is still read. | Read `properties.contract` in a SARIF document, and the top `contract` in one of 2.5 and before. Decode a file's `uri` in a SARIF document of 2.6 before you use it as a path. A gragas of an earlier contract answers that it is not ready to read a 2.6 bundle: before releasing a rulebook with a gragas of contract 2.6, set the rulebook's `min_engine` to that gragas's version. |
| 2.5 | A harness plugin is a kind of plugin: the documents of `plugin` name its folder, index and, where it has them, its file pattern and hook. `gragas init` and `upgrade` write a harness's agent files, and `.gragas/lock.json`, then of format 2, lists them. | A gragas of an earlier contract answers that it is not ready to read a 2.5 bundle: before releasing a rulebook with a gragas of contract 2.5, set the rulebook's `min_engine` to that gragas's version. |
| 2.4 | An entry of the plugin protocol may say where it does not hold, `except`, and a read step may ask for the names of tracked files alone, `names`; a manifest asks for these with the features `entry-except` and `read-names`. `check` has a finding of the kind `not-judged` and lists an exception that matched nothing under `unmatched`. | A gragas of an earlier contract refuses a plugin that needs either feature, and answers that it is not ready to read a 2.4 bundle: before releasing a rulebook with a gragas of contract 2.4, set the rulebook's `min_engine` to that gragas's version. |
| 2.3 | The document of `prove` has a new member, `unsaid`: the plugins whose pairs ran and that do not say which files their tool read. | A gragas of an earlier contract answers that it is not ready to read a 2.3 bundle: before releasing a rulebook with a gragas of contract 2.3, set the rulebook's `min_engine` to that gragas's version. |
| 2.2 | A side of an example pair may be a folder of files, `good/` and `bad/`, run by a plugin whose manifest says `pair_trees`; a waive comment may hold `{rule}`. A preset's read-back takes up to 1,024 defaults, and a script program's `manifest` may name a scoped npm package. | A gragas of an earlier contract answers that it is not ready to read a 2.2 bundle, and reads no rulebook that holds a folder pair: set the rulebook's `min_engine` to the version of the gragas that releases it. |
| 2.1 | The bundle has room for the rulebook's `settings` and `docs_profile`, a binding for `no_pair` and `pair_path_bad`, the report for `project_checks` and a rendering that is `missing`, a preset for `path`, an upstream set for `tool_version`, and the trials document is defined. | Nothing to read what was written as 2.0: every new field may be left out. Set `min_engine` to 0.3.0 or later before the next release. |
| 2.0 | The bundle and the report carry `format` at the top level, no longer under `versions`. A reader reads its own major only. This major came without the two minors of both shapes that the promise above names. Adds the rendering manifest document of the docs export. | Read `format` at the top level. Read documents of major 2 only, and write an older one again with this engine. |
| 1.5 | A report's `per_rule` `observation` gains `as-set` and `excluded`. | Read a value you do not know as not observed and ignore it, never as held. |
| 1.4 | A proof cell carries `reached_level`. | Nothing: a cell written before has no reached level. |
| 1.3 | A rule carries `pros` and `cons`, its pairs the text of `good` and `bad`; a history entry carries `status`, an adapter used `waiver_syntax`, a rulebook `successor`. | Nothing: the new fields have defaults. |
| 1.2 | A rule carries `reasoning_decision`. | Nothing: the new field has a default. |
| 1.1 | Changelog entries carry `bump` and `date`, a release its `bump`, a rule `trial_shipped`, and the rendering manifest each rule's standing. | Nothing: the new fields have defaults. |
| 1.0 | The first contract. | Nothing. |
