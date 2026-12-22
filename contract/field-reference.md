# The contract's field reference, v1

A skeleton written from the schemas under `internal/host/assets/contract/schema/v2/` by `gragas-generate`; the handbook completes the derivation column. Edit the schemas and run `task gen`; a hand edit is lost.

## document-bundle

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapters_used | array | 1.0 | `[]` | to be written |
| adapters_used[].adapter_version | text | 1.0 | required | to be written |
| adapters_used[].tool | text | 1.0 | required | to be written |
| adapters_used[].waiver_syntax |  | 1.3 | `null` | to be written |
| bindings | array | 1.0 | required | to be written |
| changelog | array | 1.0 | required | to be written |
| checker_code | array | 1.0 | `[]` | to be written |
| conflicts | array | 1.0 | `[]` | to be written |
| contract | contract | 1.0 | required | to be written |
| coverage | object | 1.0 | `{}` | to be written |
| coverage.bindings_to_rules | array | 1.0 | `[]` | to be written |
| coverage.rules_to_bindings | array | 1.0 | `[]` | to be written |
| decisions | array | 1.0 | required | to be written |
| exclusions | array | 1.0 | `[]` | to be written |
| format | integer | 2.0 | required | to be written |
| health | entity-health | 1.0 | required | the release's seven health numbers: `entity-health`, computed by the engine at the release and never edited (S29) |
| history | array | 1.0 | required | to be written |
| identity | entity-rulebook | 1.0 | required | to be written |
| presets | array | 1.0 | `[]` | to be written |
| proof_grid | array | 1.0 | `[]` | to be written |
| release | entity-release | 1.0 | required | to be written |
| released | boolean | 1.0 | required | to be written |
| rendering_manifest | array | 1.0 | `[]` | to be written |
| rule_map | array | 1.0 | `[]` | to be written |
| rules | array | 1.0 | required | to be written |
| sources | array | 1.0 | required | to be written |
| structure | entity-structure | 1.0 | required | to be written |
| terms | array | 1.0 | required | to be written |
| tested_set | entity-tested-set | 1.0 | required | to be written |
| versions | versions | 1.0 | required | to be written |

## document-changelog

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | to be written |
| releases | array | 1.0 | required | to be written |
| releases[].bump |  | 1.1 | `null` | to be written |
| releases[].date | date | 1.0 | required | to be written |
| releases[].entries | array | 1.0 | required | to be written |
| releases[].release_note | textOrEmpty | 1.0 | `""` | to be written |
| releases[].version | semver | 1.0 | required | to be written |
| rulebook | slug | 1.0 | required | to be written |

## document-grid

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| cells | array | 1.0 | required | to be written |
| contract | contract | 1.0 | required | to be written |
| tested_set |  | 1.0 | `null` | to be written |

## document-plan

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | to be written |
| plan | entity-plan | 1.0 | required | to be written |

## document-proposal

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 1.0 | required | to be written |
| proposal | entity-proposal | 1.0 | required | to be written |

## document-rendering-manifest

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| accepted | array | 2.0 | required | to be written |
| accepted[].fields | array | 2.0 | required | to be written |
| accepted[].set | digest | 2.0 | required | to be written |
| accepted[].when | timestamp | 2.0 | required | to be written |
| accepted[].who | text | 2.0 | required | to be written |
| contract | contract | 2.0 | required | to be written |
| profile | slug | 2.0 | required | to be written |
| renderings | array | 2.0 | required | to be written |
| renderings[].anchors | array | 2.0 | `[]` | to be written |
| renderings[].attribution | array | 2.0 | required | to be written |
| renderings[].attribution[].kind | enum | 2.0 | required | to be written |
| renderings[].attribution[].licence | text | 2.0 | required | to be written |
| renderings[].attribution[].text | text | 2.0 | required | to be written |
| renderings[].language | language | 2.0 | required | to be written |
| renderings[].omitted | array | 2.0 | required | to be written |
| renderings[].path | path | 2.0 | required | to be written |
| renderings[].rules | array | 2.0 | required | to be written |
| renderings[].rules[].rule | id | 2.0 | required | to be written |
| renderings[].rules[].standing | standing | 2.0 | required | to be written |
| renderings[].source_hash | digest | 2.0 | required | to be written |
| renderings[].written_hash | digest | 2.0 | required | to be written |

