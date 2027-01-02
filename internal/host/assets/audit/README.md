# The tables gragas check reads

These files are read by core/api. JSON holds no comments, so what each part means
and where it comes from is written here.

## `ci_words.json`

### The file

```text
What gragas looks for in a project's own CI, hook, task and script files.
core/api reads it (ci_words.go). A file that cannot be read, or that lacks a
list, leaves what needs it not judged.
```

### `shell_settings`

```text
Variables that change how make, a shell or a package manager runs what it is
given.
```

### `make_settings`

```text
Those a Makefile's own assignment may not name.
```

### `go_path_places`

```text
Variables that say where GOPATH is.
```

### `go_path_lines`

```text
The usual lines of a Go project that add the folder of its programs to PATH.
```

### `own_writes`

```text
The lines init's own workflow writes to GITHUB_ENV or GITHUB_PATH.
```

### `script_linters`

```text
The programs that lint a project's JavaScript. A gate step that runs one
counts as the lint of the project's own scripts.
```

### `script_interpreters`

```text
The programs that run scripts of a language gragas does not read. A gate
step that names one, or a hook or script whose first line names one, is not
read as a shell script, whatever the name ends in. A version after the name,
as in python3.12, is left off.
```

### `go_checkers`

```text
The programs a gate may start through go run or go tool that check the
project and start nothing of it. A step that starts another one this way is
not followed.
```

### `program_ends`

```text
What a program's file name may end in besides its name.
```

### `hook_first_line`

```text
The first line of a hook init prints.
```

### `workflow`

```text
The whole GitHub workflow init prints, for a project at its repository's root,
one text a line. docs/checks.md holds the same text. A person types the two
places in < >.
```

### `shared_job` and `upgrade_workflow`

```text
The whole GitHub workflow init prints beside it, one text a line, for a project
that no package manager tells of a newer release. Its line in { } stands for the
lines of `workflow` from the first of shared_job up to the second, so both
workflows install gragas by one text. docs/checks.md holds the whole.
```

## `readers.json`

### The rows

```text
The tool configs gragas check reads: for each tool, the files
its config may be in at a repository's root (the first that is there is
read; a file the reader's parser cannot read is not checked, never passed) and the kind of read. A kind is one the audit context has a reader for:
  entries     a key is an entry of the config that must be on; the entries
              are the tool's plugin's answer
  toml-keys   a key of a TOML document
  task-names  a key is a task the file must define
  yaml-keys   a key of a release tool's YAML file; a repo with no such file
              has no finding, the tool being its own choice
              Where the pinned release holds a plugin of the tool that
              names its config, the plugin judges and the row does not
  os-files    the Go files that name an operating system, outside the folders
              a product spares (none, with no host layer); host is the key of
              the config whose list spares those folders
  os-boundary a platform library's Go files, in the units its rule is judged
              in: each package builds for linux, darwin and windows, what a
              file that names a system defines is defined for each, and no
              exported identifier has a system's type
  no-config   the tool takes no config file: the row names no file, and check
              says of its rules that there is nothing to compare, as not
              checked, never as held
              Where the pinned release holds a plugin of the tool that
              reads its settings, from the file it places or from a config
              it names, the plugin judges and the row does not
An os-files or os-boundary row may hold slots, the keys of the config's
lists of files that only a project of the kind slot_kind spares, and gives
both or neither: os-files finds a spared one when no unit declares the kind,
os-boundary one left at "$all" when a unit does, and each finds a folder or
file a slot spares in a unit that does not declare it. A tool has two rows only
when each is of these kinds, and never two of one kind.
A row may hold counted: what the repository count reads of the tool, which
the tool's plugin gives in its manifest's counted. exclusions
are the key paths, from the config's root, of the lists whose every item
excludes code from the tool; loosening is each value, at its key path, that
excludes more than the tool's default: with unless, when it is there and is
anything but the default, a value with no text (a mapping, a float) too;
with values, when its text is one of them, which is right only for a tool
that reads a value as its exact text. A value's text is
a string as it is, true or false, an integer in decimal, or a list as
[a, b]; a null or an absent key counts nothing and is no error. directive is
the word of a Go comment, // then the word, that silences it at its line.
directives are a tool's ignore comments in other files, each counted by its
kind wherever its words stand in the text after one of after (line is the
start of a line, any is anything), in a file whose name matches files. Each
place counts, but the words of a form read after any count once a line for
its kind, as the tool passes over the line. A
row of the kind count-only only counts: its tool's config is not judged by
it, and files are read for their counted keys alone.
fold_keys says the tool reads a config's keys without their case: each step
of a path then matches a key in any case, and two keys of one mapping that
differ only in case are a loosening row. The row holds them
until the plugin is read, in the manifest's shape and
limits.

A row may hold rule_files: the files are then a project config that names
the folders of the tool's rule files (dirs), each file read on its own by
the plugin under the name `as`, and each rule compared with its binding, not
only looked for. ext is the file name endings the tool reads; utils the key
of the folders of rules a rule may refer to; unsure the keys that change what
a rule is run on, with which no rule is said to be held.

The order is the order the tools are reported in. The core names no tool;
this is the one place that does.

shown_in_folders, beside folders, lists the tools of folders whose paths a run
on a hosted runner has shown counted right in a project in a folder.
```

