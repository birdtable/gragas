# The contract's field reference, v3

The fields of contract 3, written from the schemas under `internal/host/assets/contract/schema/v3/` by `gragas-generate`. A field is derived, with its rule, or authored, or nothing writes it yet. The explorer's own list of the fields it reads, [fields.json](../explorer/contract/fields.json), is a worked example of a consumer. Edit the schemas and run `task gen`; a hand edit is lost.

## document-bundle

Holds: [entity-binding](#entity-binding), [entity-changelog-entry](#entity-changelog-entry), [entity-checker-code](#entity-checker-code), [entity-decision](#entity-decision), [entity-exclusion](#entity-exclusion), [entity-finding](#entity-finding), [entity-health](#entity-health), [entity-history-entry](#entity-history-entry), [entity-preset](#entity-preset), [entity-proof-result](#entity-proof-result), [entity-release](#entity-release), [entity-rendering-manifest](#entity-rendering-manifest), [entity-rule](#entity-rule), [entity-rule-map](#entity-rule-map), [entity-rulebook](#entity-rulebook), [entity-source](#entity-source), [entity-structure](#entity-structure), [entity-term](#entity-term), [entity-tested-set](#entity-tested-set).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapters_used | array | 1.0 | `[]` | the plugins that serve the tools, one per tool ([shown](fixture/bundle.json)) |
| adapters_used[].adapter_version | text | 1.0 | required | the plugin's version ([shown](fixture/bundle.json)) |
| adapters_used[].tool | text | 1.0 | required | the tool the plugin serves ([shown](fixture/bundle.json)) |
| adapters_used[].waiver_syntax |  | 1.3 | `null` | nothing writes this yet: how the tool writes a suppression that names a waiver |
| bindings | array | 1.0 | required | every binding of every rule, in the order of the rules' ids and of each rule's bindings: `entity-binding` ([shown](fixture/bundle.json)) |
| changelog | array | 1.0 | required | the entries of this release's changelog: `entity-changelog-entry`; empty for a bundle from a working tree ([shown](fixture/bundle.json)) |
| checker_code | array | 1.0 | `[]` | each checker code artifact by digest, a parent's or an import's by reference: `entity-checker-code` ([shown](fixture/bundle.json)) |
| conflicts | array | 1.0 | `[]` | the findings of the open entry conflicts, each of kind `conflict` ([shown](fixture/bundle.json)) |
| contract | contract | 1.0 | required | the version of the contract the bundle is written in ([shown](fixture/bundle.json)) |
| coverage | object | 1.0 | `{}` | both directions, counted from the bindings of the rules that are neither proposed nor retired: see the two lists ([shown](fixture/bundle.json)) |
| coverage.bindings_to_rules | array | 1.0 | `[]` | each entry a rule explains, as `tool/key`, once, sorted ([shown](fixture/bundle.json)) |
| coverage.rules_to_bindings | array | 1.0 | `[]` | the ids of the rules a binding explains an entry for, sorted ([shown](fixture/bundle.json)) |
| decisions | array | 1.0 | required | the rulebook's decisions, in the order it lists them: `entity-decision` ([shown](fixture/bundle.json)) |
| exclusions | array | 1.0 | `[]` | the exclusions of the rulebook, as recorded: `entity-exclusion` ([shown](fixture/bundle.json)) |
| format | integer | 2.0 | required | the format version the rulebook's identity declares ([shown](fixture/bundle.json)) |
| health | entity-health | 1.0 | required | the release's seven health numbers: `entity-health`, computed by the engine at the release and never edited (S29) ([shown](fixture/bundle.json)) |
| history | array | 1.0 | required | every step of the history file: `entity-history-entry` ([shown](fixture/bundle.json)) |
| identity | entity-rulebook | 1.0 | required | the rulebook's identity: `entity-rulebook` ([shown](fixture/bundle.json)) |
| presets | array | 1.0 | `[]` | the presets generated for the release, one per tool: `entity-preset` ([shown](fixture/bundle.json)) |
| proof_grid | array | 1.0 | `[]` | one cell per binding and tool version of the proof grid: `entity-proof-result` ([shown](fixture/bundle.json)) |
| release | entity-release | 1.0 | required | this release: `entity-release` ([shown](fixture/bundle.json)) |
| released | boolean | 1.0 | required | true for the bundle of a release, false for one built from a working tree ([shown](fixture/bundle.json)) |
| rendering_manifest | array | 1.0 | `[]` | always empty: the engine renders nothing that a release ships ([shown](fixture/bundle.json)) |
| rule_map | array | 1.0 | `[]` | the rule maps the release publishes toward other rulebooks: `entity-rule-map` ([shown](fixture/bundle.json)) |
| rules | array | 1.0 | required | every rule, in the order of the ids, so a rule moved between files does not move: `entity-rule` ([shown](fixture/bundle.json)) |
| sources | array | 1.0 | required | the rulebook's sources, in the order it lists them: `entity-source` ([shown](fixture/bundle.json)) |
| structure | entity-structure | 1.0 | required | from the structure file, or from the tags where the rulebook's tables hold them; each part with its layer and its concerns, numbered in order ([shown](fixture/bundle.json)) |
| terms | array | 1.0 | required | the rulebook's terms, in the order it lists them: `entity-term` ([shown](fixture/bundle.json)) |
| tested_set | entity-tested-set | 1.0 | required | the tested set the rulebook's identity holds, which the release fixes from the proposal of `prove`: `entity-tested-set` ([shown](fixture/bundle.json)) |
| versions | versions | 1.0 | required | the contract's version and the version of the engine that built the bundle ([shown](fixture/bundle.json)) |

## document-changelog

Holds: [entity-changelog-entry](#entity-changelog-entry), [entity-checker-code](#entity-checker-code).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | the version of the contract the document is written in ([shown](fixture/changelog.json)) |
| releases | array | 1.0 | required | one item per release, newest first ([shown](fixture/changelog.json)) |
| releases[].bump |  | 1.1 | `null` | the bump of that release, as `entity-release` `bump` says; a first release has none ([shown](fixture/changelog.json)) |
| releases[].checker_code | array | 2.1 | `[]` | the checker code that release shipped |
| releases[].date | date | 1.0 | required | the release's date ([shown](fixture/changelog.json)) |
| releases[].entries | array | 1.0 | required | the entries of that release, rules first, then presets, then checker code: `entity-changelog-entry` ([shown](fixture/changelog.json)) |
| releases[].on_trial | array | 2.1 | `[]` | the rules that release shipped on trial ([shown](fixture/changelog.json)) |
| releases[].release_note | textOrEmpty | 1.0 | `""` | the release's note ([shown](fixture/changelog.json)) |
| releases[].version | semver | 1.0 | required | the release's version, as `entity-release` `version` says ([shown](fixture/changelog.json)) |
| rulebook | slug | 1.0 | required | the rulebook's slug ([shown](fixture/changelog.json)) |

## document-grid

Holds: [entity-proof-result](#entity-proof-result), [entity-tested-set](#entity-tested-set).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| cells | array | 1.0 | required | the proof grid's cells in the order given: `entity-proof-result` ([shown](fixture/grid.json)) |
| contract | contract | 1.0 | required | the version of the contract the grid is written in ([shown](fixture/grid.json)) |
| tested_set |  | 1.0 | `null` | the tool versions the grid was proven on, where it names them: `entity-tested-set` ([shown](fixture/grid.json)) |

## document-plan

Holds: [entity-plan](#entity-plan).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | nothing writes this yet: the version of the contract the document is written in |
| plan | entity-plan | 1.0 | required | nothing writes this yet: the plan the document holds: `entity-plan` |

## document-proposal

Holds: [entity-proposal](#entity-proposal).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | nothing writes this yet: the version of the contract the document is written in |
| proposal | entity-proposal | 1.0 | required | nothing writes this yet: the proposal the document holds: `entity-proposal` |

## document-rendering-manifest

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| accepted | array | 2.0 | required | the earlier entries, and the one a yes to omitted fields adds; an entry no line of the history records is taken out then ([shown](fixture/rendering-manifest.json)) |
| accepted[].fields | array | 2.0 | required | the omitted fields the yes accepted, sorted ([shown](fixture/rendering-manifest.json)) |
| accepted[].set | digest | 2.0 | required | the digest of that set of fields ([shown](fixture/rendering-manifest.json)) |
| accepted[].when | timestamp | 2.0 | required | the time of the accepting run, in UTC ([shown](fixture/rendering-manifest.json)) |
| accepted[].who | text | 2.0 | required | who the yes is recorded under ([shown](fixture/rendering-manifest.json)) |
| contract | contract | 2.0 | required | the version of the contract the manifest is written in ([shown](fixture/rendering-manifest.json)) |
| profile | slug | 2.0 | required | the docs profile the export ran with; a folder holding pages of another profile is refused ([shown](fixture/rendering-manifest.json)) |
| renderings | array | 2.0 | required | one entry per page of the export, by path ([shown](fixture/rendering-manifest.json)) |
| renderings[].anchors | array | 2.0 | `[]` | the anchors of the page's headings, read from its bytes; none for the rows file and the navigation file ([shown](fixture/rendering-manifest.json)) |
| renderings[].attribution | array | 2.0 | required | one entry on every page ([shown](fixture/rendering-manifest.json)) |
| renderings[].attribution[].kind | enum | 2.0 | required | `rules`, the one kind the export writes ([shown](fixture/rendering-manifest.json)) |
| renderings[].attribution[].licence | text | 2.0 | required | the rulebook's licence ([shown](fixture/rendering-manifest.json)) |
| renderings[].attribution[].text | text | 2.0 | required | the credits of the sources of the rules whose words the page shows (a guide adds its own source's, and a replaced rule keeps its own on its page and in the rows file), or the rulebook's name where there are none or the page shows no rule's words ([shown](fixture/rendering-manifest.json)) |
| renderings[].language | language | 2.0 | required | the language of the export ([shown](fixture/rendering-manifest.json)) |
| renderings[].omitted | array | 2.0 | required | the fields the profile left out, on every rule's page but a replaced rule's, and in the rows file; empty on every other page ([shown](fixture/rendering-manifest.json)) |
| renderings[].path | path | 2.0 | required | the page's path inside the folder ([shown](fixture/rendering-manifest.json)) |
| renderings[].rules | array | 2.0 | required | the rules whose words the page shows, and also: on a term page those that use the term, and a replaced rule on its own page and in the rows file; a decision's or a source's page and the navigation file only name or link rules and list none ([shown](fixture/rendering-manifest.json)) |
| renderings[].rules[].rule | id | 2.0 | required | the rule's id ([shown](fixture/rendering-manifest.json)) |
| renderings[].rules[].standing | standing | 2.0 | required | the rule's standing when the page was made ([shown](fixture/rendering-manifest.json)) |
| renderings[].source_hash | digest | 2.0 | required | the digest of what the file was made from: its rows, or for the navigation file and the rows file their own bytes ([shown](fixture/rendering-manifest.json)) |
| renderings[].written_hash | digest | 2.0 | required | the digest of the page's bytes ([shown](fixture/rendering-manifest.json)) |

## document-report

Holds: [entity-baseline](#entity-baseline), [entity-release](#entity-release), [entity-waiver](#entity-waiver).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| baselines | array | 1.0 | `[]` | nothing writes this yet: the counts the project still owes: `entity-baseline` |
| contract | contract | 1.0 | required | nothing writes this yet: the version of the contract the report is written in |
| drift | array | 1.0 | `[]` | nothing writes this yet: differences between the project's config and the release |
| drift[].entry | text | 1.0 | required | nothing writes this yet: the tool entry that differs |
| drift[].kind | enum | 1.0 | required | nothing writes this yet: how it differs |
| format | integer | 2.0 | required | nothing writes this yet: the format version of the rulebook the project runs |
| last_change |  | 1.0 | `null` | nothing writes this yet: the project's last upgrade or switch |
| lock_digest | digest | 1.0 | required | nothing writes this yet: the digest of the project's lock |
| mismatches | array | 1.0 | `[]` | nothing writes this yet: versions that differ from the tested set |
| mismatches[].expected | text | 1.0 | required | nothing writes this yet: the version the release names |
| mismatches[].found | text | 1.0 | required | nothing writes this yet: the version found |
| mismatches[].what | enum | 1.0 | required | nothing writes this yet: what differs: a tool, preset, adapter or the engine |
| pin | object | 1.0 | required | nothing writes this yet: the release the project pins |
| pin.rulebook | text | 1.0 | required | nothing writes this yet: the pinned rulebook |
| pin.version | semver | 1.0 | required | nothing writes this yet: the pinned version |
| project_checks | array | 2.1 | `[]` | nothing writes this yet: the project's own checks of rules, as .gragas/checks.json names them |
| project_checks[].command | text | 2.1 | required | nothing writes this yet: the command that runs the check |
| project_checks[].file | path | 2.1 | required | nothing writes this yet: the file that runs the command, relative to the repository |
| project_checks[].name | textOrEmpty | 2.1 | `""` | nothing writes this yet: the script, task or hook in the file, empty for a hook script |
| project_checks[].rule | id | 2.1 | required | nothing writes this yet: the rule the check holds |
| project_checks[].state | enum | 2.1 | required | nothing writes this yet: `wired`, `missing`, `outside` for a rule whose part is not in play, or `no-effect` for one a tool holds already |
| project_checks[].why | textOrEmpty | 2.1 | `""` | nothing writes this yet: why the check is not wired, only at state `missing` |
| release | entity-release | 1.0 | required | nothing writes this yet: the digest of the release's content |
| renderings | array | 1.0 | `[]` | nothing writes this yet: exported files that are stale or edited |
| renderings[].path | path | 1.0 | required | nothing writes this yet: the file's path |
| renderings[].state | enum | 1.0 | required | nothing writes this yet: stale or edited |
| run_time | timestamp | 1.0 | required | nothing writes this yet: when the run was made |
| sections | array | 1.0 | required | nothing writes this yet: one part of the report per manifest |
| sections[].manifest | digest | 1.0 | required | nothing writes this yet: the manifest the section is about |
| sections[].name | textOrEmpty | 1.0 | `""` | nothing writes this yet: the section's name |
| sections[].per_rule | array | 1.0 | required | nothing writes this yet: how each rule stands in the project |
| sections[].per_rule[].bindings | array | 1.0 | `[]` | nothing writes this yet: the bindings that hold the rule in the project |
| sections[].per_rule[].marks | array | 1.0 | `[]` | nothing writes this yet: the marks beside that standing |
| sections[].per_rule[].observation | enum | 1.0 | `"held"` | nothing writes this yet: how the project's config stands for the rule |
| sections[].per_rule[].provenance | object | 1.0 | `{}` | nothing writes this yet: where the rule's value in the project comes from |
| sections[].per_rule[].provenance.decision |  | 1.0 | `null` | nothing writes this yet: the decision behind it |
| sections[].per_rule[].provenance.layer |  | 1.0 | `null` | nothing writes this yet: the layer that set it |
| sections[].per_rule[].provenance.switch |  | 1.0 | `null` | nothing writes this yet: the switch that set it |
| sections[].per_rule[].rule | id | 1.0 | required | nothing writes this yet: the rule's id |
| sections[].per_rule[].standing | standing | 1.0 | required | nothing writes this yet: the rule's standing in the project |
| trust | object | 1.0 | required | nothing writes this yet: what was verified of the release |
| trust.digests_matched | boolean | 1.0 | required | nothing writes this yet: whether its files match their digests |
| trust.release_state | enum | 1.0 | required | nothing writes this yet: current, withdrawn or archived |
| trust.signature | enum | 1.0 | required | nothing writes this yet: whether its signature was verified or accepted unsigned |
| versions | versions | 1.0 | required | nothing writes this yet: the versions of the contract and the engine |
| waivers | array | 1.0 | `[]` | nothing writes this yet: the project's waivers: `entity-waiver` |
| wiring | array | 1.0 | `[]` | nothing writes this yet: whether the run points call gragas |
| wiring[].line | text | 1.0 | required | nothing writes this yet: the line looked for |
| wiring[].present | boolean | 1.0 | required | nothing writes this yet: whether it is there |

## document-sarif

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| $schema |  | 1.0 | `null` | nothing writes this yet: the address of the SARIF schema |
| contract |  | 1.0 | `null` | the version of the contract a document of 2.5 and before is written in |
| properties | object | 2.6 | `{}` | the document's own property bag ([shown](fixture/sarif.json)) |
| properties.contract |  | 2.6 | `null` | the version of the contract the document is written in ([shown](fixture/sarif.json)) |
| runs | array | 1.0 | required | one run of one tool per document ([shown](fixture/sarif.json)) |
| runs[].results | array | 1.0 | required | one result per finding or notice, in the order given ([shown](fixture/sarif.json)) |
| runs[].results[].level | enum | 1.0 | `"error"` | `note` for a notice; a finding writes none ([shown](fixture/sarif.json)) |
| runs[].results[].locations | array | 1.0 | `[]` | where it is, none for a result about no file ([shown](fixture/sarif.json)) |
| runs[].results[].locations[].physicalLocation | object | 1.0 | required | the file and line ([shown](fixture/sarif.json)) |
| runs[].results[].locations[].physicalLocation.artifactLocation | object | 1.0 | required | the file ([shown](fixture/sarif.json)) |
| runs[].results[].locations[].physicalLocation.artifactLocation.uri | path | 1.0 | required | its path as a URI reference: relative, with forward slashes, percent-encoded ([shown](fixture/sarif.json)) |
| runs[].results[].locations[].physicalLocation.region | object | 1.0 | `{}` | the line, none where there is none ([shown](fixture/sarif.json)) |
| runs[].results[].locations[].physicalLocation.region.startLine |  | 1.0 | `null` | the line's number ([shown](fixture/sarif.json)) |
| runs[].results[].message | object | 1.0 | required | the result's message ([shown](fixture/sarif.json)) |
| runs[].results[].message.text | text | 1.0 | required | what is wrong ([shown](fixture/sarif.json)) |
| runs[].results[].properties | object | 1.0 | `{}` | gragas's own properties, written for a result with a fix and for a notice ([shown](fixture/sarif.json)) |
| runs[].results[].properties.gragas | object | 1.0 | `{}` | as `properties` ([shown](fixture/sarif.json)) |
| runs[].results[].properties.gragas.fix | textOrEmpty | 1.0 | `""` | the fix, empty where none is offered ([shown](fixture/sarif.json)) |
| runs[].results[].properties.gragas.notice | boolean | 1.0 | `false` | true for a notice, which never changes the closing word ([shown](fixture/sarif.json)) |
| runs[].results[].properties.gragas.standing |  | 1.0 | `null` | nothing writes this yet: the standing of the rule a result is about |
| runs[].results[].ruleId | id | 1.0 | required | the check that says it, one of the driver's ([shown](fixture/sarif.json)) |
| runs[].tool | object | 1.0 | required | the tool of the run ([shown](fixture/sarif.json)) |
| runs[].tool.driver | object | 1.0 | required | the tool's driver ([shown](fixture/sarif.json)) |
| runs[].tool.driver.name | text | 1.0 | required | the tool's name ([shown](fixture/sarif.json)) |
| runs[].tool.driver.rules | array | 1.0 | `[]` | the checks the results may name ([shown](fixture/sarif.json)) |
| runs[].tool.driver.rules[].id | id | 1.0 | required | the check's id, of the form part.concern.n, named once ([shown](fixture/sarif.json)) |
| runs[].tool.driver.rules[].shortDescription |  | 1.0 | `null` | the sentence shown beside the check ([shown](fixture/sarif.json)) |
| runs[].tool.driver.version |  | 1.0 | `null` | its version, written only when it is a semantic version ([shown](fixture/sarif.json)) |
| version |  | 1.0 | required | the SARIF version the engine writes ([shown](fixture/sarif.json)) |

## entity-baseline

Held by: [document-report](#document-report).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| age_days | integer | 1.0 | `0` | nothing writes this yet: the days since the baseline was taken |
| count | integer | 1.0 | required | nothing writes this yet: the findings still allowed |
| owner | text | 1.0 | required | nothing writes this yet: who is to bring the count down |
| rule | id | 1.0 | required | nothing writes this yet: the rule it counts against |
| slug | slug | 1.0 | required | nothing writes this yet: the baseline's id |
| tool | text | 1.0 | required | nothing writes this yet: the tool that counts |
| zero_by | date | 1.0 | required | nothing writes this yet: the date the count is to reach zero |

## entity-binding

Holds: [entity-proof-result](#entity-proof-result). Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| checker |  | 1.0 | `null` | authored: the rulebook's checker code the entry comes from |
| key | text | 1.0 | required | authored: the tool's setting the binding sets; at rung 6 the review question |
| no_pair |  | 2.1 | `null` | nothing writes this yet: why the binding has no pair to prove it, in words |
| options | object | 1.0 | `{}` | authored: further settings of the entry |
| owner |  | 2.6 | `null` | authored: the one place the rule gives what the entry bans to |
| pair |  | 1.0 | `null` | authored: the number of the example pair that proves it |
| pair_path | pathOrEmpty | 1.0 | `""` | authored: where the pair stands in the fixture it is run in |
| pair_path_bad | pathOrEmpty | 2.1 | `""` | nothing writes this yet: the path the bad side of the pair stands at, where it is not `pair_path` |
| proof |  | 1.0 | `null` | the proof grid's result for this binding, found by what decides it, not by its place; none when the grid has no cell for it ([shown](fixture/bundle.json)) |
| reason |  | 1.0 | `null` | authored: why the entry is switched off |
| remedy | textOrEmpty | 1.0 | `""` | authored: what to do about a finding |
| rule | id | 1.0 | required | the id of the rule the binding stands on ([shown](fixture/bundle.json)) |
| run_point | runPoint | 1.0 | required | authored: when it runs |
| rung | rung | 1.0 | required | authored: how strong the enforcement is, 0 to 6 |
| severity | bindingSeverity | 1.0 | required | authored: how the tool reports it |
| target_type | targetType | 1.0 | required | authored: the type of file the binding is for |
| tightens |  | 1.0 | `null` | authored: the parent's or imported rule this binding tightens |
| tool | text | 1.0 | required | authored: the tool that holds the rule |
| value |  | 1.0 | `null` | authored: the value it gives that setting |

## entity-changelog-entry

Held by: [document-bundle](#document-bundle), [document-changelog](#document-changelog).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| bump |  | 1.1 | `null` | the bump of the release the entry is in, the same for each of its entries; none for a first release ([shown](fixture/bundle.json)) |
| change | enum | 1.0 | required | the kind of change the diff found ([shown](fixture/bundle.json)) |
| consumer_action | textOrEmpty | 1.0 | `""` | the phrase of the engine's closed table of consumer actions that the change draws ([shown](fixture/bundle.json)) |
| date |  | 1.1 | `null` | the release's date ([shown](fixture/bundle.json)) |
| diff |  | 1.0 | `null` | the link to the rule's diff, none where there is no link to give ([shown](fixture/bundle.json)) |
| entity | text | 1.0 | required | the rule, preset or checker code that changed, from the diff of the two releases ([shown](fixture/bundle.json)) |
| release | semver | 1.0 | required | the version of the release the entry is in ([shown](fixture/bundle.json)) |
| remedy | textOrEmpty | 1.0 | `""` | the id of the replacing rule, or the old id of a renumbered one, else empty ([shown](fixture/bundle.json)) |
| sentence | textOrEmpty | 1.0 | `""` | the sentence the engine proposes for the change, or the person's rewrite of it ([shown](fixture/bundle.json)) |

## entity-checker-code

Held by: [document-bundle](#document-bundle), [document-changelog](#document-changelog).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| by_reference | boolean | 1.0 | `false` | true for an artifact of a parent or an import, which the release names and does not carry ([shown](fixture/bundle.json)) |
| digest | digest | 1.0 | required | the digest its rulebook lists ([shown](fixture/bundle.json)) |
| licence | textOrEmpty | 1.0 | `""` | the licence the rulebook gives it ([shown](fixture/bundle.json)) |
| name | slug | 1.0 | required | the artifact's name ([shown](fixture/bundle.json)) |
| publisher | text | 1.0 | required | the publisher the rulebook lists for it ([shown](fixture/bundle.json)) |
| reviewed_by | array | 1.0 | `[]` | who reviewed it, as the rulebook records ([shown](fixture/bundle.json)) |
| tests_present | boolean | 1.0 | required | whether the artifact holds tests ([shown](fixture/bundle.json)) |
| tool | text | 1.0 | required | the tool the code runs under ([shown](fixture/bundle.json)) |

## entity-decision

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| cites | object | 1.0 | `{}` | authored: what the decision rests on |
| cites.bindings | array | 1.0 | `[]` | authored: the bindings it rests on |
| cites.rules | array | 1.0 | `[]` | authored: the rules it rests on |
| cites.sources | array | 1.0 | `[]` | authored: the sources it rests on |
| date | date | 1.0 | required | authored: when it was made |
| rejected | array | 1.0 | `[]` | authored: the options turned down |
| slug | slug | 1.0 | required | authored: the decision's id |
| superseded_by |  | 1.0 | `null` | authored: the decision that replaced it |
| supersedes |  | 1.0 | `null` | authored: the decision this one replaces |
| text | text | 1.0 | required | authored: what was decided and why |
| title | text | 1.0 | required | authored: its title |
| who | text | 1.0 | required | authored: who made it |

## entity-exclusion

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| decision | slug | 1.0 | required | authored: the decision that says why |
| lifted |  | 1.0 | `null` | authored: when the exclusion was lifted |
| number | integer | 1.0 | required | authored: the exclusion's number |
| overlay | slug | 1.0 | required | authored: the rulebook that leaves it out |
| rule | id | 1.0 | required | authored: the parent's or imported rule left out |
| when | timestamp | 1.0 | required | authored: when |
| who | text | 1.0 | required | authored: who excluded it |

## entity-finding

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| entity | text | 1.0 | required | what the finding is about ([shown](fixture/bundle.json)) |
| fix | textOrEmpty | 1.0 | `""` | the fix, empty where none is offered ([shown](fixture/bundle.json)) |
| kind | slug | 1.0 | required | `conflict`: the bundle's conflicts are the one list that writes findings ([shown](fixture/bundle.json)) |
| location | textOrEmpty | 1.0 | `""` | the file it is in, empty where it is in none ([shown](fixture/bundle.json)) |
| message | text | 1.0 | required | what is wrong ([shown](fixture/bundle.json)) |
| notice | boolean | 1.0 | `false` | nothing writes this yet: whether the finding is only a notice |
| refusal | boolean | 1.0 | `false` | nothing writes this yet: whether the finding refused the run |
| rule |  | 1.0 | `null` | the rule's id, none where the finding names no rule ([shown](fixture/bundle.json)) |

## entity-health

Held by: [document-bundle](#document-bundle), [entity-release](#entity-release).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| numbers | array | 1.0 | required | seven numbers in S29's order: rules-held, entries-explained, proof-pass-rate, completeness, review-currency, attention-size, days-to-active-median. Each is derived from the rulebook, the proof grid and the history alone, and from no clock: the release date is an authored input (S57) ([shown](fixture/bundle.json)) |
| numbers[].name | enum | 1.0 | required | one of the seven names above, in that order; each stands once in every release, whether or not it has a value ([shown](fixture/bundle.json)) |
| numbers[].reason |  | 2.0 | `null` | why the number has no value; a number has a value or a reason, exactly one of them. Any number: "no rules", for a rulebook with no rules. rules-held: "no rule is active or trial". entries-explained: "the rulebook has no entries". proof-pass-rate: "no proof ran" or "a proof is out of date". completeness: "no rule is active". review-currency: "no live rule has a review-by". days-to-active-median: "no rule went from proposed to active in the history". A number with another number's reason is refused |
| numbers[].value |  | 1.0 | `null` | the number, shown no finer than its source resolves. A ratio is the exact decimal of its numerator over its denominator to 4 places, rounded half to even; attention-size and days-to-active-median are whole numbers. A live rule is one that is active or trial. rules-held: live rules held by at least one binding, over live rules. entries-explained: entries that map to a rule, over all entries, an upstream entry no rule explains included. proof-pass-rate: grid results `pass` over those that ran (`pass` and `fail`); `not run` and `reviewed` did not run. completeness: active rules with a source, an example pair and a decision (a history entry naming one), over active rules. review-currency: live rules whose review-by is on or after the release date, over live rules that have one. attention-size: rules with at least one item of seven kinds, once however many apply: an unproven binding; a missing source, example pair or decision, asked of live rules only; an overdue review-by; planned past its zero-by; a blocked binding. days-to-active-median: whole UTC days from a rule's `proposed` to its `active` in the history, the median, the lower middle of an even count. A number that cannot be established, because its denominator is empty or no rule went active, has a reason in place of a value and is never 0 ([shown](fixture/bundle.json)) |
| resolved | boolean | 1.0 | `false` | true for the set an overlay presents over its resolved chain, false for the set of its own rules and for a rulebook's only set (S54) ([shown](fixture/bundle.json)) |

## entity-history-entry

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| after | object | 1.0 | required | the lifecycle fields that are set after the step, by their names in the history file ([shown](fixture/bundle.json)) |
| before | object | 1.0 | `{}` | the lifecycle fields that were set before the step, by their names in the history file ([shown](fixture/bundle.json)) |
| command |  | 1.0 | `null` | the command that made the step, none where the history records none |
| decision |  | 1.0 | `null` | the decision the step names, none where it names none ([shown](fixture/bundle.json)) |
| entity | text | 1.0 | required | what the step changed, as the history file records it ([shown](fixture/bundle.json)) |
| kind | slug | 1.0 | required | the kind of step, as the history file records it ([shown](fixture/bundle.json)) |
| number | integer | 1.0 | required | the step's number, as the history file records it; the command that makes a step writes it ([shown](fixture/bundle.json)) |
| plan | digest | 1.0 | required | the digest of the plan the step was confirmed by ([shown](fixture/bundle.json)) |
| status |  | 1.3 | `null` | the status in `after`, written from that one value so the two never differ ([shown](fixture/bundle.json)) |
| when | timestamp | 1.0 | required | when the step was taken, as the history file records it ([shown](fixture/bundle.json)) |
| who | text | 1.0 | required | who took the step, as the history file records it ([shown](fixture/bundle.json)) |

## entity-plan

Held by: [document-plan](#document-plan).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| changes | array | 1.0 | required | nothing writes this yet: what would change |
| changes[].entity | text | 1.0 | required | nothing writes this yet: the changed entity |
| changes[].standing_after |  | 1.0 | `null` | nothing writes this yet: the rule's standing after |
| changes[].standing_before |  | 1.0 | `null` | nothing writes this yet: the rule's standing before |
| changes[].what | text | 1.0 | required | nothing writes this yet: what changes about it |
| checker_code | array | 1.0 | `[]` | nothing writes this yet: checker code that changes |
| checker_code[].diff |  | 1.0 | `null` | nothing writes this yet: how it changes |
| checker_code[].name | slug | 1.0 | required | nothing writes this yet: its name |
| command | text | 1.0 | required | nothing writes this yet: the command that would make the change |
| consumer_actions | array | 1.0 | `[]` | nothing writes this yet: what a project has to do |
| digest | digest | 1.0 | required | nothing writes this yet: the digest a yes accepts |
| question | text | 1.0 | required | nothing writes this yet: what the plan asks a yes to |
| rekeyed | array | 1.0 | `[]` | nothing writes this yet: waivers and baselines carried to a new rule |
| rekeyed[].entity | enum | 1.0 | required | nothing writes this yet: a waiver or a baseline |
| rekeyed[].slug | slug | 1.0 | required | nothing writes this yet: its id |
| rekeyed[].state | enum | 1.0 | required | nothing writes this yet: re-keyed or orphaned |
| renderings | array | 1.0 | `[]` | nothing writes this yet: the exported files the change touches |
| renderings[].path | path | 1.0 | required | nothing writes this yet: the file's path |
| renderings[].what | enum | 1.0 | required | nothing writes this yet: which kind of rendering it is |
| writes | array | 1.0 | required | nothing writes this yet: the files the command would write |
| writes[].path | path | 1.0 | required | nothing writes this yet: the file's path |
| writes[].what | text | 1.0 | required | nothing writes this yet: what happens to it |

## entity-preset

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| digest | digest | 1.0 | required | the digest of the preset's bytes ([shown](fixture/bundle.json)) |
| entries | integer | 1.0 | `0` | the entries of the tool its plugin was given. A tool of several preset files has a row for each, every one with this whole count, so a reader that adds up counts a tool once ([shown](fixture/bundle.json)) |
| extends | array | 1.0 | `[]` | nothing writes this yet: the presets this one builds on |
| extends[].rulebook | text | 1.0 | required | nothing writes this yet: the rulebook of such a preset |
| extends[].version | semver | 1.0 | required | nothing writes this yet: its version |
| licence | textOrEmpty | 1.0 | `""` | the licence the rulebook's identity gives presets ([shown](fixture/bundle.json)) |
| name | slug | 1.0 | required | the tool's name: one preset per tool ([shown](fixture/bundle.json)) |
| path | pathOrEmpty | 2.1 | `""` | the file's path below the rulebook's folder, `presets/<tool>/<path>`, where the tool's plugin declares several preset files; not written for a tool of one file |
| release | semver | 1.0 | required | the version of the release that generated it ([shown](fixture/bundle.json)) |
| tool | text | 1.0 | required | the tool the preset is for ([shown](fixture/bundle.json)) |

## entity-proof-result

Held by: [document-bundle](#document-bundle), [document-grid](#document-grid), [entity-binding](#entity-binding).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapter_version | textOrEmpty | 1.0 | `""` | the version of the adapter that ran the tool, empty for a run no adapter made ([shown](fixture/bundle.json)) |
| binding | text | 1.0 | required | the text of what decides the binding, which the cell is matched by and no reader looks inside ([shown](fixture/bundle.json)) |
| entry | textOrEmpty | 2.6 | `""` | the binding's entry ([shown](fixture/grid.json)) |
| inputs | digestOrEmpty | 1.0 | `""` | the digest of what the cell was proven on; the cell keeps its result only while that stays the same ([shown](fixture/grid.json)) |
| reached_level |  | 1.4 | `null` | the proof level the sandbox reported as reached; none for a cell no run made ([shown](fixture/grid.json)) |
| reason | enum | 1.0 | `"no pair"` | why the cell was not run: no pair, tool missing, limit hit, sandbox missing or tool failed; none for every other result ([shown](fixture/bundle.json)) |
| result | result | 1.0 | required | `pass`, `fail`, `not run` or `reviewed`; a binding at rung 6 is never `pass` or `fail` ([shown](fixture/bundle.json)) |
| rule | textOrEmpty | 2.6 | `""` | the rule the binding holds, named in a release by the digest match ([shown](fixture/grid.json)) |
| run_level | enum | 1.0 | `"fixture"` | the run level the cell was proven at ([shown](fixture/bundle.json)) |
| rung | rung | 1.0 | `0` | the rung of the binding ([shown](fixture/bundle.json)) |
| target | textOrEmpty | 2.6 | `""` | the binding's target ([shown](fixture/grid.json)) |
| tool | textOrEmpty | 1.0 | `""` | the tool the binding ran under; display only ([shown](fixture/grid.json)) |
| tool_version | text | 1.0 | required | the version of the tool it ran under ([shown](fixture/bundle.json)) |

## entity-proposal

Held by: [document-proposal](#document-proposal).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| change | object | 1.0 | required | nothing writes this yet: what it proposes |
| change.anatomy | text | 1.0 | required | nothing writes this yet: the rule's words |
| change.binding | textOrEmpty | 1.0 | `""` | nothing writes this yet: the binding |
| change.pair | textOrEmpty | 1.0 | `""` | nothing writes this yet: the example pair |
| change.sources | array | 1.0 | `[]` | nothing writes this yet: the sources |
| evidence | array | 1.0 | `[]` | nothing writes this yet: what supports it |
| evidence[].kind | enum | 1.0 | required | nothing writes this yet: a waiver pattern, an incident or an agent's miss |
| evidence[].text | text | 1.0 | required | nothing writes this yet: the evidence |
| link |  | 1.0 | `null` | nothing writes this yet: where it is discussed |
| opened | date | 1.0 | required | nothing writes this yet: when it was opened |
| slug | slug | 1.0 | required | nothing writes this yet: the proposal's id |
| state | enum | 1.0 | required | nothing writes this yet: open, accepted, declined or withdrawn |
| target | text | 1.0 | required | nothing writes this yet: the rulebook it is for |

## entity-release

Holds: [entity-health](#entity-health), [entity-tested-set](#entity-tested-set). Held by: [document-bundle](#document-bundle), [document-report](#document-report).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| assets | array | 1.0 | `[]` | the files a project imports from the release, each accepted by its digest: its presets ([shown](fixture/bundle.json)) |
| assets[].digest | digest | 1.0 | required | the digest of the preset's bytes ([shown](fixture/bundle.json)) |
| assets[].path | path | 1.0 | required | the preset's path in the release ([shown](fixture/bundle.json)) |
| bump | enum | 1.0 | required | the largest level any difference from the previous release draws (major, minor or patch), from the diff of the two releases' rules, bindings and presets ([shown](fixture/bundle.json)) |
| checker_code | array | 1.0 | `[]` | the checker code of the release, one row per artifact ([shown](fixture/bundle.json)) |
| checker_code[].digest | digest | 1.0 | required | the digest of the artifact ([shown](fixture/bundle.json)) |
| checker_code[].name | slug | 1.0 | required | the artifact's name ([shown](fixture/bundle.json)) |
| checker_code[].publisher | text | 1.0 | required | the publisher the rulebook lists for it ([shown](fixture/bundle.json)) |
| contract | contract | 1.0 | required | the version of the contract the release is written in ([shown](fixture/bundle.json)) |
| date | date | 1.0 | required | authored: when the release was made |
| format | integer | 1.0 | required | the format version the rulebook's identity declares ([shown](fixture/bundle.json)) |
| health |  | 1.0 | `null` | the seven health numbers of the release, computed by the engine from the rulebook, its proof grid and its history at the release; never typed, never edited, and never folded with signals (S29) ([shown](fixture/bundle.json)) |
| release_note | textOrEmpty | 1.0 | `""` | authored: what a person says about the release |
| tested_set |  | 1.0 | `null` | as `document-bundle` `tested_set` ([shown](fixture/bundle.json)) |
| version | semver | 1.0 | required | the version the changes draw from the previous release by the largest bump; a first release declares its own, and a version that is not the bump's is refused ([shown](fixture/bundle.json)) |
| withdrawn |  | 1.0 | `null` | nothing writes this yet: whether the release is withdrawn |

## entity-rendering-manifest

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| release | semver | 1.0 | required | nothing writes this yet: the release the files were written from |
| renderings | array | 1.0 | required | nothing writes this yet: one entry per file |
| renderings[].language | language | 1.0 | required | nothing writes this yet: its language |
| renderings[].omissions | array | 1.0 | `[]` | nothing writes this yet: accepted omissions |
| renderings[].omissions[].plan | digest | 1.0 | required | nothing writes this yet: the plan that was accepted |
| renderings[].omissions[].what | text | 1.0 | required | nothing writes this yet: what was left out |
| renderings[].omissions[].when | timestamp | 1.0 | required | nothing writes this yet: when |
| renderings[].omissions[].who | text | 1.0 | required | nothing writes this yet: who accepted |
| renderings[].path | path | 1.0 | required | nothing writes this yet: the file's path |
| renderings[].rules | array | 1.1 | `[]` | nothing writes this yet: the rules in it |
| renderings[].rules[].rule | id | 1.1 | required | nothing writes this yet: a rule's id |
| renderings[].rules[].standing | standing | 1.1 | required | nothing writes this yet: its standing when written |
| renderings[].source_hash | digest | 1.0 | required | nothing writes this yet: the digest of what it was made from |
| target | text | 1.0 | required | nothing writes this yet: where they were written |

## entity-rule-map

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| rows | array | 1.0 | required | one row per rule that left or arrived, from the declared map and the two rulebooks ([shown](fixture/bundle.json)) |
| rows[].arrived |  | 1.0 | `null` | the id that takes its place, none for a rule that only leaves ([shown](fixture/bundle.json)) |
| rows[].left |  | 1.0 | `null` | the id left behind, none for a rule that only arrives ([shown](fixture/bundle.json)) |
| rows[].mark | mark | 1.0 | required | how the row maps the rule ([shown](fixture/bundle.json)) |
| rows[].reason |  | 1.0 | `null` | why, where the row gives a reason ([shown](fixture/bundle.json)) |
| rulebook | text | 1.0 | required | the rulebook the map is toward ([shown](fixture/bundle.json)) |

## entity-rule

Holds: [entity-translation](#entity-translation). Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| aliases | array | 1.0 | `[]` | authored: its earlier ids |
| anchor | textOrEmpty | 1.0 | `""` | the anchor of the guide block the rule is read from; empty for a rule of a rules file ([shown](fixture/bundle.json)) |
| bindings | array | 1.0 | `[]` | each binding of the rule as `tool/key`, in the order they stand on the rule ([shown](fixture/bundle.json)) |
| cons | array | 1.3 | `[]` | authored: what speaks against it |
| exemptions | array | 1.0 | `[]` | authored: where it does not apply |
| exemptions[].kind |  | 1.0 | `null` | authored: what kind of exemption |
| exemptions[].path | pathOrEmpty | 1.0 | `""` | authored: the paths exempted |
| exemptions[].reason | reason | 1.0 | required | authored: why |
| id | id | 1.0 | required | authored: the rule's frozen id |
| marks | array | 1.0 | `[]` | `trial` when the status is trial; `blocked` when a binding at rung 0 to 5 is in an open entry conflict; `unproven` when a binding that is neither at severity `off` nor blocked is not effective: its proof is not `pass`, or at rung 6 its pair is missing; `warns` when the rule is an active must, a binding of it is proven at rung 0 to 5 and none at severity `error` is. A retired or proposed rule has none ([shown](fixture/bundle.json)) |
| origin | origin | 1.0 | required | authored: authored, imported or migrated |
| owner | textOrEmpty | 1.0 | `""` | authored: who answers for the rule |
| pairs | array | 1.0 | `[]` | authored: the good and bad examples |
| pairs[].bad |  | 1.3 | `null` | nothing writes this yet: the example that breaks it |
| pairs[].good |  | 1.3 | `null` | nothing writes this yet: the example that follows the rule |
| pairs[].number | integer | 1.0 | required | authored: the pair's number |
| pairs[].target_type | targetType | 1.0 | required | authored: the type of file it shows |
| pros | array | 1.3 | `[]` | authored: what speaks for it |
| reasoning | textOrEmpty | 1.0 | `""` | authored: why the rule holds |
| reasoning_decision |  | 1.2 | `null` | authored: the decision the reasoning names |
| relations | array | 1.0 | `[]` | authored: how it relates to other rules |
| relations[].kind | enum | 1.0 | required | from the rule's four lists: `relates` and `depends` read `see-also`, `conflicts` reads `conflicts-with`, `covers` reads `refines` ([shown](fixture/bundle.json)) |
| relations[].rule | id | 1.0 | required | the id named in one of the rule's lists `relates`, `conflicts`, `depends` and `covers` ([shown](fixture/bundle.json)) |
| replaced_by |  | 1.0 | `null` | authored: the rule that replaces it |
| review_by |  | 1.0 | `null` | authored: when it is to be reviewed |
| scope | object | 1.0 | `{}` | authored: where the rule applies |
| scope.kinds | array | 1.0 | `[]` | authored: the kinds of code it applies to |
| scope.parts | array | 1.0 | `[]` | authored: the parts it applies to |
| scope.paths | array | 1.0 | `[]` | authored: path matchers, each matched from the project's root: a `*` and a `?` stop at a `/`, and `**/` is any number of folders, none included. So `*.go` holds only a Go file at the root and `**/*.go` one at any depth, `**/go.mod` a `go.mod` at the root or below, and a root file is named literally (`go.mod`): a matcher means the depth it writes. The gate refuses one that starts with `*` but not `**/` ([shown](fixture/bundle.json)) |
| sources | array | 1.0 | `[]` | authored: what it rests on |
| standing | standing | 1.0 | required | from the status, the strength and the bindings, the first that holds: `retired` or `proposed` as the status says; `enforced`, a binding at rung 0 to 5 whose proof is `pass`, for an active must only one at severity `error`; `reviewed`, a binding at rung 6 whose pair exists; `advisory`, a may; else `planned`. A binding at severity `off` holds nothing, and one at rung 0 to 5 in an open entry conflict holds nothing either ([shown](fixture/bundle.json)) |
| statement | text | 1.0 | required | authored: the rule in one sentence |
| status | status | 1.0 | required | authored: proposed, trial, active or retired |
| strength | strength | 1.0 | required | authored: must, should or may |
| translations | array | 1.0 | `[]` | nothing writes this yet: the rule's words in other languages |
| trial_shipped | array | 1.1 | `[]` | the releases that shipped the rule on trial, none for a rule not on trial now: the previous bundle's list, and this release when an entry of the history left the rule on trial ([shown](fixture/bundle.json)) |
| zero_by |  | 1.0 | `null` | authored: when a planned rule is to be enforced |

## entity-rulebook

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| docs_profile |  | 2.1 | `null` | the docs profile the rulebook's docs are written with when a run names none: `docs_profile` of rulebook.yaml or of the `rulebook` table, absent when the rulebook sets none ([shown](fixture/bundle.json)) |
| docs_url |  | 1.0 | `null` | authored: where its pages are published |
| explorer_url |  | 1.0 | `null` | authored: where its owner hosts an explorer |
| extends |  | 1.0 | `null` | authored: the parent rulebook an overlay builds on |
| format | integer | 1.0 | required | authored: the format version it is written in |
| governance | object | 1.0 | required | authored: how rules change |
| governance.contribution | enum | 1.0 | required | authored: how to propose a change |
| governance.decision_required | boolean | 1.0 | required | authored: whether a promotion needs a recorded decision |
| governance.review_days | integer | 1.0 | required | authored: the default days until a rule is reviewed |
| governance.trial_releases | integer | 1.0 | required | authored: the longest a trial lasts, in releases |
| hand_written_presets | array | 2.0 | `[]` | authored: tools whose presets the owners write by hand |
| imports | array | 1.0 | `[]` | authored: rulebooks it takes parts of |
| imports[].content_hash | contentHashOrEmpty | 1.0 | `""` | authored: the digest of the imported release |
| imports[].parts | array | 1.0 | required | authored: the parts taken |
| imports[].rulebook | text | 1.0 | required | authored: the imported rulebook |
| imports[].version | semver | 1.0 | required | authored: the version imported |
| kind | enum | 1.0 | required | authored: what kind of rulebook it is |
| language | language | 1.0 | required | authored: the language whose words are authoritative |
| licences | object | 1.0 | required | authored: the licences of its contents |
| licences.checker_code | textOrEmpty | 1.0 | `""` | authored: of the checker code |
| licences.presets | textOrEmpty | 1.0 | `""` | authored: of the presets |
| licences.rules | text | 1.0 | required | authored: of the rules |
| name | slug | 1.0 | required | authored: the rulebook's name |
| owners | array | 1.0 | required | authored: who owns it |
| settings | object | 2.1 | `{}` | nothing writes this yet: what the rulebook sets for the projects it judges, over gragas's own values |
| settings.agents_max_file_bytes |  | 2.1 | `null` | nothing writes this yet: the most bytes of the agent index and of each rule file for agents |
| settings.copy_threshold_rows |  | 2.1 | `null` | nothing writes this yet: the rows of a rulebook from which the store keeps a copy of it |
| settings.review_max_file_bytes |  | 2.1 | `null` | nothing writes this yet: the most bytes of each file written for a reviewer |
| settings.size_guard_tokens |  | 2.1 | `null` | nothing writes this yet: the size guard of an answer, in tokens |
| successor |  | 1.3 | `null` | nothing writes this yet: the rulebook that replaces an archived one |
| version | semver | 1.0 | required | authored: its version |

## entity-source

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| attribution | textOrEmpty | 1.0 | `""` | authored: who to credit |
| kind | enum | 1.0 | required | authored: what kind of source it is |
| locator | textOrEmpty | 1.0 | `""` | authored: where to find it |
| slug | slug | 1.0 | required | authored: the source's id |
| title | text | 1.0 | required | authored: its title |

## entity-structure

Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| kinds | array | 1.0 | required | authored: the kinds of code a rule can apply to |
| kinds[].description | textOrEmpty | 1.0 | `""` | authored: what it covers |
| kinds[].name | text | 1.0 | required | authored: its name |
| kinds[].slug | slug | 1.0 | required | authored: a kind's id |
| layers | array | 1.0 | required | authored: the layers parts are ordered in |
| layers[].name | text | 1.0 | required | authored: its name |
| layers[].order | integer | 1.0 | required | the layer's place in the order the structure gives them, from 1 ([shown](fixture/bundle.json)) |
| layers[].slug | slug | 1.0 | required | authored: a layer's id |
| parts | array | 1.0 | required | authored: the parts the rules are grouped in |
| parts[].aliases | array | 1.0 | `[]` | authored: its other ids |
| parts[].concerns | array | 1.0 | `[]` | authored: the concerns within it |
| parts[].concerns[].name | text | 1.0 | required | authored: its name |
| parts[].concerns[].order | integer | 1.0 | required | the concern's place in its part, from 1 ([shown](fixture/bundle.json)) |
| parts[].concerns[].slug | slug | 1.0 | required | authored: a concern's id |
| parts[].guide | textOrEmpty | 1.0 | `""` | the text of the part's guide, empty where the part has none ([shown](fixture/bundle.json)) |
| parts[].layer | slug | 1.0 | required | the layer the part stands under ([shown](fixture/bundle.json)) |
| parts[].name | text | 1.0 | required | authored: its name |
| parts[].order | integer | 1.0 | required | the part's place in its layer, from 1 ([shown](fixture/bundle.json)) |
| parts[].owners | array | 1.0 | `[]` | authored: who owns it |
| parts[].slug | slug | 1.0 | required | authored: a part's id |

## entity-term

Holds: [entity-translation](#entity-translation). Held by: [document-bundle](#document-bundle).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| definition | text | 1.0 | required | authored: what it means |
| literal | textOrEmpty | 1.0 | `""` | authored: the word itself |
| slug | slug | 1.0 | required | authored: the term's id |
| status | enum | 2.0 | `"active"` | authored: whether it is retired |
| translations | array | 1.0 | `[]` | nothing writes this yet: the definition in other languages |

## entity-tested-set

Held by: [document-bundle](#document-bundle), [document-grid](#document-grid), [entity-release](#entity-release).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapters | array | 1.0 | `[]` | the adapters the proof ran with ([shown](fixture/bundle.json)) |
| adapters[].adapter | text | 1.0 | required | the adapter ([shown](fixture/bundle.json)) |
| adapters[].version | text | 1.0 | required | its version ([shown](fixture/bundle.json)) |
| kits | array | 1.0 | `[]` | the kits the proof ran with ([shown](fixture/bundle.json)) |
| kits[].kit | text | 1.0 | required | the kit ([shown](fixture/bundle.json)) |
| kits[].version | text | 1.0 | required | its version ([shown](fixture/bundle.json)) |
| minimum_engine | semver | 1.0 | required | the oldest engine the tested set names; the whole set is the rulebook identity's, which the release fixes from the proposal of `prove` ([shown](fixture/bundle.json)) |
| plugins | array | 1.0 | `[]` | the plugins the proof ran with ([shown](fixture/bundle.json)) |
| plugins[].plugin | text | 1.0 | required | the plugin ([shown](fixture/bundle.json)) |
| plugins[].version | text | 1.0 | required | its version ([shown](fixture/bundle.json)) |
| tools | array | 1.0 | required | the tools the rulebook was proven on ([shown](fixture/bundle.json)) |
| tools[].tool | text | 1.0 | required | the tool ([shown](fixture/bundle.json)) |
| tools[].version | text | 1.0 | required | its version ([shown](fixture/bundle.json)) |

## entity-translation

Held by: [entity-rule](#entity-rule), [entity-term](#entity-term).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| authoritative_hash | digest | 1.0 | required | nothing writes this yet: the digest of the text it translates |
| entity | text | 1.0 | required | nothing writes this yet: what is translated |
| field | slug | 1.0 | required | nothing writes this yet: which of its texts |
| language | language | 1.0 | required | nothing writes this yet: the language |
| stale | boolean | 1.0 | required | nothing writes this yet: whether that text has changed since |
| text | text | 1.0 | required | nothing writes this yet: the translated words |

## entity-upstream-set

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| observed | array | 1.0 | required | nothing writes this yet: every entry key the upstream config holds now |
| sets | array | 1.0 | required | nothing writes this yet: the upstream presets |
| sets[].entries | array | 1.0 | required | nothing writes this yet: the entry keys it held at the pin |
| sets[].preset | text | 1.0 | required | nothing writes this yet: a preset's name |
| tool | slug | 1.0 | required | nothing writes this yet: the tool |
| tool_version | textOrEmpty | 2.1 | `""` | the version of the tool the preset was read with, as the run that wrote the list found it; a list of version 2 names it, one of version 1 names none. A link finding says the list is older than the newest tested version of the tool |
| version | integer | 1.0 | required | nothing writes this yet: the version of the file's shape |

## entity-waiver

Held by: [document-report](#document-report).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| age_days | integer | 1.0 | required | nothing writes this yet: the days since it was made |
| expires | date | 1.0 | required | nothing writes this yet: when it ends |
| kind | enum | 1.0 | required | nothing writes this yet: whether it waives a path, a kind or the whole rule |
| owner_present | boolean | 1.0 | required | nothing writes this yet: whether it still has an owner |
| rule | id | 1.0 | required | nothing writes this yet: the rule waived |
| slug | slug | 1.0 | required | nothing writes this yet: the waiver's id |
