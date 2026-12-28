---
type: reference
status: current
as-of: 2026-12-22
---

# Proving a rulebook's rules

This page is for a rulebook's owner who wants to see that each rule's tool catches its bad example and passes its good one.

## The commands

In the rulebook's folder:

```text
gragas prove            the cases that would run, and the file
gragas prove --apply    run them and write proof/grid.json
gragas prove --show     the last grid, running nothing
```

Name rules or parts to prove only theirs, as in `gragas prove go.errors --apply`. The other rules' cells are kept, but a tool's examples share folders: the folders that hold an example of yours are run as a run of every rule makes them, and no other. The screen says what is left to prove, and a release asks for it: `gragas prove --apply`.

## The levels

`--level` is `isolated` or `sandboxed`, and `isolated` when you leave it out. Isolated runs the tool in a scratch folder with this account's files and the network. Sandboxed holds it behind the sandbox the settings file's `sandbox` key names (see the [settings reference](../../../../docs/settings.md)). Run `--level isolated` only on a rulebook you trust.

These kinds of tool run only when you type `--level`:

- one that loads packages from a folder of the project, such as `node_modules`;
- one whose plugin does not name the config files the tool runs as code.

An example that has the name of a config file the plugin does list is run sandboxed, whatever level you asked for.

## What you see

The dry run lists the cases, says how many cells are kept, names each tool this machine cannot run, and ends on the line to type. A rulebook with no example pair says "nothing to prove".

A run ends done when every cell passes or is reviewed. It ends on findings when a cell failed or was not run.

A cell is kept, and not run again, while its inputs have not changed; `--rerun` runs it again. The gragas build is not one of them: a later version runs a cell again only when it judges a verdict otherwise. A cell of a tool that is not run is kept as it stands, and the note says that its result is from an earlier run and was not checked again. `gragas check` compares each cell with the inputs of today, running no tool: one that differs is a finding, proof not run, and a tool it could not compare is named with why. `gragas release` leaves such a cell out of the release, and lists the binding it was of.

## "Not run"

A cell that reads "not run" proves nothing. Its reason is one of:

| Reason | What to do |
| --- | --- |
| no pair | give the binding a good and a bad example |
| tool missing | install the tool at the tested version ([plugins and tools](adding-a-plugin-and-a-tool.md)) |
| sandbox missing | set `"sandbox": "netblock"` (see the [settings reference](../../../../docs/settings.md)). An example that the run says is run sandboxed for its name needs it; for the others `--level isolated` does, on a rulebook you trust |
| limit hit | the run passed its deadline or memory limit |
| tool failed | the tool ended without an answer |

## What can stop you

- No tool the rulebook binds can be run here: not ready. `gragas tools` says which.
- Another run is open on the rulebook: busy. Let it finish.
- git is not named: set `programs.git` in the settings file.