## document-report

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| baselines | array | 1.0 | `[]` | to be written |
| contract | contract | 1.0 | required | to be written |
| drift | array | 1.0 | `[]` | to be written |
| drift[].entry | text | 1.0 | required | to be written |
| drift[].kind | enum | 1.0 | required | to be written |
| format | integer | 2.0 | required | to be written |
| last_change |  | 1.0 | `null` | to be written |
| lock_digest | digest | 1.0 | required | to be written |
| mismatches | array | 1.0 | `[]` | to be written |
| mismatches[].expected | text | 1.0 | required | to be written |
| mismatches[].found | text | 1.0 | required | to be written |
| mismatches[].what | enum | 1.0 | required | to be written |
| pin | object | 1.0 | required | to be written |
| pin.rulebook | text | 1.0 | required | to be written |
| pin.version | semver | 1.0 | required | to be written |
| project_checks | array | 2.1 | `[]` | to be written |
| project_checks[].command | text | 2.1 | required | to be written |
| project_checks[].file | path | 2.1 | required | to be written |
| project_checks[].name | textOrEmpty | 2.1 | `""` | to be written |
| project_checks[].rule | id | 2.1 | required | to be written |
| project_checks[].state | enum | 2.1 | required | to be written |
| project_checks[].why | textOrEmpty | 2.1 | `""` | to be written |
| release | entity-release | 1.0 | required | to be written |
| renderings | array | 1.0 | `[]` | to be written |
| renderings[].path | path | 1.0 | required | to be written |
| renderings[].state | enum | 1.0 | required | to be written |
| run_time | timestamp | 1.0 | required | to be written |
| sections | array | 1.0 | required | to be written |
| sections[].manifest | digest | 1.0 | required | to be written |
| sections[].name | textOrEmpty | 1.0 | `""` | to be written |
| sections[].per_rule | array | 1.0 | required | to be written |
| sections[].per_rule[].bindings | array | 1.0 | `[]` | to be written |
| sections[].per_rule[].marks | array | 1.0 | `[]` | to be written |
| sections[].per_rule[].observation | enum | 1.0 | `"held"` | to be written |
| sections[].per_rule[].provenance | object | 1.0 | `{}` | to be written |
| sections[].per_rule[].provenance.decision |  | 1.0 | `null` | to be written |
| sections[].per_rule[].provenance.layer |  | 1.0 | `null` | to be written |
| sections[].per_rule[].provenance.switch |  | 1.0 | `null` | to be written |
| sections[].per_rule[].rule | id | 1.0 | required | to be written |
| sections[].per_rule[].standing | standing | 1.0 | required | to be written |
| trust | object | 1.0 | required | to be written |
| trust.digests_matched | boolean | 1.0 | required | to be written |
| trust.release_state | enum | 1.0 | required | to be written |
| trust.signature | enum | 1.0 | required | to be written |
| versions | versions | 1.0 | required | to be written |
| waivers | array | 1.0 | `[]` | to be written |
| wiring | array | 1.0 | `[]` | to be written |
| wiring[].line | text | 1.0 | required | to be written |
| wiring[].present | boolean | 1.0 | required | to be written |

## document-sarif

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| $schema |  | 1.0 | `null` | to be written |
| contract | contract | 1.0 | required | to be written |
| runs | array | 1.0 | required | to be written |
| runs[].results | array | 1.0 | required | to be written |
| runs[].results[].level | enum | 1.0 | `"error"` | to be written |
| runs[].results[].locations | array | 1.0 | `[]` | to be written |
| runs[].results[].locations[].physicalLocation | object | 1.0 | required | to be written |
| runs[].results[].locations[].physicalLocation.artifactLocation | object | 1.0 | required | to be written |
| runs[].results[].locations[].physicalLocation.artifactLocation.uri | path | 1.0 | required | to be written |
| runs[].results[].locations[].physicalLocation.region | object | 1.0 | `{}` | to be written |
| runs[].results[].locations[].physicalLocation.region.startLine |  | 1.0 | `null` | to be written |
| runs[].results[].message | object | 1.0 | required | to be written |
| runs[].results[].message.text | text | 1.0 | required | to be written |
| runs[].results[].properties | object | 1.0 | `{}` | to be written |
| runs[].results[].properties.gragas | object | 1.0 | `{}` | to be written |
| runs[].results[].properties.gragas.fix | textOrEmpty | 1.0 | `""` | to be written |
| runs[].results[].properties.gragas.notice | boolean | 1.0 | `false` | to be written |
| runs[].results[].properties.gragas.standing |  | 1.0 | `null` | to be written |
| runs[].results[].ruleId | id | 1.0 | required | to be written |
| runs[].tool | object | 1.0 | required | to be written |
| runs[].tool.driver | object | 1.0 | required | to be written |
| runs[].tool.driver.name | text | 1.0 | required | to be written |
| runs[].tool.driver.rules | array | 1.0 | `[]` | to be written |
| runs[].tool.driver.rules[].id | id | 1.0 | required | to be written |
| runs[].tool.driver.rules[].shortDescription |  | 1.0 | `null` | to be written |
| runs[].tool.driver.version |  | 1.0 | `null` | to be written |
| version |  | 1.0 | required | to be written |

