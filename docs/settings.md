---
type: reference
status: current
as-of: 2026-12-30
---

# Settings

gragas reads its settings from four places, each over the ones after it: the flags, the
environment, the settings file, and the defaults (cli.config.1). `internal/config` is the one
reader, and the tables below are its own: a test fails when a key or variable in the code has no
row here, or a row says other words than the code.

## The file

The settings file is `$XDG_CONFIG_HOME/gragas/settings.json`, else
`$HOME/.config/gragas/settings.json`; on Windows, `gragas\settings.json` in `%LOCALAPPDATA%`
(else `%USERPROFILE%\AppData\Local`). A run with no usable home (unset, relative, not clean) is
not ready, even with an XDG variable set: the folders are go-files' appdirs, in its XDG layout on
macOS as on Linux. `--config <file>` names another file in its place, and
`GRAGAS_CONFIG` does when the flag is not given: the two ways to move it (cli.config.5). The
flag is read from the command line before the rest, since the settings decide how the run looks;
a relative path is from the working folder, and nothing after `--` counts. It is one JSON
object, in any layout and key order, with no comments and nothing after it:

```json
{
  "version": 1,
  "colour": "never",
  "programs": {"git": "/usr/bin/git"},
  "sandbox": "netblock",
  "netblock": {},
  "keep": "14d"
}
```

- **A missing file means the defaults.** A file `--config` or `GRAGAS_CONFIG` names that does
  not exist ends the run not ready, since a mistyped name should not quietly mean the defaults.
- **A `settings.yaml` in the config folder is refused**, alone or beside a `settings.json`, and so
  is one that `--config` or `GRAGAS_CONFIG` names: gragas does not read it, and the defaults, no
  sandbox and no names check, are not what it asks for. The refusal names the file and says to
  write what it says as JSON in `settings.json`, and to remove it. When `--config` or
  `GRAGAS_CONFIG` names another file, the config folder is not looked at.