### golangci-lint

```text
golangci-lint 2.15.0 finds its config through viper 1.12.0, built without
the finder tag: in a folder it takes .golangci with the first of viper's
extensions that is there, in this order. The check reads the
file the tool would; one it cannot parse as the tool does is not checked.
```

### golangci-lint: `kind`

```text
golangci-lint's plugin names and judges its config; the row only
counts, in these files.
```

### golangci-lint: `counted`

```text
golangci-lint's exclusion lists and its //nolint, as read from
golangci-lint 2.15.0's own source. linters.exclusions
rules and paths and formatters.exclusions paths each drop what an item
names; each word of linters.exclusions.presets adds exclusion rules of its
own (comments, std-error-handling, common-false-positives, legacy). The v1
keys under issues and run are none of 2.15.0's (a version-2 config has no
such key), and stay counted until the reader says which version it reads:
a row on a dead key is the safe side. Each
loosening is written as unless the tool's default, since 2.15.0 decodes
its config through viper with weak typing (0, "f" and "" are false, 0.0
and "0x0" are 0, and generated runs lax for any word but strict and
disable): any other value is a row, a tighter one too, the safe side.
  linters.exclusions.generated      strict is the default; lax takes more
                                    files as generated
  linters.exclusions.paths-except   keeps only the files it names, so a
                                    list there is one row, its whole value,
                                    and any change to it is a new row
  run.tests                         false drops every test file
  run.issues-exit-code              0 passes a run that has findings
  issues.new                        true keeps only findings in changed lines
  issues.new-from-rev, -merge-base, -patch, any value: the same, from a
                                    revision, the merge base or a patch
The formatters' generated already defaults to lax, so it counts nothing.
viper 1.12.0, which 2.15.0 reads its config through, lower-cases every
key it reads (insensitiviseMap), so Run: {Tests: false} is run.tests.
```

### golangci-lint: `comment_lists`

```text
golangci-lint 2.15.0 takes names only after "nolint:", in any case:
https://github.com/golangci/golangci-lint/blob/v2.15.0/pkg/result/processors/nolint_filter.go
```

### golangci-lint: `sets`

```text
Which linters golangci-lint 2.15.0 runs: the set linters.default names
(standard when absent), with linters.enable added and linters.disable
taken out, by exact name. A linter that ran at the merge base and does
not at head is a finding. all holds every name, so its list only says
which to look for: the names of `golangci-lint linters --json` of 2.15.0.
fast has no list here, so what it runs cannot be told, and a change that
turns on it is not ready.
```

### tsc

```text
tsc reads tsconfig.json, the one file its plugin reads (it runs tsc
--showConfig on it). A tsconfig that extends another file is not checked,
never passed: the plugin places only the one file and refuses the rest.
tsc's and gitleaks' config is named and judged by their plugins, so
their rows only count.
```

### tsc: `counted`

```text
TypeScript 6.0.3, src/compiler/scanner.ts: @ts-ignore and
@ts-expect-error after // or ///, or on the last line of a block
comment. parser.ts takes @ts-nocheck as a // pragma of the file's first
comments, in any case. Wider than the tool: no lexer, so one in a string
or inside another comment counts, and four slashes count.
```

### eslint: `counted`