## document-trials

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| contract | contract | 2.1 | required | to be written |
| trials | array | 2.1 | required | to be written |
| trials[].release | semver | 2.1 | required | to be written |
| trials[].rule_id | id | 2.1 | required | to be written |

## entity-baseline

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| age_days | integer | 1.0 | `0` | to be written |
| count | integer | 1.0 | required | to be written |
| owner | text | 1.0 | required | to be written |
| rule | id | 1.0 | required | to be written |
| slug | slug | 1.0 | required | to be written |
| tool | text | 1.0 | required | to be written |
| zero_by | date | 1.0 | required | to be written |

## entity-binding

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| checker |  | 1.0 | `null` | to be written |
| key | text | 1.0 | required | to be written |
| no_pair |  | 2.1 | `null` | to be written |
| options | object | 1.0 | `{}` | to be written |
| pair |  | 1.0 | `null` | to be written |
| pair_path | pathOrEmpty | 1.0 | `""` | to be written |
| pair_path_bad | pathOrEmpty | 2.1 | `""` | to be written |
| proof |  | 1.0 | `null` | to be written |
| reason |  | 1.0 | `null` | to be written |
| remedy | textOrEmpty | 1.0 | `""` | to be written |
| rule | id | 1.0 | required | to be written |
| run_point | runPoint | 1.0 | required | to be written |
| rung | rung | 1.0 | required | to be written |
| severity | bindingSeverity | 1.0 | required | to be written |
| target_type | targetType | 1.0 | required | to be written |
| tightens |  | 1.0 | `null` | to be written |
| tool | text | 1.0 | required | to be written |
| value |  | 1.0 | `null` | to be written |

## entity-changelog-entry

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| bump |  | 1.1 | `null` | to be written |
| change | enum | 1.0 | required | to be written |
| consumer_action | textOrEmpty | 1.0 | `""` | to be written |
| date |  | 1.1 | `null` | to be written |
| diff |  | 1.0 | `null` | to be written |
| entity | text | 1.0 | required | to be written |
| release | semver | 1.0 | required | to be written |
| remedy | textOrEmpty | 1.0 | `""` | to be written |
| sentence | textOrEmpty | 1.0 | `""` | to be written |

## entity-checker-code

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| by_reference | boolean | 1.0 | `false` | to be written |
| digest | digest | 1.0 | required | to be written |
| licence | textOrEmpty | 1.0 | `""` | to be written |
| name | slug | 1.0 | required | to be written |
| publisher | text | 1.0 | required | to be written |
| reviewed_by | array | 1.0 | `[]` | to be written |
| tests_present | boolean | 1.0 | required | to be written |
| tool | text | 1.0 | required | to be written |

## entity-decision

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| cites | object | 1.0 | `{}` | to be written |
| cites.bindings | array | 1.0 | `[]` | to be written |
| cites.rules | array | 1.0 | `[]` | to be written |
| cites.sources | array | 1.0 | `[]` | to be written |
| date | date | 1.0 | required | to be written |
| rejected | array | 1.0 | `[]` | to be written |
| slug | slug | 1.0 | required | to be written |
| superseded_by |  | 1.0 | `null` | to be written |
| supersedes |  | 1.0 | `null` | to be written |
| text | text | 1.0 | required | to be written |
| title | text | 1.0 | required | to be written |
| who | text | 1.0 | required | to be written |

## entity-exclusion

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| decision | slug | 1.0 | required | to be written |
| lifted |  | 1.0 | `null` | to be written |
| number | integer | 1.0 | required | to be written |
| overlay | slug | 1.0 | required | to be written |
| rule | id | 1.0 | required | to be written |
| when | timestamp | 1.0 | required | to be written |
| who | text | 1.0 | required | to be written |

