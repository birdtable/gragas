---
type: board
status: current
as-of: 2026-12-30
---

# Verify

`gragas verify` runs the example pairs of the rulebook and of the project's own rules through the project's own tools and settings, only when a person asks. It asks the rules, active or on trial, the rulebook's and the project's own, that apply somewhere in the project under its parts, takes and skips, as `check` does; with none bound to a tool it says there is nothing to verify. It reads no source of the project and writes nothing in it. A rule holds, doesn't hold, or is not checked, and a rule nothing ran is never counted as holding.

```text
verify

Tools
  tool           version  run
  golangci-lint  2.1.0    sandboxed

Rules
  rule         answer        why
  go.errors.1  holds
  go.errors.2  doesn't hold  .golangci.yml: errcheck
  go.errors.3  not checked   a reader judges it, not a tool

  findings   of 3 rules: 1 hold, 1 do not, 1 not checked
    gragas explain go.errors.2
```

Ends: findings, exit 1.
Answered by: nothing. `--json` gives the same answer as one document.

```text
verify

Tools
  tool           version  run
  golangci-lint           not ready: golangci-lint >=2.1.0 is not found,
                          tried <places>, so the step is not ready. Install
                          golangci-lint at a version inside >=2.1.0, or name it
                          under tool-paths in the settings file or in the tools
                          file

Rules
  rule         answer       why
  go.errors.1  not checked  golangci-lint is not ready: golangci-lint >=2.1.0
                            is not found, tried <places>, so the step is not
                            ready. Install golangci-lint at a version inside
                            >=2.1.0, or name it under tool-paths in the settings
                            file or in the tools file

  not ready   of 1 rule: 0 hold, 0 do not, 1 not checked
    gragas tools
```

Ends: not ready, exit 4.
Answered by: nothing.

```text
verify

  refused   verify tests a project's tool settings, and this folder holds a
            rulebook, whose examples prove tests
    gragas prove
```

Ends: refused, exit 5.
Answered by: nothing.

A claim is a line of the pin that says another tool holds a rule. With a command, verify asks it too, and runs it only after a person said yes to it on this machine.

```text
verify

Claims
  rule           claimed by  answer       why
  acme.errors.5  ktlint no-x  not checked  its command is not approved

  not ready   of 1 claim: 0 proven, 0 claimed alone, 1 not checked
    gragas verify approve
```

Ends: not ready, exit 4.
Answered by: `gragas verify approve`, which shows the command.

```text
verify approve

"acme.errors.5"
  rule       "..."
  claimed by "ktlint" "no-x"
  project    "<project>"
  program    "<places>/ktlint"
  command    ["ktlint", "{file}"]
  in         []
  files      []
  examples   1
  digest     command-sha256:<digest>

  Nothing was written. To record it, add --apply.
  done   nothing was recorded yet: read each command whole, and approve the
         digest of one you would run
    gragas verify approve --digest command-sha256:<digest> --apply
```

Ends: done, exit 0.
Answered by: the line it names, with `--apply`.

A binding that names no example pair or no path, or whose pair did not load, leaves its rule not checked, with why, and doesn't by itself end the run not ready. While another run writes in the project, verify ends busy.

Where a plugin refuses what it is given, a config of the project or an example, or fails to read it, the rules it ran for are not checked, with what it said, the other tools' rules are still answered, and the run ends not ready. An example refused beside others costs its own rule alone.

A rule that doesn't hold names, by its path in the repository, every config file the run gave the tool, since which of them holds the setting isn't told. A rule weakened so that it still refuses the bad example can't be seen by an example pair.

The level a tool was run at, the lowest where its examples ran at two, stands on the screen and in the document, and in no file. On macOS the block is not whole yet, so don't count on it for a tool you don't trust.