```text
ESLint 10.16.0, lib/shared/directives.js and source-code.js: a comment
whose first word is one of these; a line comment only the two -line
ones. In a .vue or .svelte template <!-- too, by their plugins, whose
own rules are not read here. Wider than the tool: no lexer, so one in a
string or inside another comment counts.
```

### eslint: `comment_lists`

```text
https://eslint.org/docs/latest/use/configure/rules
```

### go

```text
go vet takes no config file, so nothing of a project is read for it.
```

### ast-grep

```text
ast-grep's config and rule files are read by its plugin, whose manifest
names them, so this row reads none. The plugin does not read a file's
ast-grep-ignore comments: they are only counted.
```

### ast-grep: `counted`

```text
ast-grep 0.51.0, crates/config/src/combined.rs: a comment whose first
letters are ast-grep-ignore. Wider than the tool: no lexer.
```

### ast-grep: `nested_patterns`

```text
ast-grep leaves out what these match, in any folder:
https://ast-grep.github.io/reference/cli/scan.html. Not read: --globs,
git's own exclude files. Each file is asked apart, so what a nested "!"
line takes back is asked for too, once more than needed.
```

### ast-grep: `comment_lists`

```text
Without the colon every rule is silenced:
https://ast-grep.github.io/guide/project/severity.html
```

### conftest

```text
Conftest reads its config through viper, as a file named conftest with any
of viper's extensions in the folder it runs in, and only conftest.toml is
read here: with any other there, its rules are not checked, since viper
takes conftest.json before conftest.toml (viper v1.21.0, which conftest
v0.71.1 requires: searchInPath in file.go, over SupportedExts). Its rules are
the deny, violation and warn rules of the policy folders the config names,
policy when there is none, so they are read with or without a config.
```

### gitleaks: `counted`

```text
gitleaks 8.30.1, detect/detect.go: a finding whose line holds the words
is skipped, in any file. A form that reads any file passes over a file
with a NUL byte, which is binary.
```

### gitleaks: `kind`

```text
The colon is written as its JSON escape: written plain, these two lines would count.
```

### gitleaks: `ignore_files`

```text
gitleaks 8.30.1, cmd/root.go: .gitleaksignore is read at the folder it
runs in and at the source it scans; detect/detect.go: each line but a
blank one and a # comment is the fingerprint of a finding to pass over.
```

### gitleaks: `ignore_flags`

```text
gitleaks 8.30.1, cmd/root.go: each of these, in either form, has it
read another list of findings to pass over.
Not read: included task files, scripts a hook calls, `args:` of a
pre-commit config, an action's env, untracked hooks.
Limits: a waiver at lefthook.yml also clears a later ignore line for a
secret in lefthook.yml; a folder's waiver covers files added there
later.
```

### prettier

```text
Ignore files of patterns, each written as git writes .gitignore. Lychee's
.lycheeignore holds expressions over links, so it is not read here.
https://prettier.io/docs/ignore: both, in the folder it runs in.
```

### stylelint

```text
https://stylelint.io/user-guide/ignore-code: in the folder it runs in.
```

### html-validate

```text
https://html-validate.org/usage/: the file of a folder and of those above.
```

### gragas

```text
The file-name and build-line half of arch.ports.24, which no linter reads:
it lists the Go files that name an operating system
outside the folders golangci-lint's os-host row spares (none in a product
with no host layer), so the config is golangci-lint's, found as above. A gragas
row's kind is a check gragas computes itself, which a check row with
tool gragas names. Its files are golangci-lint's: edit that
row, and this one with it (internal/gragas_readers_test.go holds them one).
```

### gragas

```text
A platform library's boundary, read from the same config: the slots are
os-files', seen from the other side.
```

## `tiers.json`

### `in_play`