## entity-finding

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| entity | text | 1.0 | required | to be written |
| fix | textOrEmpty | 1.0 | `""` | to be written |
| kind | slug | 1.0 | required | to be written |
| location | textOrEmpty | 1.0 | `""` | to be written |
| message | text | 1.0 | required | to be written |
| notice | boolean | 1.0 | `false` | to be written |
| refusal | boolean | 1.0 | `false` | to be written |
| rule |  | 1.0 | `null` | to be written |

## entity-health

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| numbers | array | 1.0 | required | seven numbers in S29's order: rules-held, entries-explained, proof-pass-rate, completeness, review-currency, attention-size, days-to-active-median. Each is derived from the rulebook, the proof grid and the history alone, and from no clock: the release date is an authored input (S57) |
| numbers[].name | enum | 1.0 | required | one of the seven names above, in that order; each stands once in every release, whether or not it has a value |
| numbers[].reason |  | 2.0 | `null` | why the number has no value; a number has a value or a reason, exactly one of them. Any number: "no rules", for a rulebook with no rules. rules-held: "no rule is active or trial". entries-explained: "the rulebook has no entries". proof-pass-rate: "no proof ran" or "a proof is out of date". completeness: "no rule is active". review-currency: "no live rule has a review-by". days-to-active-median: "no rule went from proposed to active in the history". A number with another number's reason is refused |
| numbers[].value |  | 1.0 | `null` | the number, shown no finer than its source resolves. A ratio is the exact decimal of its numerator over its denominator to 4 places, rounded half to even; attention-size and days-to-active-median are whole numbers. A live rule is one that is active or trial. rules-held: live rules held by at least one binding, over live rules. entries-explained: entries that map to a rule, over all entries, an upstream entry no rule explains included. proof-pass-rate: grid results `pass` over those that ran (`pass` and `fail`); `not run` and `reviewed` did not run. completeness: active rules with a source, an example pair and a decision (a history entry naming one), over active rules. review-currency: live rules whose review-by is on or after the release date, over live rules that have one. attention-size: rules with at least one item of seven kinds, once however many apply: an unproven binding; a missing source, example pair or decision, asked of live rules only; an overdue review-by; planned past its zero-by; a blocked binding. days-to-active-median: whole UTC days from a rule's `proposed` to its `active` in the history, the median, the lower middle of an even count. A number that cannot be established, because its denominator is empty or no rule went active, has a reason in place of a value and is never 0 |
| resolved | boolean | 1.0 | `false` | true for the set an overlay presents over its resolved chain, false for the set of its own rules and for a rulebook's only set (S54) |

## entity-history-entry

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| after | object | 1.0 | required | to be written |
| before | object | 1.0 | `{}` | to be written |
| command |  | 1.0 | `null` | to be written |
| decision |  | 1.0 | `null` | to be written |
| entity | text | 1.0 | required | to be written |
| kind | slug | 1.0 | required | to be written |
| number | integer | 1.0 | required | to be written |
| plan | digest | 1.0 | required | to be written |
| status |  | 1.3 | `null` | to be written |
| when | timestamp | 1.0 | required | to be written |
| who | text | 1.0 | required | to be written |

## entity-plan

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| changes | array | 1.0 | required | to be written |
| changes[].entity | text | 1.0 | required | to be written |
| changes[].standing_after |  | 1.0 | `null` | to be written |
| changes[].standing_before |  | 1.0 | `null` | to be written |
| changes[].what | text | 1.0 | required | to be written |
| checker_code | array | 1.0 | `[]` | to be written |
| checker_code[].diff |  | 1.0 | `null` | to be written |
| checker_code[].name | slug | 1.0 | required | to be written |
| command | text | 1.0 | required | to be written |
| consumer_actions | array | 1.0 | `[]` | to be written |
| digest | digest | 1.0 | required | to be written |
| question | text | 1.0 | required | to be written |
| rekeyed | array | 1.0 | `[]` | to be written |
| rekeyed[].entity | enum | 1.0 | required | to be written |
| rekeyed[].slug | slug | 1.0 | required | to be written |
| rekeyed[].state | enum | 1.0 | required | to be written |
| renderings | array | 1.0 | `[]` | to be written |
| renderings[].path | path | 1.0 | required | to be written |
| renderings[].what | enum | 1.0 | required | to be written |
| writes | array | 1.0 | required | to be written |
| writes[].path | path | 1.0 | required | to be written |
| writes[].what | text | 1.0 | required | to be written |

