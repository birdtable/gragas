---
type: reference
status: current
as-of: 2026-12-22
---

# Adding a plugin and a tool

gragas runs a tool through a plugin. The rulebook holds the plugin, each machine's owner approves it, and each machine says where the tool is. This page is for the rulebook's owner and for a person who runs a project.

## Add the plugin to the rulebook

In the rulebook's folder, with `<folder>` the plugin's `<name>/<version>` folder:

```text
gragas plugin add <folder>            each file and the lock entry
gragas plugin add <folder> --apply    copy it and lock it in plugins/lock.json
```

Adding approves nothing. A later version comes with `gragas plugin upgrade <source> <name>`. In a project both are refused: its plugins are those of the rulebook it pins.

## Approve it on each machine

```text
gragas plugin approve <name>                                    what it is granted, and its digest
gragas plugin approve <name> --digest sha256:<digest> --apply   your yes
gragas plugin list                                              what the lock names, and what is approved
```

Read the grants before you say yes: a grant with no script hands the plugin the whole command line, and the screen says so. The approval is of those bytes, so a changed plugin needs a new one.

## Say where the tool is

Install the tool at the version the rulebook's tested set names. gragas installs no tool. Where it is not found on its own, name it in your settings file, per project:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/someone/project": {"golangci-lint@2.15.0": "/opt/golangci-lint/2.15.0/golangci-lint"}
  }
}
```

gragas starts no program below the project, not even one that the settings or the tools file names, directly or by a link. So a tool that runs on Node, such as ESLint, is installed in a folder of its own, outside every project, and named in `tool-paths`; the project's own copy in `node_modules` is for your own runs. It reads its configuration only behind the network block, so set `"sandbox": "netblock"` (the [settings reference](../../../../docs/settings.md) says where the block works).

Write the project's root as `pwd -P` prints it. The [settings reference](../../../../docs/settings.md) gives the order in which gragas looks, and the tools file for a tool that every project shares.

Then `gragas tools` lists each tool with its version and its plugin.

## Write or check a plugin

This part is for a plugin's author.

```text
gragas plugin --help               what the plugin commands are
gragas plugin contract             the plugin contract this gragas speaks
gragas plugin test <folder>        hold a bundle to the checks, approving nothing
gragas plugin record <folder> --op findings --fixture src/a.txt --apply
```

`test` runs the plugin's module on the interpreter. A project's check runs it with the compiler where the system allows it.

`record` runs the real tool through the approved plugin of that name and version, and files what the tool printed beside the bundle. It is the one of these that needs an approval.

## The calls of contract 4

A plugin is asked one thing at a time. A request is `{"contract": 4, "features": [], "op": …, "body": …}` and the answer is `{"ok": …}` or `{"error": {"code", "message", "path"}}`. The examples are of a made-up tool whose config is one rule name on each line, with `-name` for a rule that is off. Each shows the body and what stands under `ok`.

`entries`, what a config of the tool's sets:

```text
{"tool_version": "1.0.0", "target": "source", "have": [], "config": [{"path": "standin.conf", "data": {"text": "a error \n-d \n"}}]}
{"entries": [{"key": "a", "on": true, "severity": "error"}, {"key": "d", "on": false}]}
```

`plan`, what to run:

```text
{"tool_version": "1.0.0", "target": "source", "for": "run", "round": 0, "config": [], "have": [], "fixtures": ["a.go"]}
{"final": true, "steps": [{"kind": "run", "program": "standin", "argv": ["check", "a.go"]}]}
```

`findings`, what the run found:

```text
{"tool_version": "1.0.0", "config": [], "fixtures": ["a.go"], "have": [{"round": 0, "step": 0, "kind": "run", "exit": 0, "stdout": {"text": "a.go:12:k:one \n"}, "stderr": {"text": ""}, "cut": false, "files": []}]}
{"ran": true, "findings": [{"path": "a.go", "line": 12, "key": "k", "message": "one"}]}
```

`rank`, whether a value found is tighter or weaker than the rulebook's:

```text
{"tool_version": "1.0.0", "pairs": [{"key": "max", "aspect": "value", "preset": 500, "found": 300}]}
{"words": ["tighter"]}
```

`build`, the config files for the rulebook's entries, one set for each package. What the plugin cannot write it names in `not_done`:

```text
{"tool_version": "1.0.0", "packages": [{"folder": "", "tags": [], "entries": [{"key": "a", "target": "source", "severity": "error", "trial": false, "rules": ["r.a"], "files": [], "exempt": []}]}], …}
{"files": [{"path": "standin.conf", "text": "a error \n", "role": "built", "folder": ""}], "requires": [], "lines": [], "not_done": []}
```

`compare`, how the project's own config stands to the entries. The verdicts are `covered`, `stricter`, `weaker`, `extra` and `twice`:

```text
{"tool_version": "1.0.0", "packages": [the packages, as for build], "built": [the files build wrote], "own": [{"path": "standin.conf", "data": {"text": "-a \n"}}], "results": []}
{"lines": [{"file": "standin.conf", "line": 1, "end_line": 1, "rule": "r.a", "folders": [""], "verdict": "weaker", "ours": "error", "theirs": "off", "looser": true}], "missing": [], "unread": []}
```

`report`, how often each rule was found, read from the tool's own report:

```text
{"tool_version": "1.0.0", "root": "/r", "report": {"path": "out.txt", "data": {"text": "a.go:2:k:m \na.go:3:k:m \n"}}, "packages": [{"folder": "", "tags": [], "entries": [{"key": "k", "target": "source", "trial": false, "rules": ["r.k"], "files": [], "exempt": []}]}]}
{"counts": [{"path": "a.go", "rule": "r.k", "count": 2}], "unknown": []}
```

`comments`, the comments that switch a rule off:

```text
{"tool_version": "1.0.0", "files": [{"path": "a.go", "data": {"text": "x \n// standin-disable k \n"}}]}
{"comments": [{"path": "a.go", "line": 2, "end_line": 2, "keys": ["k"], "rules": [], "text": "// standin-disable k"}]}
```

## What can stop you

- The bundle is over the size limits, its manifest is refused, or the lock already holds that version with other bytes: nothing is written.
- The digest you type is not the bundle's: nothing is recorded.
- The tool answers another version than the one asked: it is passed over, and the not-found line names it.
- The tool, or a folder above it, can be changed by another account: it is not run.