```text
The tier contract gragas check reads: the four tiers a
repository's Taskfile must have, what each holds, the
land job's task, and the rule each kind of finding cites. The check reads the Taskfile and the pre-push hook
file; it runs no tier, keeps no stamp and reads no time budget. A member is
held by a command of the tier's cmds: that carries every word of `all` and,
when `any` is there, one of its words. `tree` says the command starts a
process tree, so it needs a `timeout:`; `per_system` asks one command for
each system the repository declares in .gragas/systems; `flag` is a word the
command must carry. `example` is the cmds entries a finding prints to be pasted, each counted by the audit;
`near` is the words of a command a person may take for the member, which never holds it. `get` is where the member's program is got, said when no command holds it. A command counts only when go-task runs it on every host and
its failure fails the tier: a mapping with a key beyond cmd, timeout, silent, set,
shopt and vars (ignore_error, platforms, if, for, defer, task, env) holds nothing,
and a tier task with ignore_error, platforms, if, status, sources or generates is
a finding of the runs rule; so is set: n or noexec on a member, a tier task or the
file, which makes go-task's shell read each command and run none. Release holds what only a release proves, which no rule
names yet, so its members are empty: the task must exist. A tier that is `whole` runs every member whole:
a status: guarded by CLI_FORCE (the declared skip the commit and the push may hold) is no excuse there, and
a status:, sources: or generates: is ignored only where the tier task itself refuses to run without --force.
A tier that is `staged` (the commit tier alone) also excuses one shape of skip, a status: that is the guard, then
a test that none of the task's own `vars: INPUTS` is staged, and nothing after it.
A task a tier calls is a member that is Linux-only by design when its own `platforms:` lists linux
and its own `vars: PLATFORMS_WHY` is a literal that says why: its own `platforms:` is then no skip, in every
tier, and only when every member of the tier that its commands carry is listed here as `linux_only: true`
(a task that holds go vet, say, is not excused by saying why; no member is listed yet, so the process-signalling
task, which holds none, is the one excused). The `platforms:` of its commands and of the
tasks it calls stay findings. Without the reason, without linux or with a "!" entry, it stays a finding.
The contract is in play where one of these files is at the root of the repository: the members below are Go's, so
a tree with none of them gets no finding, and one row that says which rules gragas does not check there.
```

### `wrappers`

```text
The programs a hook may exec in front of a call, each running what follows its --.
```

### `wrapper_words`

```text
What a wrapper's call may carry before its --, each passing the program's
failing on: words taken as they stand, and options that take a value. Any
other word leaves the hook not held.
```

### `wired`

```text
Where gragas check looks for the hook and CI lines the project form of init
prints, under the repository's root and under the folder that holds .gragas/.
Each is a file, or a folder and a name pattern. A file is read for the line
alone. A hook manager's config stands for both hooks.
```

### `land`

```text
The land job: the task the lander runs on the merged tree before main. It calls pre-push and
then full, each as one of its cmds with no key beyond task, silent and timeout (no vars, which reach every
member and can turn a member's skip on), so the hook's list is a declared subset
of the land job's and every member of both runs before main. A land task that is missing, skips, or leaves
out or reorders a call is a finding of the land rule. So is a cmd or a dep of it that is none of the calls: what
only the land job runs is in no tier. So is a land task no job of a workflow in .github/workflows runs for
every change; where gragas cannot read what runs it, that is a not-checked row.
```

### `taskfiles`

```text
The words a member that reads gotestsum's count carries: a shell grep for EMPTY or DONE 0 tests, or a count reader called
as tests count, as gragas-dev's was until gragas's own members moved to hatch tests.
A tests member may also be hatch tests, which judges an empty run itself; the empty rule reads
gotestsum's members alone, so whether hatch tests's --red-when names none-ran is not read yet.
The file names go-task looks for in a folder an include names, in its order: DefaultTaskfiles of go-task
v3.54.0 (taskfile/taskfile.go), the version tools/task/go.mod pins. An include is resolved from the including
file's folder alone, and one whose path is not exactly one of these under it is a could-not-run row.
```

### `platform_only`

```text
The system a task that is declared for one system by design (above) names in its `platforms:`; the audit names
no system itself, so this row is where the rule states it.
```

### pre-commit: `unformatted`

```text
Only a command that ends red on an unformatted file holds it. These are read by their flags.
```

### full

```text
full holds what the push leaves out: the land job runs it after pre-push, before main.
```

### full: `example`

```text
one command: each run has its own log, outside the tree, and no log is red
```

## `systems.json`

### `systems`

```text
The Go GOOS/GOARCH pairs a repository may declare in .gragas/systems
from `go tool dist list` of Go 1.27; data, never asked of the
toolchain at run time. An entry not here is a finding.
```