## entity-preset

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| digest | digest | 1.0 | required | to be written |
| entries | integer | 1.0 | `0` | the entries of the tool its plugin was given. A tool of several preset files has a row for each, every one with this whole count, so a reader that adds up counts a tool once |
| extends | array | 1.0 | `[]` | to be written |
| extends[].rulebook | text | 1.0 | required | to be written |
| extends[].version | semver | 1.0 | required | to be written |
| licence | textOrEmpty | 1.0 | `""` | to be written |
| name | slug | 1.0 | required | to be written |
| path | pathOrEmpty | 2.1 | `""` | the file's path below the rulebook's folder, `presets/<tool>/<path>`, where the tool's plugin declares several preset files; not written for a tool of one file |
| release | semver | 1.0 | required | to be written |
| tool | text | 1.0 | required | to be written |

## entity-proof-result

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapter_version | textOrEmpty | 1.0 | `""` | to be written |
| binding | text | 1.0 | required | to be written |
| inputs | digestOrEmpty | 1.0 | `""` | to be written |
| reached_level |  | 1.4 | `null` | to be written |
| reason | enum | 1.0 | `"no pair"` | to be written |
| result | result | 1.0 | required | to be written |
| run_level | enum | 1.0 | `"fixture"` | to be written |
| rung | rung | 1.0 | `0` | to be written |
| tool | textOrEmpty | 1.0 | `""` | to be written |
| tool_version | text | 1.0 | required | to be written |

## entity-proposal

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| change | object | 1.0 | required | to be written |
| change.anatomy | text | 1.0 | required | to be written |
| change.binding | textOrEmpty | 1.0 | `""` | to be written |
| change.pair | textOrEmpty | 1.0 | `""` | to be written |
| change.sources | array | 1.0 | `[]` | to be written |
| evidence | array | 1.0 | `[]` | to be written |
| evidence[].kind | enum | 1.0 | required | to be written |
| evidence[].text | text | 1.0 | required | to be written |
| link |  | 1.0 | `null` | to be written |
| opened | date | 1.0 | required | to be written |
| slug | slug | 1.0 | required | to be written |
| state | enum | 1.0 | required | to be written |
| target | text | 1.0 | required | to be written |

## entity-release

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| assets | array | 1.0 | `[]` | to be written |
| assets[].digest | digest | 1.0 | required | to be written |
| assets[].path | path | 1.0 | required | to be written |
| bump | enum | 1.0 | required | to be written |
| checker_code | array | 1.0 | `[]` | to be written |
| checker_code[].digest | digest | 1.0 | required | to be written |
| checker_code[].name | slug | 1.0 | required | to be written |
| checker_code[].publisher | text | 1.0 | required | to be written |
| contract | contract | 1.0 | required | to be written |
| date | date | 1.0 | required | to be written |
| format | integer | 1.0 | required | to be written |
| health |  | 1.0 | `null` | the seven health numbers of the release, computed by the engine from the rulebook, its proof grid and its history at the release; never typed, never edited, and never folded with signals (S29) |
| release_note | textOrEmpty | 1.0 | `""` | to be written |
| tested_set |  | 1.0 | `null` | to be written |
| version | semver | 1.0 | required | to be written |
| withdrawn |  | 1.0 | `null` | to be written |

## entity-rendering-manifest

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| release | semver | 1.0 | required | to be written |
| renderings | array | 1.0 | required | to be written |
| renderings[].language | language | 1.0 | required | to be written |
| renderings[].omissions | array | 1.0 | `[]` | to be written |
| renderings[].omissions[].plan | digest | 1.0 | required | to be written |
| renderings[].omissions[].what | text | 1.0 | required | to be written |
| renderings[].omissions[].when | timestamp | 1.0 | required | to be written |
| renderings[].omissions[].who | text | 1.0 | required | to be written |
| renderings[].path | path | 1.0 | required | to be written |
| renderings[].rules | array | 1.1 | `[]` | to be written |
| renderings[].rules[].rule | id | 1.1 | required | to be written |
| renderings[].rules[].standing | standing | 1.1 | required | to be written |
| renderings[].source_hash | digest | 1.0 | required | to be written |
| target | text | 1.0 | required | to be written |

