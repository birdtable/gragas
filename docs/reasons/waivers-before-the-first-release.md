---
id: waivers-before-the-first-release
type: reason
status: current
as-of: 2026-12-30
ruled-by: the maintainers
---

# Which waivers remain before the first release, and why

The waivers are the rows of `gate/exemptions.json`, each with its rule, reason, exit, owner and expiry. None had expired on 30 December 2026 and none of their triggers had landed, so all 20 remain. `gragas-dev open` counts them and the release accepts that count and no more, so a count that grew is read before a tag; a row swapped for another is not seen [gates.exemptions.4].

| rows | what they wait for |
|---|---|
| `cli-look-5` | the terminal kit drawing the accessible ending's symbol |
| `arch-ports-18` | a server to publish a capability list, or an exemption in the rule for a program with none |
| `react-client-state-2` | a form in the explorer |
| `cli-environment-8-yes` | a second yes/no question that `--apply` does not answer |
| `self-check-waits-for-contract-3`, `gen-preset-plugins-waits-for-contract-3` | the plugin bundles at contract 3, with `plugins/lock.json` |
| the 12 `self-gates-command-1-*` and `self-go-cycle-2-*` rows | the self-check member running again; the full tier's also needs `gragas check` in a command the tier contract counts |
| `go-layout-4-store`, `go-layout-4-cgo-release` | a build of the store's engine without cgo, or a rule that takes a cgo dependency |

## What was weighed instead

- Removing the rows before the release. Each names a check that would then be red with nothing to mend it in this repository.
- Listing the waivers here in full. The file already holds each reason, and a second copy goes stale.

## Rules it serves

arch.decisions.1, arch.decisions.4, gates.exemptions.4