- **The names member reads the owner's own file alone**. The repository's names
  gate, `gragas-names`, takes its list from the `names-file` key of the settings file the account's
  own home gives, `$HOME/.config/gragas/settings.json`, where the home is the system's record of the
  account and never the variable. It ends not ready (exit 4) when `GRAGAS_CONFIG` is
  set, when `HOME` (`%USERPROFILE%` on Windows) names another folder than the account's home (it says
  to unset it), when the system cannot say the account's home (a directory-service account that a
  build without cgo cannot look up; run it as an account the system holds), or when the variable that moves the config folder (`XDG_CONFIG_HOME`;
  `%LOCALAPPDATA%` on Windows) moves it from the folder the home alone gives: `$HOME/.config` is
  accepted, and so is a relative value, which is ignored. It says to unset the variable, never
  what it names. An environment the repository controls (a
  Taskfile's `env:`, a hook) could otherwise point it at a settings file of its own whose key names
  an empty list, and the gate would look and find nothing. A list that holds no name is not ready
  too, never a pass. Every other command keeps the variables.
- **A file that cannot be read ends the run failed**, never on the defaults (cli.config.10).
- **`version` is required.** This build reads version 1. A newer version ends not ready,
  naming both; an older one, or none, is refused (store.schemas.2).
- **An unknown key is refused** at its file and line, naming it and the keys there are. A key
  spelled in another case is told its spelling (cli.config.2).
- **A key is written once in a table.** A key written twice is refused at the line it is written
  again, naming the line before, even with the same value: a file that says two things is
  ambiguous, so neither is taken.
- **A path is absolute and clean**, in a key and in `GRAGAS_CONFIG` and `GRAGAS_NAMES_FILE`. So
  it never starts with a dash, never climbs with `..`, and prints on one line. One written as an
  address, with two slashes first and then an @, a colon or a ? where a host goes, or a ? after
  it, is refused, and the refusal does not show it.
- **A URL names no secret and no ssh option.** It holds no password, only an ssh URL names a
  user, and no host or user starts with a dash, which ssh would read as an option.
- **The file names programs gragas runs, so who may write it is checked** (A48,
  cli.config.12). It is read only when this account or root owns it and neither its group nor
  others can write it, and it is a regular file. On Windows, the Administrators group, which
  owns a file made from an elevated shell, counts as root. Otherwise the run is refused with the line
  that fixes it on the reader's system, such as `chmod go-w '/home/someone/.config/gragas/settings.json'`
  on Unix, or on Windows an `icacls` line such as
  `icacls C:\Users\someone\gragas\settings.json /remove:g "*S-1-1-0" /L`, after the line that turns
  inheritance off where the entry is inherited. The check is
  made on the open file, on every read. Every folder on the way to the file is judged first, as
  the programs gragas runs are, links on the way included. An account that can
  write a folder above the file could put another file at its name, so a file in a folder another
  account can write is refused, there or not, with the line that fixes that folder, such as
  `chmod go-w '/home/someone/.config/gragas'` on Unix and an `icacls` line on Windows. Where an account's umask leaves a folder it makes
  writable by its group (a umask of 002 and a group of its own make every `mkdir` 0775), each
  folder above the file is refused for a group of any size, because gragas cannot tell a group
  that holds only its owner from one that holds others. The walk goes from the top and a
  refusal names the first folder it stops at: `/home/someone/.config` before the gragas folder
  below it, and that one even where the gragas folder is not there. So run the line the refusal
  prints, and the next one if a second run names another folder; that is usually one or two
  lines. The tools file and the names file get the same check. The tools file gets it whether
  or not a settings file exists. On Windows the owner and the access list of the open file are
  read: an entry that lets this account write is its own, and an entry that lets another
  account or any group write, Users and Everyone among them, is refused. So a file made from an
  elevated shell in this account's own folders is read, and this account may also change it
  unelevated. On a system that gives no owner to read, a settings file that exists ends the
  run not ready, so the check fails closed.
- **A setting with several implementations names one, and takes its options in a table named
  after it** (cli.config.11): `"sandbox": "netblock"` with a `"netblock"` table. A table for an
  implementation that is not the one named is refused. This build has one sandbox and no options
  for it, so a key in its table is refused as unknown
  ([one-sandbox-adapter](reasons/one-sandbox-adapter.md)).

## Keys

| Key | Default | Holds | Refused when | Environment |
|---|---|---|---|---|
| `version` | none: it must be written | the settings file's version, 1 | missing, not a whole number, or below 1; a newer one is not ready, naming both versions |  |
| `language` | en | the language gragas speaks | not en, the one this build has |  |
| `colour` | auto | colour: auto, always or never. NO_COLOR, CLICOLOR_FORCE, CI and --no-color decide over it | not auto, always or never |  |
| `shell` | auto | the shell the lines to paste are written for: auto, posix, powershell, cmd or msys, in any case. auto is the shell gragas was started from on Windows, else posix | a value that is not auto or a name of the shells this build has, naming them | `GRAGAS_SHELL` |
| `programs` | none named | a table: the absolute path of git, ssh and credential | not a table, a key that is not one of the three, a path that is not absolute and clean, or an ssh or credential path that holds a single quote |  |
| `sandbox` | none | the sandboxed level's adapter: none or netblock, with its options in a table named after it | another value, naming the ones this build has |  |
| `netblock` | no options | the options of the sandbox netblock; this build has none | not a table, any key in it, or sandbox is not netblock |  |
| `tools` | the config folder's tools.json | the per-machine tools file, held to the same owner and mode as this file | a path that is not absolute and clean, or one to a file called tools.yaml |  |
| `tool-paths` | none | a table: per project root, written with no link in it (as pwd -P prints it; a root written through a link matches no project), a table of tool@version to the tool's absolute path | a root or path that is not absolute and clean, or a name that is not tool@version |  |
| `mirrors` | none | a table: a rulebook source to a mirror of it, each an absolute path or an https, ssh or file URL | a value that is neither, an https or ssh URL with no host, a URL with a password in it, a user on any but ssh, or a value, host or user that starts with a dash |  |
| `keep` | 30d | how long the closed runs of the journal and their copies are kept: a count of days (d) or hours (h) | not a whole number from 1 to 9999 followed by d or h |  |
| `withdrawn-age` | 7d | how old a project's last fetch may be before check and status read the withdrawn list from the source again: a count of days (d) | not a whole number from 1 to 9999 followed by d |  |
| `names-file` | none: the names check is skipped | the private file of names public text must not hold, one regular expression a line, or the SHA-256 of one name as 64 hexadecimal digits alone | a path that is not absolute and clean | `GRAGAS_NAMES_FILE` |
| `base-ref` | none: check in a rulebook is not ready, and check in a project compares nothing with a merge base, which in CI is a finding | the branch, tag or commit check, in a rulebook and in a project, holds HEAD's history against, by the merge base of the two, such as origin/main | a name git could read as an option or as more than one revision: empty, longer than 255 bytes, a space or control byte, one of \~^:?*[, a start of -, / or ., a .., @{, // or /., or an end of /, . or .lock | `GRAGAS_BASE_REF` |
| `mounts` | none: a disk mounted nosuid, or noexec without nosuid, is refused, and so is a FUSE disk mounted with allow_other and without default_permissions | a list of the folders root mounted a disk on for this machine, each the root of a mount itself, no link, and below no folder an account but root can change; a folder on such a disk is judged by its owners in place of refused, on Linux. A FUSE disk needs no entry for allow_other once it is mounted with default_permissions. The settings and tools files are read with GRAGAS_MOUNTS alone | not a list, or an entry that is not an absolute, clean path | `GRAGAS_MOUNTS` |

With a names list set, `<name>` stands for a listed name in what a command reports and says, and in
the plan it shows; what a plan writes is the same with the list and without. This is no promise that
each one is found: read a text before you publish it. A question gragas asks is said whole, as is
what `gragas plugin approve` shows and ends done on: a person approves what they read.

A line to type that would hold a listed name is not given: the command's help stands in its
place. Where a line `gragas journal restore` prints would hold one, it prints none and ends
without done; run without the list, they come whole. A line to add to a project that would hold
one keeps its label and place, and says why it is not there.

A `--json` document written while a names list is set says `"names_hidden": true` first: names on
your private list are hidden in this document; where one stood, the word or the whole value says
`<name>`. In a document that is a list, each entry says so. It does not say whether this one document was changed. With no list, or an empty one,
there is no such member.

A `--json` document of a run that started a tool without the network block, while the sandbox netblock is
set, holds `"ran_without_block"`: the names of those tools, in order, as `["lint-a", "lint-b"]`. In a
document that is a list, each entry holds it. With no such tool, or with the setting at none, there is
no such member.

`gragas check` reads `tools` and `tool-paths` to find the pinned linter it asks for the linter
set. `programs.git` names the git gragas runs, `keep` sets how long the journal's copies are
kept, and the sandbox netblock blocks the network of a sandboxed run. `mirrors` and
`programs.credential` are read and checked, and no command uses them yet.

With the sandbox netblock, these run behind the block, and are not run where this system can't set it
([The sandboxed level](checks.md#the-sandboxed-level)): each run that asks a tool its version, so a tool
that can't be asked there is not run at any level; a plugin's read that needs the block
([Which reads need the block](#which-reads-need-the-block)) or that reads the project's own files; a
`gragas plugin record` whose config needs it by the same rule, or with a fixture whose name the plugin
lists as a config file its tool runs as code; an example with such a name, at any level; a job of
`gragas verify` that has a folder linked into it, whose config needs the block by the rule of a read,
or has such a name, or whose tool's plugin doesn't list those names; and
`gragas prove --level sandboxed`. Every other run of a tool has no block, also with the setting on: any
other read or recording, every other job of `gragas verify`, and `gragas prove` with no `--level` or
with `--level isolated`. A tool that
runs without the block has your account's own rights, and the run says which did, once, above its last
line: `Ran without the network block, with your account's own rights: lint-a, lint-b.` The line goes by
what ran, so a tool whose run was refused is not in it, and one ended at its deadline is. A check that
takes a plugin's answers from the cache still runs the tool where the plugin's plan asks for it, and
names it. The line says nothing about the tools that ran behind the block. On macOS the block
is not whole yet, so don't count on it there for a tool you don't trust. On any system, don't count on
it on an account where a tool you don't trust has run without it: that tool could change what the
account owns, this settings file too.

An `https://` source is fetched with no login, so it works for a public repository. A rulebook in
a private repository is fetched in one of two ways:

- **From an `ssh://` source, with the version named.** `programs.ssh` names the ssh that fetches;
  without it such a source is not ready. The host's key must be in the account's
  `~/.ssh/known_hosts`; gragas adds none. That ssh may use the account's default key files, and
  its agent, when `SSH_AUTH_SOCK` names one. If only the agent holds the key, give `gragas init`
  the version with `--version`: listing the versions of a source does not ask the agent yet.
- **From a clone.** Clone the repository yourself and give the clone's folder, an absolute path,
  as the source.

`gragas upgrade` always lists the versions of the source. Where that fails, it says why and what
mends it, such as a host whose key isn't known. If only the agent holds the key, upgrade from a
clone:

1. Name an up-to-date clone's folder as `source` in the pin, and run `gragas upgrade`.
2. Put the `ssh://` source back.
3. Run `gragas fetch --apply`. Fetched releases are kept by source, so the new one is fetched
   once more, from the `ssh://` source. This works with the agent.

The `signing-key` key and the `signer` program are gone: gragas signs no rulebook release, since one is
pinned by its content hash ([release-pin-by-hash](reasons/release-pin-by-hash.md)).
A file that still holds either is refused, naming the key, why it is gone and the page that
gives the reason, so it is not read as a misspelling; remove the line.

## The tools file

The tools file says where each tool version lives on this machine (A8). It is
`<config>/gragas/tools.json`, or the file the `tools` key names. A person writes it, the way the
rulebook's gate shows; gragas never writes it and never installs a tool. It is one JSON object, as
the settings file is:

```json
{
  "version": 1,
  "tools": {
    "golangci-lint@2.15.0": "/opt/golangci-lint/2.15.0/golangci-lint",
    "eslint@10.16.0": "/home/me/tools/eslint/node_modules/.bin/eslint"
  }
}
```

- **It is read like the settings file.** Its owner and mode are checked on the open file, on every
  read, with a settings file or without (A48). A missing file means no tools. One that cannot be
  read ends the run failed. `version` is required, and this build reads version 1. A newer
  version ends the run not ready, naming both. An unknown key, a key in another case, a key
  written twice and a value of the wrong shape are each refused at the file and the line. A run
  that ends on the tools file carries nothing of either file.
- **A `tools.yaml` in the config folder is refused**, alone or beside a `tools.json`, and so is one
  that the `tools` key names: gragas does not read it, and no tools is not what it asks for. The
  refusal names the file and says to write what it says as JSON in `tools.json`. When the `tools`
  key names another file, the config folder is not looked at.
- **A tool is found in a fixed order** (A8): the path the settings' `tool-paths` give it for the
  project, then the tools file's line for it, the newest version there that the approved plugin's
  grant takes. The first of the two that holds a program is the one, and it ends the find. When it
  answers another version than its line in the tools file, it is refused; when it answers one the
  grant does not take, the run is not ready. A found program, and every folder above it, is held to
  the same owner and mode check before it is asked anything, whichever file named it.
- **gragas starts no program below the project**, not even one that the settings or the tools file
  names, directly or by a link. A commit can put a program there, so a pull request could choose what
  gragas runs. A tool the project has in its own `node_modules` is for your own runs. When no other
  is named, the not-found line says that it is there and that one outside the project has to be named.
- **A script is run by its interpreter.** When the plugin's grant names an interpreter, such as
  `node`, and the path leads to a script whose first line names that interpreter and no option,
  gragas runs the interpreter it finds on PATH with the script. Any other file is started as it is.
- **The PATH is the one gragas is started with**, and gragas starts nothing from a folder of it that
  its group or others can write, or that lies in the project. A hosted CI runner can set node up in
  such a folder. The refusal names the folder and why; [Plugins on CI and on a new
  machine](checks.md#plugins-on-ci-and-on-a-new-machine) shows the step a project's CI takes.

| Key | Default | Holds | Refused when |
|---|---|---|---|
| `version` | none | the tools file's version, 1 | missing, not a whole number, or below 1; a newer one is not ready, naming both versions |
| `tools` | none | a table: tool@version to the absolute path of that tool's program on this machine | not a table, a name that is not tool@version, or a path that is not absolute and clean |

### A node tool, with ESLint as the example

A project may hold its own ESLint, for its editor and its scripts. gragas needs one outside it:

1. Install it in a folder of its own, outside every project:
   `npm install --prefix /home/me/tools/eslint eslint@10.16.0`.
2. Name it in the settings file for the project, and turn the network block on, since the default
   of `sandbox` is none:

   ```json
   {
     "version": 1,
     "sandbox": "netblock",
     "tool-paths": {
       "/home/me/src/shop": {"eslint@10.16.0": "/home/me/tools/eslint/node_modules/.bin/eslint"}
     }
   }
   ```

   To name it for every project, write `eslint@10.16.0` and its path in the tools file instead.
   `gragas init --tools eslint` names the setting and this file when the setting isn't there yet and
   the block works on this machine. It says so on each run until the key is set, and changes
   no settings file. Any value of `sandbox`, none too, is your answer, and init then says nothing.
3. Keep what `eslint.config.js` imports, its plugins and shared configs, installed in the project.
   They are read from the project's `node_modules`; only the program comes from outside.

An `eslint.config.js` is code, so gragas reads it only behind the network block. Where gragas can't
block the network for a sandboxed run, it can't read an ESLint configuration at all. The block works
on Linux on amd64 and arm64, with Landlock on and a kernel that has its signal fix: kernel.org's
6.12.24, 6.13.12 and 6.14.3 or later in those series, and every release from 6.15. On macOS there is
a block too, and ESLint has run behind it with a project's config; other node tools have not been
tried there. On any other system, Windows included, there is none. gragas then says that this system
gives no block, or that this machine could not set it, and the tool is not run
([The sandboxed level](checks.md#the-sandboxed-level)).

Three things stop a node tool behind the block, and the refusal names each:

- **A shim in place of the script.** Some package managers write `node_modules/.bin/eslint` as a shell
  script. Name the package's own script, the file `node_modules/eslint/package.json` names under
  `bin`: `node_modules/eslint/bin/eslint.js` in the folder you installed it in.
- **A shim in place of node.** A version manager may put a script named `node` first on PATH. Put the
  folder of node's own program before it.
- **A script in place of a program.** Some npm packages ship a program and a small script that starts
  it, and `bin` names the script. When the plugin's grant names no interpreter, no script is started
  for that tool. Name the program: for agnix it is `agnix-binary`, beside the `agnix` script in the
  package's `bin` folder.

### Which reads need the block

A plugin's read of a tool's config runs behind the block of `sandbox` when one of these holds, and
needs no block when none does:

- **The plugin's manifest names a dependency folder** (`resolve_from`), which gragas links into the
  read's folder. The `tsc` plugin names `node_modules`, so its read needs the block for that link
  alone: its TypeScript config is stated as data. Nothing is linked, and the folder is no reason for
  the block, where the manifest says that its config loads no code (`config_loads_code: false`) and
  that the config's rules are files of their own: gragas reads those files itself. The other two
  reasons still hold, so this covers a config whose name ends in json, yml or yaml.
- **The manifest says the config can load code** (`config_loads_code: true`), or does not say. The
  `conftest` plugin says that it can. `golangci-lint` 2.0.0 does not say, so its read needs the block
  whatever the config is called.
- **The config's name does not end in json, yml or yaml.** `golangci-lint` states
  from 3.0.0 on that its config loads no code, so a YAML or JSON config needs no block and a TOML one
  does. A `gitleaks` plugin's read of `.gitleaks.toml` needs it too.

This is about a plugin's read. `gragas check` reads `.gitleaks.toml` with gragas's own reader, which
needs no block.

## Environment

| Variable | Default | Holds | Refused when |
|---|---|---|---|
| `GRAGAS_CONFIG` | the config folder's settings.json | the settings file, in place of the one in the config folder | a path that is not absolute and clean; a file it names that does not exist is not ready |
| `GRAGAS_NAMES_FILE` | unset: the names-file key, else no names check | the private names file, over the names-file key | a path that is not absolute and clean; a file that cannot be read, holds a bad pattern, or has a line that begins with 64 hexadecimal digits and holds more (such as a letter count) is not ready |
| `GRAGAS_BASE_REF` | unset: the base-ref key, else as that key's row says | the base ref check, in a rulebook and in a project, holds HEAD's history against, over the base-ref key | a name git could read as an option or as more than one revision: empty, longer than 255 bytes, a space or control byte, one of \~^:?*[, a start of -, / or ., a .., @{, // or /., or an end of /, . or .lock |
| `GRAGAS_GIT` | unset: the programs.git key, else no git | git's absolute path, over the programs.git key: how a CI runner names git, such as the one `command -v git` prints; gragas does not look for git on `PATH` | an empty value is unset; a path that is not absolute and clean is refused; a git that is unsafe to run is refused as programs.git's is |
| `GRAGAS_SHELL` | unset: the shell key, else auto | the shell the lines to paste are written for, over the shell key: auto, posix, powershell, cmd or msys, in any case | a value that is not auto or a name of the shells this build has, naming them |
| `GRAGAS_MOUNTS` | unset: the mounts key, else none | the folders root mounted a disk on for this machine, over the mounts key, in the system's list form (: on Unix); the one source the settings and tools files are read with | an empty entry, or an entry that is not an absolute path in its own clean form, named by its place in the list and never by its path; a folder that is no mount's root, a link, or below a folder an account but root can change refuses the run |
| `XDG_CONFIG_HOME` | $HOME/.config | the config folder's parent | never; a relative path is ignored |
| `XDG_STATE_HOME` | $HOME/.local/state | the state folder's parent: the lock and the run log | never; a relative path is ignored |
| `XDG_CACHE_HOME` | $HOME/.cache | the cache folder's parent | never; a relative path is ignored |
| `HOME` | unset: not ready | the home folder, which the folders are under when no XDG variable says (Unix and macOS) | unset, or a path that is not absolute and clean, or holds a control character: not ready |
| `USERPROFILE` | unset: not ready | the home folder on Windows, which the folders are under when LOCALAPPDATA is unset | unset, or a path that is not absolute and clean, or holds a control character: not ready |
| `LOCALAPPDATA` | %USERPROFILE%\AppData\Local | on Windows, the folders' parent: gragas\ in it, with State and Cache under that | never; a path that is not absolute is ignored |
| `SSH_AUTH_SOCK` | unset: no agent | the socket of the account's ssh agent, which the ssh of a fetch from an ssh:// source may ask | never; a path that is not absolute and clean, or holds a control character, is ignored |
| `CI` | unset | set to anything: plain output, no colour, banner or question | never |
| `NO_COLOR` | unset | set to anything: no colour, over the colour key | never |
| `CLICOLOR_FORCE` | unset | set to anything: colour even into a pipe, over the colour key; NO_COLOR wins | never |
| `TERM` | unset | `dumb`: no colour | never |
| `COLUMNS` | the terminal's own width, else 80 | the width, in digits, over the terminal's own; anything else is ignored | never |
| `ACCESSIBLE` | unset | set to anything: the accessible form, no colour | never |
| `COLORTERM` | unset | truecolor or 24bit: 24-bit colour where there is colour | never |
| `PATH` | unset: an enforcer is run with none | the PATH an enforcer tool is run with; gragas finds no tool by it | never |
| `LANG` | unset: an enforcer is run with none | the LANG an enforcer tool is run with: with PATH, the whole of its environment | never |

In a project with no CI file, `gragas init` prints the line that sets `GRAGAS_BASE_REF` for the shell
that runs `gragas check`, in that shell's form. The ref in it is the first of `origin/HEAD`,
`origin/main`, `origin/master`, `main` and `master` that has a merge base with HEAD; change it if your
branch merges into another. The line holds in that shell alone, and the `base-ref` key keeps the ref
for every project of yours. Neither has a default: `gragas check` compares with no ref it was not told.

## The files gragas keeps

Every path of gragas's own files is made by one function, `config.Path`, and every file gragas
keeps is a row of `config.Persisted`: the file, the command that writes it, whether it can be
rebuilt, and how a write lands (architecture 5.5). A test runs every command that writes over the
in-memory ports and fails on a written path the table does not hold.

The run log holds the words of each command as they were typed, but for a word that is an address
that may hold a login, which it leaves out. An address further on in a sentence, such as in a
reason, is kept as typed, so a login never belongs in one.

## A rulebook's and a project's settings

Two settings decide what an answer about rules holds, and a rulebook and a project may set them.
Each source is over the ones before it: gragas's own value, the rulebook's `rulebook` row, the
project's `.gragas/settings.json`, then the flag of the call. The one in force is kept with the
source it came from.

- `size_guard_tokens`, gragas's own 4000: the size guard of an answer, in tokens.
- `copy_threshold_rows`, gragas's own 300: the number of rows of a rulebook at which the store
  starts to keep a copy of it, for the commands that only read it. A call sets it with
  `gragas query --copy-threshold`. In CI no copy is read or kept.

A rulebook sets one in a column of that name in its `rulebook` row, and leaves out the ones it does not set. A project's file is one
JSON object on one line, such as `{"size_guard_tokens":2000}`. Each value is a whole number of 1 or more.
`agents_max_file_bytes`, the most bytes of the agent index and of each rule file for agents, is the
rulebook's alone: it is set in the `rulebook` row of `rulebook.json`, a release carries that row, and
left out it is gragas's own 4096.

A rulebook row naming a setting there is not is refused when the rulebook loads. In a project's file
such a name is a finding with the file, the name and the known names, printed by each command that
reads the file, and the rest of the file counts. A value of another kind or below 1 is refused, and
so is a file that is not one object on one line: gragas's own value does not stand in for it.

`gragas query` reads both settings and prints the file's findings. It holds its answer to the size
guard, counted as the rows' values at four characters to a token, and `--size-guard <tokens>` sets
the guard for one call. A cut answer says how many rows are left out and the command that gives the
next ones with `--offset`.

With `--hook` the guard counts everything that is printed, since a harness may hold the text to a fixed
length: the notes in front, the headings and group lines, the rows, the line that closes and, with
`--answer-at`, the JSON document with its escapes. A table is counted at no less than the width it can
be printed at. The answer is cut at a whole row, never to less than one, and its last line says how many
rows or rules are left out and the command that gives them.

## Known limits

- A refusal that a run ends on prints before the command runs, so `gragas --help` still prints
  with a broken file, and every command refuses.