## entity-rule-map

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| rows | array | 1.0 | required | to be written |
| rows[].arrived |  | 1.0 | `null` | to be written |
| rows[].left |  | 1.0 | `null` | to be written |
| rows[].mark | mark | 1.0 | required | to be written |
| rows[].reason |  | 1.0 | `null` | to be written |
| rulebook | text | 1.0 | required | to be written |

## entity-rule

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| aliases | array | 1.0 | `[]` | to be written |
| anchor | textOrEmpty | 1.0 | `""` | to be written |
| bindings | array | 1.0 | `[]` | to be written |
| cons | array | 1.3 | `[]` | to be written |
| exemptions | array | 1.0 | `[]` | to be written |
| exemptions[].kind |  | 1.0 | `null` | to be written |
| exemptions[].path | pathOrEmpty | 1.0 | `""` | to be written |
| exemptions[].reason | reason | 1.0 | required | to be written |
| id | id | 1.0 | required | to be written |
| marks | array | 1.0 | `[]` | to be written |
| origin | origin | 1.0 | required | to be written |
| owner | textOrEmpty | 1.0 | `""` | to be written |
| pairs | array | 1.0 | `[]` | to be written |
| pairs[].bad |  | 1.3 | `null` | to be written |
| pairs[].good |  | 1.3 | `null` | to be written |
| pairs[].number | integer | 1.0 | required | to be written |
| pairs[].target_type | targetType | 1.0 | required | to be written |
| pros | array | 1.3 | `[]` | to be written |
| reasoning | textOrEmpty | 1.0 | `""` | to be written |
| reasoning_decision |  | 1.2 | `null` | to be written |
| relations | array | 1.0 | `[]` | to be written |
| relations[].kind | enum | 1.0 | required | to be written |
| relations[].rule | id | 1.0 | required | to be written |
| replaced_by |  | 1.0 | `null` | to be written |
| review_by |  | 1.0 | `null` | to be written |
| scope | object | 1.0 | `{}` | to be written |
| scope.kinds | array | 1.0 | `[]` | to be written |
| scope.parts | array | 1.0 | `[]` | to be written |
| scope.paths | array | 1.0 | `[]` | path matchers, each matched from the project's root: a `*` and a `?` stop at a `/`, and `**/` is any number of folders, none included. So `*.go` holds only a Go file at the root and `**/*.go` one at any depth, `**/go.mod` a `go.mod` at the root or below, and a root file is named literally (`go.mod`): a matcher means the depth it writes. The gate refuses one that starts with `*` but not `**/` |
| sources | array | 1.0 | `[]` | to be written |
| standing | standing | 1.0 | required | to be written |
| statement | text | 1.0 | required | to be written |
| status | status | 1.0 | required | to be written |
| strength | strength | 1.0 | required | to be written |
| translations | array | 1.0 | `[]` | to be written |
| trial_shipped | array | 1.1 | `[]` | to be written |
| zero_by |  | 1.0 | `null` | to be written |

## entity-rulebook

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| docs_profile |  | 2.1 | `null` | the docs profile the rulebook's docs are written with when a run names none: `docs_profile` of rulebook.yaml or of the `rulebook` table, absent when the rulebook sets none |
| docs_url |  | 1.0 | `null` | to be written |
| explorer_url |  | 1.0 | `null` | to be written |
| extends |  | 1.0 | `null` | to be written |
| format | integer | 1.0 | required | to be written |
| governance | object | 1.0 | required | to be written |
| governance.contribution | enum | 1.0 | required | to be written |
| governance.decision_required | boolean | 1.0 | required | to be written |
| governance.review_days | integer | 1.0 | required | to be written |
| governance.trial_releases | integer | 1.0 | required | to be written |
| hand_written_presets | array | 2.0 | `[]` | to be written |
| imports | array | 1.0 | `[]` | to be written |
| imports[].content_hash | contentHashOrEmpty | 1.0 | `""` | to be written |
| imports[].parts | array | 1.0 | required | to be written |
| imports[].rulebook | text | 1.0 | required | to be written |
| imports[].version | semver | 1.0 | required | to be written |
| kind | enum | 1.0 | required | to be written |
| language | language | 1.0 | required | to be written |
| licences | object | 1.0 | required | to be written |
| licences.checker_code | textOrEmpty | 1.0 | `""` | to be written |
| licences.presets | textOrEmpty | 1.0 | `""` | to be written |
| licences.rules | text | 1.0 | required | to be written |
| name | slug | 1.0 | required | to be written |
| owners | array | 1.0 | required | to be written |
| settings | object | 2.1 | `{}` | to be written |
| settings.agents_max_file_bytes |  | 2.1 | `null` | to be written |
| settings.copy_threshold_rows |  | 2.1 | `null` | to be written |
| settings.review_max_file_bytes |  | 2.1 | `null` | to be written |
| settings.size_guard_tokens |  | 2.1 | `null` | to be written |
| successor |  | 1.3 | `null` | to be written |
| version | semver | 1.0 | required | to be written |

