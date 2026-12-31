<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/mark/gragas-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/mark/gragas-banner-light.svg">
    <img src="docs/mark/gragas-banner-light.svg" width="213" alt="The gragas mark, the feather, its bare quill in teal, then the name.">
  </picture>
</p>

<p align="center"><strong>The rules a project's code is held to, written down once.</strong></p>

<p align="center">
    <img src="https://img.shields.io/badge/licence-Apache%202.0-blue" alt="Apache 2.0 licence">
    <img src="https://img.shields.io/badge/go-1.27%2B-00ADD8" alt="Go 1.27+">
    <img src="https://img.shields.io/badge/builds%20for-Linux%20%C2%B7%20macOS%20%C2%B7%20Windows-4c1" alt="builds for Linux, macOS and Windows">
</p>

<p align="center">
A rulebook of engineering rules, each with its reason and the tool that checks it,<br />
and presets a project imports into the configs of the tools it already runs.
</p>

**Status: early.** Pin a tag. Before 1.0 a name, a flag or a rule's wording can still change from one release to the next, and a change that breaks a project is named in the commit that makes it.

## Owner, version and where to ask

- **Owner:** `birdtable`. Its maintainers by area are in [the maintainers page](docs/maintainers.md).
- **Home:** [this repository](https://github.com/birdtable/gragas).
- **Version:** a release is a tag `vX.Y.Z` of this repository, and `gragas version` says which build you run. The data contract has its own version, which each document names in `contract`; `gragas version` prints the one your build writes, and [the contract's page](contract/README.md) says what each version changed.
- **Where to ask:** [the repository's issues](https://github.com/birdtable/gragas/issues); a vulnerability goes by [the security policy](SECURITY.md). No response time is promised.

A change to the format, the contract or an adapter's shape is proposed under [the proposal template](docs/process/proposal-template.md).

## What it is

The name is from *Grágás*, "grey goose", the old Icelandic law book.

- **A rulebook.** Every rule says what must hold, why, where the reason comes from, and which tool checks it (birdtable/rulebook, which gragas pins in `.gragas/pin.json`). The rules sit in layers (`base`, `lang`, `program`, `framework`, `data` and `cloud`) and in parts within them; a project is the base parts plus the parts it is built from (where `--tags` names parts, as `part:go`, they are the whole list, and base parts it doesn't name are left out).
- **Presets.** Shareable configs for the tools a project already runs (`presets/`), written by hand and tested with each tool's own test runner, except the Go lint file, which is generated from the rulebook's bindings and its hand-written settings file (see `CONTRIBUTING.md`). The one preset is for golangci-lint (`presets/golangci-lint/`); there is none for ESLint, tsconfig, ast-grep, Semgrep or Rego. A project imports the presets for its parts in its own config files and adds its own rules on top, and each rule a preset holds names the rule ids it comes from.
- **A small CLI, `gragas`.** Every command is one row of a registry, and the table below is generated from it. It validates the rulebook, adds and changes rules with a history entry for each change, and runs `check` for the few things no linter config can hold, such as expired waivers, drift from the base config and ratchets (`cmd/gragas`). Of a tool's config it compares only the rules bound at rung 0.

## What it is not

It is not a linter, a hook manager, a CI system or a tool installer. Projects keep running their own tools in their own hooks. Gragas supplies the presets and one extra check.

## Install

A release holds one archive for each system, `gragas_<version>_<system>_<arch>.tar.gz`, and `checksums.txt`, the SHA-256 of each. Take both from the [release page](https://github.com/birdtable/gragas/releases), check the sum, and put the program in a folder on your `PATH`. There is no installer and no package manager. Set `VERSION` to the release's version without its `v`. Beside each archive, and listed in `checksums.txt`, is its software bill of materials, `<archive>.cdx.json`, a CycloneDX JSON file any CycloneDX reader opens: it lists the Go modules read from the binary and the npm packages the explorer's packages declare, which is not a reading of the built bundle, and it does not list the C and C++ code inside `libduckdb`.

Linux (`linux_amd64`; on arm, write `linux_arm64`):

```sh
curl -fsSLO "https://github.com/birdtable/gragas/releases/download/v${VERSION}/gragas_${VERSION}_linux_amd64.tar.gz"
curl -fsSLO "https://github.com/birdtable/gragas/releases/download/v${VERSION}/checksums.txt"
sha256sum --check --ignore-missing checksums.txt &&
  tar -xzf "gragas_${VERSION}_linux_amd64.tar.gz" &&
  install -D "gragas_${VERSION}_linux_amd64/gragas" "$HOME/.local/bin/gragas"
```

macOS (Apple silicon):

```sh
curl -fsSLO "https://github.com/birdtable/gragas/releases/download/v${VERSION}/gragas_${VERSION}_darwin_arm64.tar.gz"
curl -fsSLO "https://github.com/birdtable/gragas/releases/download/v${VERSION}/checksums.txt"
shasum -a 256 --check --ignore-missing checksums.txt &&
  tar -xzf "gragas_${VERSION}_darwin_arm64.tar.gz" &&
  mkdir -p "$HOME/.local/bin" &&
  install "gragas_${VERSION}_darwin_arm64/gragas" "$HOME/.local/bin/gragas"
```

Windows (PowerShell):

```powershell
$name = "gragas_${env:VERSION}_windows_amd64"
$release = "https://github.com/birdtable/gragas/releases/download/v${env:VERSION}"
Invoke-WebRequest "$release/$name.tar.gz" -OutFile "$name.tar.gz"
Invoke-WebRequest "$release/checksums.txt" -OutFile checksums.txt
$sum = (Get-FileHash "$name.tar.gz" -Algorithm SHA256).Hash.ToLower()
if ($sum -and (Select-String -Quiet -SimpleMatch "$sum  $name.tar.gz" checksums.txt)) {
  tar -xzf "$name.tar.gz"
  New-Item -ItemType Directory -Force "$env:LOCALAPPDATA\Programs\gragas" | Out-Null
  Copy-Item "$name\gragas.exe" "$env:LOCALAPPDATA\Programs\gragas\"
} else {
  throw "the sum of $name.tar.gz is not the release's"
}
```

The sum shows that the archive is the one `checksums.txt` names, and both come from the same page. You can also ask GitHub whether the archive is the one that release holds, with [GitHub's CLI](https://cli.github.com/manual/gh_release_verify-asset). To ask before anything is installed, run the two download lines of your system alone, then this line, then the rest. `gh` wants a login for it (`gh auth login`), though the release is public. Name the archive of your system; in PowerShell, write `${env:VERSION}` for `${VERSION}`:

```sh
gh release verify-asset "v${VERSION}" "gragas_${VERSION}_linux_amd64.tar.gz" -R birdtable/gragas
```

Exit 0 says that the archive is a file of that release, unchanged; on any other exit, don't install it. It does not show who built the archive, or that anybody reviewed it.

For who built it, check the attestation that the release run signs. This works for the releases after v0.12.0; v0.12.0 and older have no signature. Name the archive of your system, as above:

```sh
gh attestation verify "gragas_${VERSION}_linux_amd64.tar.gz" --repo birdtable/gragas --signer-workflow birdtable/ci/.github/workflows/go-release.yml --source-ref "refs/tags/v${VERSION}"
```

Exit 0 says that birdtable/ci's release workflow, run for this repository at that tag, built these bytes; on any other exit, don't install the archive. It does not say that anybody reviewed them.

The folder on Linux and macOS is `~/.local/bin`, and on Windows `%LOCALAPPDATA%\Programs\gragas`. Add it to your `PATH` where it is not on it.

In CI, run `gragas check --ci`. `gragas init` prints a GitHub workflow that installs the gragas your lock names and runs it ([Plugins on CI](docs/checks.md#plugins-on-ci-and-on-a-new-machine)). gragas runs no linter on your code, so your CI has to run your linters itself, over the whole tree.

gragas does not look for git on `PATH`, so name git by its absolute path. In the settings file, that is the `programs.git` key. The file is `$XDG_CONFIG_HOME/gragas/settings.json`, else `$HOME/.config/gragas/settings.json`; on Windows, `gragas\settings.json` in `%LOCALAPPDATA%`, else `%USERPROFILE%\AppData\Local`.

```json
{
  "version": 1,
  "programs": {"git": "/usr/bin/git"}
}
```

The `GRAGAS_GIT` variable names git too, over the `programs.git` key. [Settings](docs/settings.md) has the rest.

## Plugins

Gragas knows no tool. A tool is a plugin: code that implements gragas's plugin interface (among them plan, entries, findings, rank, build and compare) and says how to read and run that one tool. A person adds a plugin to a rulebook with `gragas plugin add`, approves it once on a machine, by its digest and its grants, and may write their own for any tool, in any language that builds to WebAssembly. The plugins for golangci-lint, ESLint, the TypeScript compiler and ast-grep, and the SDK, live in a repository of their own, birdtable/gragas-plugins; the engine, the contract and one fake plugin, `standin`, live here. Of those four, `gragas check` today compares with a project's config only the rules bound at rung 0: for golangci-lint, for ast-grep (its rule files; a nested `sgconfig.yml` is not read), and for ESLint and the TypeScript compiler when the settings file's `sandbox` key names an adapter. Every other rule bound to a tool holds only where the project runs that tool with the files gragas placed, their rules left on; `check` doesn't look at whether they are left on, and says so when nothing it looks at names a placed file or the tool's config doesn't list it. A plugin that reads files beside a tool's config is given the ones git tracks. That needs the project to be the top folder of its git repository, with none of those files in a submodule; otherwise `gragas check` says that tool's rules were not checked, and why. A plugin proves itself with `gragas plugin test`. The design is in [the architecture](docs/architecture.md), section 4.1.

## Commands

Every command gragas has, from one registry. The full table, with where each runs and what it writes, is `docs/commands.md`.

<!-- commands:begin generated by gragas-docs from the command registry (task gen): edit the registry, not this table -->

| Command | What it does |
|---|---|
| `gragas validate` | Check a rulebook and list what is wrong in it |
| `gragas rule` | Add or change a rule, with its history. Takes new, edit, promote, demote, retire |
| `gragas bind` | Bind a rule to the tool entry that holds it |
| `gragas source` | Add a source a rule can cite. Takes new |
| `gragas decision` | Record a decision, with what it rejected. Takes new, govern |
| `gragas coverage` | List the rules bound to a tool and those bound to none |
| `gragas tools` | List the tools the rules bind to |
| `gragas plugin` | Prove, list, approve, add or upgrade a plugin, or say which contract this gragas speaks. Takes test, contract, list, approve, add, upgrade, record |
| `gragas explain` | Explain a rule or a tool entry by what is bound to it |
| `gragas verify` | Test that this project's own tool settings still hold the rules. Takes approve |
| `gragas query` | Answer one question about the rules, asked in SQL |
| `gragas schema` | List the tables and columns a query reads |
| `gragas tags` | Suggest, add or remove a tag of the project's pin. Takes add, remove |
| `gragas preset` | Write every tool's preset from the rulebook's bindings |
| `gragas docs` | Write the rulebook's pages for a docs site into a folder |
| `gragas explorer` | Write the explorer for this rulebook into a folder |
| `gragas handbook` | Read gragas's handbook |
| `gragas prove` | Run every rule's pairs through its tool and write the proof grid |
| `gragas release` | Write the rulebook's release folder and print its fingerprint. Takes tag, review |
| `gragas withdraw` | Withdraw a release that should not be used |
| `gragas archive` | Archive this rulebook in favour of another |
| `gragas init` | Set up a project or a rulebook |
| `gragas status` | Say what applies to this project and which versions are in play |
| `gragas check` | Check a project against its rules, or a rulebook against its gate |
| `gragas waive` | Waive a rule for a path, with a reason and an end date |
| `gragas baseline` | Record today's findings so only new ones fail |
| `gragas upgrade` | Move a project or a rulebook to a newer release |
| `gragas plan` | Show what a change of the pin or a new release would do |
| `gragas switch` | Move a project to another rulebook |
| `gragas raise` | Take the value of a rule that waits into force |
| `gragas leave` | Take what gragas wrote out of a project |
| `gragas fetch` | Fetch the rulebook release a project's pin or a rulebook's parent names |
| `gragas contract` | Check documents, read fields, write a fixture. Takes validate, fields, fixture |
| `gragas help` | Show the help of a command |
| `gragas version` | Say which build this is |
| `gragas journal` | List the runs that wrote, roll an interrupted one back or print how to restore. Takes list, recover, restore |
| `gragas cache` | List what gragas keeps in its cache or clear it. Takes list, clear |

<!-- commands:end -->

After `gragas init`, `upgrade` or `preset` writes files into `.gragas/presets`, add them to git, with the `git add` the run ends on, before `gragas check`: check holds a placed file only once git tracks it.

A project in a folder below its repository's root is set up and checked from that folder: run `gragas init` there and the install lines it prints. The globs of its rules count from that folder; a glob that names `.github` is meant from the repository's root, and `gragas check` names a rule with such a glob. A tool that needs a line in its config, as ESLint, the TypeScript compiler and ast-grep do, is served there too, and a tool gragas doesn't know to serve there is refused by name. No trial on a hosted runner has shown this yet for a tool that needs such a line.

## The checks

`task pre-push` runs the leak tier on the machine that pushes, and the pre-push hook runs it before every push: the one local check, kept local so private text is stopped before it is ever public. CI is the only proof of a change: `.github/workflows/test.yml` runs `go vet`, `go test` and the other checks on GitHub's hosted runners for the one combined pull request a change lands as, `.github/workflows/long-runs.yml` runs the nightly long runs (the suite on every system, race, shuffle, fuzz, the explorer in both engines, the scans, the release dry run), reports each red to one standing issue and holds nothing, and its extra checks `ci-release*` run the release tier each night, and a dispatch of it runs the tier at a branch head. Each check is a task of `Taskfile.yml`, in one of four tiers: `pre-commit` (the staged change reads and never rewrites, and holds no secret), `pre-push` (what leaves the machine is clean and the changed text well formed), `full` (every member the push leaves out, which `task landing`, a command a person can run, runs on a merged tree) and `release` (a fresh clone of the tag passes, with what only a release proves). A tier's wall time is judged against a number in `gate/budgets.yaml`, printed with each run, and this page does not repeat it. `docs/checks.md` has the setup, the tiers and the gate.

The shared Go plumbing, the lock and the atomic write, comes from public modules, such as `github.com/birdtable/go-files`.

## Development

To work on gragas you need Go, at the version `go.mod` names, and the pinned tools the preflight builds from `tools.yaml` (`task tools`). On Linux you also need tini.

tini is a minimal init, the one Docker's `--init` uses. gragas needs it on Linux because its tests that signal a process or a process group run inside a PID namespace (`unshare --pid`), where `go` is pid 1 and `go` reaps no orphan, so a test would see its orphan as a zombie. `internal/host/tool` is the package that needs it. Install it with `apt install tini`; on other distributions, install the package named tini. It is a development dependency only: people who use gragas never need it. `docs/checks.md` has the rest.

## Layout

| Path | Holds |
|---|---|
| `.gragas/pin.json` | the rulebook release gragas is held to (birdtable/rulebook), by its version; `task tools` places it in `.tools/releases`, held to `.gragas/pin-fingerprint` |
| `.gragas/systems` | the systems gragas builds for, which `gragas check` asks a build and a lint member of |
| `presets/` | the presets: written by hand, except the Go lint file presets/golangci-lint/golangci.yml, which is generated from the bindings of the pinned rulebook and presets/golangci-lint/settings.yml |
| `cmd/gragas/` | the CLI's entry point |
| `internal/` | the CLI's packages, in layers: `docs/layers.md` |
| `layers.yaml` | the CLI's layer table; `docs/layers.md` and `.golangci.yml` (with `presets/golangci-lint/golangci.yml` and `lint/project.yml`) are generated from it |
| `gate/` | the registry the checks and the landing read: members, budgets, baselines, verdicts |
| `gate/exemptions.json` | the rules gragas does not meet, each with the file whose change retires it; the full tier's `self-check` member is to run `gragas check` over gragas; today it runs nothing and judges nothing |

## Read next

- `docs/spec.md`: what the product does, and why.
- `docs/architecture.md`: how the program is built, and every decision behind it.
- `docs/checks.md`: setup, the checks, the stamps and the gate.
- `CONTRIBUTING.md`: how a change is made, for a person and for an agent.
