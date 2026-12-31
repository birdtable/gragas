# The contract's field reference, v3

The fields of contract 3, written from the schemas under `internal/host/assets/contract/schema/v3/` by `gragas-generate`. A field is derived, with its rule, or authored, or nothing writes it yet. The explorer's own list of the fields it reads, [fields.json](../explorer/contract/fields.json), is a worked example of a consumer. Edit the schemas and run `task gen`; a hand edit is lost. An entity that no document carries describes a word of the contract and is promised to nobody until a document carries it.

## document-changelog

Holds: [entity-changelog-entry](#entity-changelog-entry), [entity-checker-code](#entity-checker-code).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | the version of the contract the document is written in ([shown](fixture/changelog.json)) |
| releases | array | 1.0 | required | one item per release, newest first ([shown](fixture/changelog.json)) |
| releases[].bump |  | 1.1 | `null` | the bump of that release, as `entity-release` `bump` says; a first release has none ([shown](fixture/changelog.json)) |
| releases[].checker_code | array | 2.1 | `[]` | the checker code that release shipped ([shown](fixture/changelog.json)) |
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

## document-holds

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 3.0 | required | the version of the contract the document is written in ([shown](fixture/holds.json)) |
| format | integer | 3.0 | required | the format of the rulebook the check read ([shown](fixture/holds.json)) |
| holds | object | 3.0 | required | the four counts of the rules that apply ([shown](fixture/holds.json)) |
| holds.half | integer | 3.0 | required | the rules a tool holds only in part ([shown](fixture/holds.json)) |
| holds.held | integer | 3.0 | required | the rules a tool holds ([shown](fixture/holds.json)) |
| holds.open | array | 3.0 | required | the rules nothing holds, by id ([shown](fixture/holds.json)) |
| holds.open[].rule | id | 3.0 | required | the rule's id ([shown](fixture/holds.json)) |
| holds.open[].why | text | 3.0 | required | why nothing holds it, in gragas's own words ([shown](fixture/holds.json)) |
| holds.reader | integer | 3.0 | required | the rules a reader holds ([shown](fixture/holds.json)) |
| holds.reader_by | object | 3.3 | `null` | the rules a reader judges, by whether a tool can; optional, absent where not counted |
| holds.reader_by.no_check_yet | integer | 3.3 | required | those with no check yet |
| holds.reader_by.no_tool | integer | 3.3 | required | those no tool can judge |
| holds.required | object | 3.3 | `null` | the required rules in force among those counted, by whether each can fail the project, is not held or was not compared; optional, absent where not counted ([shown](fixture/holds.json)) |
| holds.required.can_fail | integer | 3.3 | required | those a proven check can fail the project on ([shown](fixture/holds.json)) |
| holds.required.no_check | integer | 3.3 | required | those with no check ([shown](fixture/holds.json)) |
| holds.required.no_plugin | integer | 3.3 | required | those whose tool no plugin reads ([shown](fixture/holds.json)) |
| holds.required.not_compared | integer | 3.3 | required | those that could not be compared ([shown](fixture/holds.json)) |
| holds.required.not_held | integer | 3.3 | required | those the project's config, recorded runs or own checks do not hold ([shown](fixture/holds.json)) |
| holds.required.not_proven | integer | 3.3 | required | those whose check nothing proves ([shown](fixture/holds.json)) |
| holds.required.only_warns | integer | 3.3 | required | those whose checks only warn ([shown](fixture/holds.json)) |
| holds.required.reader | integer | 3.3 | required | those a reader judges ([shown](fixture/holds.json)) |
| holds.required.reader_by | object | 3.3 | `null` | the rules a reader judges, by whether a tool can; optional, absent where not counted |
| holds.required.reader_by.no_check_yet | integer | 3.3 | required | those with no check yet |
| holds.required.reader_by.no_tool | integer | 3.3 | required | those no tool can judge |
| holds.required.waived | integer | 3.3 | required | those waived for now ([shown](fixture/holds.json)) |
| left_out | array | 3.2 | required | the rules the project leaves out with no last day ([shown](fixture/holds.json)) |
| left_out[].path | text | 3.2 | required | where, `.` for the whole project ([shown](fixture/holds.json)) |
| left_out[].rule | id | 3.2 | required | the rule left out ([shown](fixture/holds.json)) |
| lock_digest | digestOrEmpty | 3.0 | required | the digest of the lock the counts were made at ([shown](fixture/holds.json)) |
| made_over | array | 3.0 | required | each project file the rules were judged by ([shown](fixture/holds.json)) |
| made_over[].digest | digestOrEmpty | 3.0 | required | the file's digest; empty for one that is not there ([shown](fixture/holds.json)) |
| made_over[].path | path | 3.0 | required | the file's path ([shown](fixture/holds.json)) |
| own_unexplained | integer | 3.1 | required | how many of the project's own linter lines no rule explains, in the configs of its root and its packages' folders ([shown](fixture/holds.json)) |
| pin | object | 3.0 | required | the pin the counts were made at ([shown](fixture/holds.json)) |
| pin.rulebook | text | 3.0 | required | the pinned rulebook ([shown](fixture/holds.json)) |
| pin.version | textOrEmpty | 3.0 | required | the pinned version; empty where the pin follows a folder ([shown](fixture/holds.json)) |
| places | array | 3.0 | `[]` | the places the project filled ([shown](fixture/holds.json)) |
| places[].place | text | 3.0 | required | the place ([shown](fixture/holds.json)) |
| places[].values | array | 3.0 | required | what the project named there ([shown](fixture/holds.json)) |
| suppressed | array | 3.1 | required | the suppressions the project has, by rule ([shown](fixture/holds.json)) |
| suppressed[].count | integer | 3.1 | required | how many suppressions silence it ([shown](fixture/holds.json)) |
| suppressed[].rule | id | 3.1 | required | the rule silenced ([shown](fixture/holds.json)) |
| suppressed[].uncited | integer | 3.1 | required | how many of them no live waiver clears ([shown](fixture/holds.json)) |
| unjudged | array | 3.0 | required | the other rulebooks with rules the check did not judge ([shown](fixture/holds.json)) |
| unjudged[].as | enum | 3.0 | required | `parent` or `import` ([shown](fixture/holds.json)) |
| unjudged[].rulebook | text | 3.0 | required | that rulebook ([shown](fixture/holds.json)) |
| unjudged[].rules | integer | 3.0 | required | how many of its rules; null where its release could not be read ([shown](fixture/holds.json)) |
| waivers | array | 3.0 | required | the open waivers the counts were made under ([shown](fixture/holds.json)) |
| waivers[].path | textOrEmpty | 3.0 | required | the paths it covers, empty for all ([shown](fixture/holds.json)) |
| waivers[].rule | id | 3.0 | required | the waived rule ([shown](fixture/holds.json)) |
| waivers[].until | date | 3.0 | required | its last day ([shown](fixture/holds.json)) |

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

## document-rules

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 3.3 | required | the version of the contract the document is written in ([shown](fixture/rules.json)) |
| pin | object | 3.3 | required | the pin the list was made under ([shown](fixture/rules.json)) |
| pin.rulebook | text | 3.3 | required | the pinned rulebook ([shown](fixture/rules.json)) |
| pin.version | textOrEmpty | 3.3 | required | the pinned version; empty where the pin follows a folder ([shown](fixture/rules.json)) |
| rules | array | 3.3 | required | each rule once, by id ([shown](fixture/rules.json)) |
| rules[].differences | array | 3.3 | required | the project's own lines about the rule ([shown](fixture/rules.json)) |
| rules[].differences[].approved_by | textOrEmpty | 3.3 | required | who agreed to it ([shown](fixture/rules.json)) |
| rules[].differences[].kind | enum | 3.3 | required | how the project differs ([shown](fixture/rules.json)) |
| rules[].differences[].owner | textOrEmpty | 3.3 | required | who owns the difference ([shown](fixture/rules.json)) |
| rules[].differences[].path | text | 3.3 | required | the folder it covers, or the file an own line stands in ([shown](fixture/rules.json)) |
| rules[].differences[].reason | textOrEmpty | 3.3 | required | why the project differs ([shown](fixture/rules.json)) |
| rules[].differences[].until | textOrEmpty | 3.3 | required | the last day it stands ([shown](fixture/rules.json)) |
| rules[].from | text | 3.3 | required | the rulebook the rule is taken from ([shown](fixture/rules.json)) |
| rules[].no_tool | textOrEmpty | 3.3 | `""` | why no tool can judge it; optional, absent where the rulebook does not say |
| rules[].partial | boolean | 3.3 | required | whether the checks that hold it miss a part ([shown](fixture/rules.json)) |
| rules[].rule | id | 3.3 | required | the rule's id ([shown](fixture/rules.json)) |
| rules[].state |  | 3.3 | `null` | how the rule is checked here ([shown](fixture/rules.json)) |
| rules[].status | status | 3.3 | required | the rule's status in the release ([shown](fixture/rules.json)) |
| rules[].strength | strength | 3.3 | required | how strongly the rule binds ([shown](fixture/rules.json)) |
| rules[].was |  | 3.3 | `null` | how the rule stood at the ref; null for a rule the release there did not hold, and not written in the whole list ([shown](fixture/rules.json)) |
| rules[].why | textOrEmpty | 3.3 | required | why a reader alone judges it or nothing checks it ([shown](fixture/rules.json)) |
| since |  | 3.3 | required | the ref the list is narrowed to and the commit it names; null for the whole list ([shown](fixture/rules.json)) |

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
| runs[].results[].locations[].physicalLocation.region.startLine | integer | 1.0 | `null` | the line's number ([shown](fixture/sarif.json)) |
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

## document-tags

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 3.2 | required | the version of the contract the document is written in ([shown](fixture/tags.json)) |
| left_out | array | 3.2 | required | the folders of projects with a pin of their own ([shown](fixture/tags.json)) |
| signs | integer | 3.2 | required | how many signs the pinned rulebook has ([shown](fixture/tags.json)) |
| units | array | 3.2 | required | the folders whose files show a tag the pin does not hold ([shown](fixture/tags.json)) |
| units[].dir | text | 3.2 | required | the folder; . the project's root ([shown](fixture/tags.json)) |
| units[].suggested | array | 3.2 | required | the tags its files show ([shown](fixture/tags.json)) |
| units[].suggested[].add | textOrEmpty | 3.2 | required | the command that adds it ([shown](fixture/tags.json)) |
| units[].suggested[].dependency |  | 3.2 | `null` | the dependency a manifest names, where one shows the tag ([shown](fixture/tags.json)) |
| units[].suggested[].file | text | 3.2 | required | the first file it is seen by ([shown](fixture/tags.json)) |
| units[].suggested[].more | integer | 3.2 | `null` | how many further files show it ([shown](fixture/tags.json)) |
| units[].suggested[].rules | integer | 3.2 | required | how many rules would begin to apply ([shown](fixture/tags.json)) |
| units[].suggested[].tag | text | 3.2 | required | the tag, as dimension:name ([shown](fixture/tags.json)) |
| unread | array | 3.2 | required | what was not read ([shown](fixture/tags.json)) |
| unread[].path | text | 3.2 | required | the file ([shown](fixture/tags.json)) |
| unread[].why | text | 3.2 | required | why it was not read ([shown](fixture/tags.json)) |
| unseen | array | 3.2 | required | the tags of the pin with no sign left ([shown](fixture/tags.json)) |
| unseen[].remove | textOrEmpty | 3.2 | required | the command that removes it ([shown](fixture/tags.json)) |
| unseen[].tag | text | 3.2 | required | the tag ([shown](fixture/tags.json)) |

## entity-binding

Holds: [entity-proof-result](#entity-proof-result).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| checker |  | 1.0 | `null` | authored: the rulebook's checker code the entry comes from |
| key | text | 1.0 | required | authored: the tool's setting the binding sets; at rung 6 the review question |
| no_pair |  | 2.1 | `null` | nothing writes this yet: why the binding has no pair to prove it, in words |
| options | object | 1.0 | `{}` | authored: further settings of the entry |
| owner |  | 2.6 | `null` | authored: the one place the rule gives what the entry bans to |
| pair | integer | 1.0 | `null` | authored: the number of the example pair that proves it |
| pair_path | pathOrEmpty | 1.0 | `""` | authored: where the pair stands in the fixture it is run in |
| pair_path_bad | pathOrEmpty | 2.1 | `""` | nothing writes this yet: the path the bad side of the pair stands at, where it is not `pair_path` |
| proof |  | 1.0 | `null` | the proof grid's result for this binding, found by what decides it, not by its place; none when the grid has no cell for it |
| reason |  | 1.0 | `null` | authored: why the entry is switched off |
| remedy | textOrEmpty | 1.0 | `""` | authored: what to do about a finding |
| rule | id | 1.0 | required | the id of the rule the binding stands on |
| run_point | runPoint | 1.0 | required | authored: when it runs |
| rung | rung | 1.0 | required | authored: how strong the enforcement is, 0 to 6 |
| severity | bindingSeverity | 1.0 | required | authored: how the tool reports it |
| target_type | targetType | 1.0 | required | authored: the type of file the binding is for |
| tightens |  | 1.0 | `null` | authored: the parent's or imported rule this binding tightens |
| tool | text | 1.0 | required | authored: the tool that holds the rule |
| value |  | 1.0 | `null` | authored: the value it gives that setting |

## entity-changelog-entry

Held by: [document-changelog](#document-changelog).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| bump |  | 1.1 | `null` | the bump of the release the entry is in, the same for each of its entries; none for a first release |
| change | enum | 1.0 | required | the kind of change the diff found ([shown](fixture/changelog.json)) |
| consumer_action | textOrEmpty | 1.0 | `""` | the phrase of the engine's closed table of consumer actions that the change draws ([shown](fixture/changelog.json)) |
| date |  | 1.1 | `null` | the release's date |
| diff |  | 1.0 | `null` | the link to the rule's diff, none where there is no link to give ([shown](fixture/changelog.json)) |
| entity | text | 1.0 | required | the rule, preset or checker code that changed, from the diff of the two releases ([shown](fixture/changelog.json)) |
| release | semver | 1.0 | required | the version of the release the entry is in ([shown](fixture/changelog.json)) |
| remedy | textOrEmpty | 1.0 | `""` | the id of the replacing rule, or the old id of a renumbered one, else empty ([shown](fixture/changelog.json)) |
| sentence | textOrEmpty | 1.0 | `""` | the sentence the engine proposes for the change, or the person's rewrite of it ([shown](fixture/changelog.json)) |

## entity-checker-code

Held by: [document-changelog](#document-changelog).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| by_reference | boolean | 1.0 | `false` | true for an artifact of a parent or an import, which the release lists as that rulebook's and never as its own; a release of tables holds its files too, as that rulebook released them ([shown](fixture/changelog.json)) |
| digest | digest | 1.0 | required | the digest its rulebook lists ([shown](fixture/changelog.json)) |
| licence | textOrEmpty | 1.0 | `""` | the licence the rulebook gives it ([shown](fixture/changelog.json)) |
| name | slug | 1.0 | required | the artifact's name ([shown](fixture/changelog.json)) |
| publisher | text | 1.0 | required | the publisher the rulebook lists for it ([shown](fixture/changelog.json)) |
| tests_present | boolean | 1.0 | required | whether the artifact holds tests ([shown](fixture/changelog.json)) |
| tool | text | 1.0 | required | the tool the code runs under ([shown](fixture/changelog.json)) |

## entity-decision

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

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| entity | text | 1.0 | required | what the finding is about |
| fix | textOrEmpty | 1.0 | `""` | the fix, empty where none is offered |
| kind | slug | 1.0 | required | `conflict`: the conflicts a release finds are the one list of findings |
| location | textOrEmpty | 1.0 | `""` | the file it is in, empty where it is in none |
| message | text | 1.0 | required | what is wrong |
| notice | boolean | 1.0 | `false` | nothing writes this yet: whether the finding is only a notice |
| refusal | boolean | 1.0 | `false` | nothing writes this yet: whether the finding refused the run |
| rule |  | 1.0 | `null` | the rule's id, none where the finding names no rule |

## entity-health

Held by: [entity-release](#entity-release).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| numbers | array | 1.0 | required | seven numbers in S29's order: rules-held, entries-explained, proof-pass-rate, completeness, review-currency, attention-size, days-to-active-median; a release folder holds them in `health.json`, and an overlay's holds the set of its resolved chain in `health-resolved.json` beside it. Each is derived from the rulebook, the proof grid and the history alone, and from no clock: the release date is an authored input (S57) |
| numbers[].name | enum | 1.0 | required | one of the seven names above, in that order; each stands once in every release, whether or not it has a value |
| numbers[].reason |  | 2.0 | `null` | why the number has no value; a number has a value or a reason, exactly one of them. Any number: "no rules", for a rulebook with no rules. rules-held: "no rule is active or trial". entries-explained: "the rulebook has no entries". proof-pass-rate: "no proof ran" or "a proof is out of date". completeness: "no rule is active". review-currency: "no live rule has a review-by". days-to-active-median: "no rule went from proposed to active in the history". In a resolved set completeness, attention-size and days-to-active-median have no value and say "the parent's release holds no history", which no other set says. A number with another number's reason is refused |
| numbers[].value |  | 1.0 | `null` | the number, shown no finer than its source resolves. A ratio is the exact decimal of its numerator over its denominator to 4 places, rounded half to even; attention-size and days-to-active-median are whole numbers. A live rule is one that is active or trial. rules-held: live rules held by at least one binding, over live rules. entries-explained: entries that map to a rule, over all entries, an upstream entry no rule explains included. proof-pass-rate: grid results `pass` over those that ran (`pass` and `fail`); `not run` and `reviewed` did not run. completeness: active rules with a source, an example pair and a decision (a history entry naming one), over active rules. review-currency: live rules whose review-by is on or after the release date, over live rules that have one. attention-size: rules with at least one item of seven kinds, once however many apply: an unproven binding; a missing source, example pair or decision, asked of live rules only; an overdue review-by; planned past its zero-by; a blocked binding. days-to-active-median: whole UTC days from a rule's `proposed` to its `active` in the history, the median, the lower middle of an even count. A number that cannot be established, because its denominator is empty or no rule went active, has a reason in place of a value and is never 0 |
| resolved | boolean | 1.0 | `false` | true for the set an overlay presents over its resolved chain, false for the set of its own rules and for a rulebook's only set (S54) |

## entity-history-entry

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| after | object | 1.0 | required | the lifecycle fields that are set after the step, by their names in the history file |
| before | object | 1.0 | `{}` | the lifecycle fields that were set before the step, by their names in the history file |
| command |  | 1.0 | `null` | the command that made the step, none where the history records none |
| decision |  | 1.0 | `null` | the decision the step names, none where it names none |
| entity | text | 1.0 | required | what the step changed, as the history file records it |
| kind | slug | 1.0 | required | the kind of step, as the history file records it |
| number | integer | 1.0 | required | the step's number, as the history file records it; the command that makes a step writes it |
| plan | digest | 1.0 | required | the digest of the plan the step was confirmed by |
| status |  | 1.3 | `null` | the status in `after`, written from that one value so the two never differ |
| when | timestamp | 1.0 | required | when the step was taken, as the history file records it |
| who | text | 1.0 | required | who took the step, as the history file records it |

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

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| digest | digest | 1.0 | required | the digest of the preset's bytes |
| entries | integer | 1.0 | `0` | the entries of the tool its plugin was given. A tool of several preset files has a row for each, every one with this whole count, so a reader that adds up counts a tool once |
| extends | array | 1.0 | `[]` | nothing writes this yet: the presets this one builds on |
| extends[].rulebook | text | 1.0 | required | nothing writes this yet: the rulebook of such a preset |
| extends[].version | semver | 1.0 | required | nothing writes this yet: its version |
| licence | textOrEmpty | 1.0 | `""` | the licence the rulebook's identity gives presets |
| name | slug | 1.0 | required | the tool's name: one preset per tool |
| path | pathOrEmpty | 2.1 | `""` | the file's path below the rulebook's folder, `presets/<tool>/<path>`, where the tool's plugin declares several preset files; not written for a tool of one file |
| release | semver | 1.0 | required | the version of the release that generated it |
| tool | text | 1.0 | required | the tool the preset is for |

## entity-proof-result

Held by: [document-grid](#document-grid), [entity-binding](#entity-binding).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapter_version | textOrEmpty | 1.0 | `""` | the version of the adapter that ran the tool, empty for a run no adapter made ([shown](fixture/grid.json)) |
| binding | text | 1.0 | required | the text of what decides the binding, which the cell is matched by and no reader looks inside ([shown](fixture/grid.json)) |
| entry | textOrEmpty | 2.6 | `""` | the binding's entry ([shown](fixture/grid.json)) |
| inputs | digestOrEmpty | 1.0 | `""` | the digest of what the cell was proven on; the cell keeps its result only while that stays the same ([shown](fixture/grid.json)) |
| reached_level |  | 1.4 | `null` | the proof level the sandbox reported as reached; none for a cell no run made ([shown](fixture/grid.json)) |
| reason | enum | 1.0 | `"no pair"` | why the cell was not run: no pair, tool missing, limit hit, sandbox missing or tool failed; none for every other result ([shown](fixture/grid.json)) |
| result | result | 1.0 | required | `pass`, `fail`, `not run` or `reviewed`; a binding at rung 6 is never `pass` or `fail` ([shown](fixture/grid.json)) |
| rule | textOrEmpty | 2.6 | `""` | the rule the binding holds, named in a release by the digest match ([shown](fixture/grid.json)) |
| run_level | enum | 1.0 | `"fixture"` | the run level the cell was proven at ([shown](fixture/grid.json)) |
| rung | rung | 1.0 | `0` | the rung of the binding ([shown](fixture/grid.json)) |
| target | textOrEmpty | 2.6 | `""` | the binding's target ([shown](fixture/grid.json)) |
| tool | textOrEmpty | 1.0 | `""` | the tool the binding ran under; display only ([shown](fixture/grid.json)) |
| tool_version | text | 1.0 | required | the version of the tool it ran under ([shown](fixture/grid.json)) |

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

Holds: [entity-health](#entity-health), [entity-tested-set](#entity-tested-set).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| assets | array | 1.0 | `[]` | the files a project imports from the release, each accepted by its digest: its presets |
| assets[].digest | digest | 1.0 | required | the digest of the preset's bytes |
| assets[].path | path | 1.0 | required | the preset's path in the release |
| bump | enum | 1.0 | required | the largest level any difference from the previous release draws (major, minor or patch), from the diff of the two releases' rules, bindings and presets |
| checker_code | array | 1.0 | `[]` | the checker code of the release, one row per artifact |
| checker_code[].digest | digest | 1.0 | required | the digest of the artifact |
| checker_code[].name | slug | 1.0 | required | the artifact's name |
| checker_code[].publisher | text | 1.0 | required | the publisher the rulebook lists for it |
| contract | contract | 1.0 | required | the version of the contract the release is written in |
| date | date | 1.0 | required | authored: when the release was made |
| format | integer | 1.0 | required | the format version the rulebook's identity declares |
| health |  | 1.0 | `null` | the seven health numbers of the release, computed by the engine from the rulebook, its proof grid and its history at the release; never typed, never edited, and never folded with signals (S29) |
| release_note | textOrEmpty | 1.0 | `""` | authored: what a person says about the release |
| tested_set |  | 1.0 | `null` | the tested set the rulebook's identity holds, which the release fixes from the proposal of `prove`: `entity-tested-set` |
| version | semver | 1.0 | required | the version the changes draw from the previous release by the largest bump; a first release declares its own, and a version that is not the bump's is refused |
| withdrawn |  | 1.0 | `null` | nothing writes this yet: whether the release is withdrawn |

## entity-rendering-manifest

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

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| rows | array | 1.0 | required | one row per rule that left or arrived, from the declared map and the two rulebooks; a release folder holds each map under `rulemap/` |
| rows[].arrived |  | 1.0 | `null` | the id that takes its place, none for a rule that only leaves |
| rows[].left |  | 1.0 | `null` | the id left behind, none for a rule that only arrives |
| rows[].mark | mark | 1.0 | required | how the row maps the rule |
| rows[].reason |  | 1.0 | `null` | why, where the row gives a reason |
| rulebook | text | 1.0 | required | the rulebook the map is toward |

## entity-rule

Holds: [entity-translation](#entity-translation).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| aliases | array | 1.0 | `[]` | authored: its earlier ids |
| anchor | textOrEmpty | 1.0 | `""` | nothing writes this yet: the section of a guide the rule stands in |
| bindings | array | 1.0 | `[]` | each binding of the rule as `tool/key`, in the order they stand on the rule |
| cons | array | 1.3 | `[]` | authored: what speaks against it |
| exemptions | array | 1.0 | `[]` | authored: where it does not apply |
| exemptions[].kind |  | 1.0 | `null` | authored: what kind of exemption |
| exemptions[].path | pathOrEmpty | 1.0 | `""` | authored: the paths exempted |
| exemptions[].reason | reason | 1.0 | required | authored: why |
| id | id | 1.0 | required | authored: the rule's frozen id |
| marks | array | 1.0 | `[]` | `trial` when the status is trial; `blocked` when a binding at rung 0 to 5 is in an open entry conflict; `unproven` when a binding that is neither at severity `off` nor blocked is not effective: its proof is not `pass`, or at rung 6 its pair is missing; `warns` when the rule is an active must, a binding of it is proven at rung 0 to 5 and none at severity `error` is. A retired or proposed rule has none |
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
| relations[].kind | enum | 1.0 | required | from the rule's four lists: `relates` and `depends` read `see-also`, `conflicts` reads `conflicts-with`, `covers` reads `refines` |
| relations[].rule | id | 1.0 | required | the id named in one of the rule's lists `relates`, `conflicts`, `depends` and `covers` |
| replaced_by |  | 1.0 | `null` | authored: the rule that replaces it |
| review_by |  | 1.0 | `null` | authored: when it is to be reviewed |
| scope | object | 1.0 | `{}` | authored: where the rule applies |
| scope.kinds | array | 1.0 | `[]` | authored: the kinds of code it applies to |
| scope.parts | array | 1.0 | `[]` | authored: the parts it applies to |
| scope.paths | array | 1.0 | `[]` | authored: path matchers, each matched from the project's root: a `*` and a `?` stop at a `/`, and `**/` is any number of folders, none included. So `*.go` holds only a Go file at the root and `**/*.go` one at any depth, `**/go.mod` a `go.mod` at the root or below, and a root file is named literally (`go.mod`): a matcher means the depth it writes. The gate refuses one that starts with `*` but not `**/` |
| sources | array | 1.0 | `[]` | authored: what it rests on |
| standing | standing | 1.0 | required | from the status, the strength and the bindings, the first that holds: `retired` or `proposed` as the status says; `enforced`, a binding at rung 0 to 5 whose proof is `pass`, for an active must only one at severity `error`; `reviewed`, a binding at rung 6 whose pair exists; `advisory`, a may; else `planned`. A binding at severity `off` holds nothing, and one at rung 0 to 5 in an open entry conflict holds nothing either |
| statement | text | 1.0 | required | authored: the rule in one sentence |
| status | status | 1.0 | required | authored: proposed, trial, active or retired |
| strength | strength | 1.0 | required | authored: must, should or may |
| translations | array | 1.0 | `[]` | nothing writes this yet: the rule's words in other languages |
| trial_shipped | array | 1.1 | `[]` | the releases that shipped the rule on trial, none for a rule not on trial now: the previous release's list, and this release when an entry of the history left the rule on trial |
| zero_by |  | 1.0 | `null` | authored: when a planned rule is to be enforced |

## entity-rulebook

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| docs_profile |  | 2.1 | `null` | the docs profile the rulebook's docs are written with when a run names none: `docs_profile` of rulebook.json, absent when the rulebook sets none |
| docs_url |  | 1.0 | `null` | authored: where its pages are published |
| explorer_url |  | 1.0 | `null` | authored: where its owner hosts an explorer |
| extends |  | 1.0 | `null` | authored: the parent rulebook an overlay builds on |
| format | integer | 1.0 | required | authored: the format version it is written in |
| governance | object | 1.0 | required | authored: how rules change |
| governance.contribution | enum | 1.0 | required | authored: how to propose a change |
| governance.decision_required | boolean | 1.0 | required | authored: whether a promotion needs a recorded decision |
| governance.review_days | integer | 1.0 | required | authored: the default days until a rule is reviewed |
| governance.trial_releases | integer | 1.0 | required | authored: the releases a trial's window takes; the window takes 30 days too |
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
| settings.agents_max_file_bytes | integer | 2.1 | `null` | nothing writes this yet: the most bytes of the agent index and of each rule file for agents |
| settings.copy_threshold_rows | integer | 2.1 | `null` | nothing writes this yet: the rows of a rulebook from which the store keeps a copy of it |
| settings.review_max_file_bytes | integer | 2.1 | `null` | nothing writes this yet: the most bytes of each file written for a reviewer |
| settings.size_guard_tokens | integer | 2.1 | `null` | nothing writes this yet: the size guard of an answer, in tokens |
| successor |  | 1.3 | `null` | nothing writes this yet: the rulebook that replaces an archived one |
| version | semver | 1.0 | required | authored: its version |

## entity-source

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| attribution | textOrEmpty | 1.0 | `""` | authored: who to credit |
| kind | enum | 1.0 | required | authored: what kind of source it is |
| locator | textOrEmpty | 1.0 | `""` | authored: where to find it |
| slug | slug | 1.0 | required | authored: the source's id |
| title | text | 1.0 | required | authored: its title |

## entity-structure

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| kinds | array | 1.0 | required | authored: the kinds of code a rule can apply to |
| kinds[].description | textOrEmpty | 1.0 | `""` | authored: what it covers |
| kinds[].name | text | 1.0 | required | authored: its name |
| kinds[].slug | slug | 1.0 | required | authored: a kind's id |
| layers | array | 1.0 | required | authored: the layers parts are ordered in |
| layers[].name | text | 1.0 | required | authored: its name |
| layers[].order | integer | 1.0 | required | the layer's place in the order the structure gives them, from 1 |
| layers[].slug | slug | 1.0 | required | authored: a layer's id |
| parts | array | 1.0 | required | authored: the parts the rules are grouped in |
| parts[].aliases | array | 1.0 | `[]` | authored: its other ids |
| parts[].concerns | array | 1.0 | `[]` | authored: the concerns within it |
| parts[].concerns[].name | text | 1.0 | required | authored: its name |
| parts[].concerns[].order | integer | 1.0 | required | the concern's place in its part, from 1 |
| parts[].concerns[].slug | slug | 1.0 | required | authored: a concern's id |
| parts[].guide | textOrEmpty | 1.0 | `""` | the text of the part's guide, empty where the part has none |
| parts[].layer | slug | 1.0 | required | the layer the part stands under |
| parts[].name | text | 1.0 | required | authored: its name |
| parts[].order | integer | 1.0 | required | the part's place in its layer, from 1 |
| parts[].owners | array | 1.0 | `[]` | authored: who owns it |
| parts[].slug | slug | 1.0 | required | authored: a part's id |

## entity-term

Holds: [entity-translation](#entity-translation).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| definition | text | 1.0 | required | authored: what it means |
| literal | textOrEmpty | 1.0 | `""` | authored: the word itself |
| slug | slug | 1.0 | required | authored: the term's id |
| status | enum | 2.0 | `"active"` | authored: whether it is retired |
| translations | array | 1.0 | `[]` | nothing writes this yet: the definition in other languages |

## entity-tested-set

Held by: [document-grid](#document-grid), [entity-release](#entity-release).

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapters | array | 1.0 | `[]` | the adapters the proof ran with |
| adapters[].adapter | text | 1.0 | required | the adapter |
| adapters[].version | text | 1.0 | required | its version |
| kits | array | 1.0 | `[]` | the kits the proof ran with |
| kits[].kit | text | 1.0 | required | the kit |
| kits[].version | text | 1.0 | required | its version |
| minimum_engine | semver | 1.0 | required | the oldest engine the tested set names; the whole set is the rulebook identity's, which the release fixes from the proposal of `prove` |
| plugins | array | 1.0 | `[]` | the plugins the proof ran with |
| plugins[].plugin | text | 1.0 | required | the plugin |
| plugins[].version | text | 1.0 | required | its version |
| tools | array | 1.0 | required | the tools the rulebook was proven on |
| tools[].tool | text | 1.0 | required | the tool |
| tools[].version | text | 1.0 | required | its version |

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