## entity-source

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| attribution | textOrEmpty | 1.0 | `""` | to be written |
| kind | enum | 1.0 | required | to be written |
| locator | textOrEmpty | 1.0 | `""` | to be written |
| slug | slug | 1.0 | required | to be written |
| title | text | 1.0 | required | to be written |

## entity-structure

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| kinds | array | 1.0 | required | to be written |
| kinds[].description | textOrEmpty | 1.0 | `""` | to be written |
| kinds[].name | text | 1.0 | required | to be written |
| kinds[].slug | slug | 1.0 | required | to be written |
| layers | array | 1.0 | required | to be written |
| layers[].name | text | 1.0 | required | to be written |
| layers[].order | integer | 1.0 | required | to be written |
| layers[].slug | slug | 1.0 | required | to be written |
| parts | array | 1.0 | required | to be written |
| parts[].aliases | array | 1.0 | `[]` | to be written |
| parts[].concerns | array | 1.0 | `[]` | to be written |
| parts[].concerns[].name | text | 1.0 | required | to be written |
| parts[].concerns[].order | integer | 1.0 | required | to be written |
| parts[].concerns[].slug | slug | 1.0 | required | to be written |
| parts[].guide | textOrEmpty | 1.0 | `""` | to be written |
| parts[].layer | slug | 1.0 | required | to be written |
| parts[].name | text | 1.0 | required | to be written |
| parts[].order | integer | 1.0 | required | to be written |
| parts[].owners | array | 1.0 | `[]` | to be written |
| parts[].slug | slug | 1.0 | required | to be written |

## entity-term

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| definition | text | 1.0 | required | to be written |
| literal | textOrEmpty | 1.0 | `""` | to be written |
| slug | slug | 1.0 | required | to be written |
| status | enum | 2.0 | `"active"` | to be written |
| translations | array | 1.0 | `[]` | to be written |

## entity-tested-set

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| adapters | array | 1.0 | `[]` | to be written |
| adapters[].adapter | text | 1.0 | required | to be written |
| adapters[].version | text | 1.0 | required | to be written |
| kits | array | 1.0 | `[]` | to be written |
| kits[].kit | text | 1.0 | required | to be written |
| kits[].version | text | 1.0 | required | to be written |
| minimum_engine | semver | 1.0 | required | to be written |
| plugins | array | 1.0 | `[]` | to be written |
| plugins[].plugin | text | 1.0 | required | to be written |
| plugins[].version | text | 1.0 | required | to be written |
| tools | array | 1.0 | required | to be written |
| tools[].tool | text | 1.0 | required | to be written |
| tools[].version | text | 1.0 | required | to be written |

## entity-translation

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| authoritative_hash | digest | 1.0 | required | to be written |
| entity | text | 1.0 | required | to be written |
| field | slug | 1.0 | required | to be written |
| language | language | 1.0 | required | to be written |
| stale | boolean | 1.0 | required | to be written |
| text | text | 1.0 | required | to be written |

## entity-upstream-set

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| observed | array | 1.0 | required | to be written |
| sets | array | 1.0 | required | to be written |
| sets[].entries | array | 1.0 | required | to be written |
| sets[].preset | text | 1.0 | required | to be written |
| tool | slug | 1.0 | required | to be written |
| tool_version | textOrEmpty | 2.1 | `""` | the version of the tool the preset was read with, as the run that wrote the list found it; a list of version 2 names it, one of version 1 names none. A link finding says the list is older than the newest tested version of the tool |
| version | integer | 1.0 | required | to be written |

## entity-waiver

| Field | Type | Since | Default | Derivation |
|---|---|---|---|---|
| age_days | integer | 1.0 | required | to be written |
| expires | date | 1.0 | required | to be written |
| kind | enum | 1.0 | required | to be written |
| owner_present | boolean | 1.0 | required | to be written |
| rule | id | 1.0 | required | to be written |
| slug | slug | 1.0 | required | to be written |
