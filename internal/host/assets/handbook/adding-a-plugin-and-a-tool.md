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

```yaml
version: 1
tool-paths:
  /home/someone/project:
    golangci-lint@2.15.0: /opt/golangci-lint/2.15.0/golangci-lint
```

gragas starts no program below the project, not even one that the settings or the tools file names, directly or by a link. So a tool that runs on Node, such as ESLint, is installed in a folder of its own, outside every project, and named in `tool-paths`; the project's own copy in `node_modules` is for your own runs. It reads its configuration only behind the network block, so set `sandbox: netblock` (the [settings reference](../../../../docs/settings.md) says where the block works).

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

`record` runs the real tool through the approved plugin of that name and version, and files what the tool printed beside the bundle. It is the one of these that needs an approval.

## What can stop you

- The bundle is over the size limits, its manifest is refused, or the lock already holds that version with other bytes: nothing is written.
- The digest you type is not the bundle's: nothing is recorded.
- The tool answers another version than the one asked: it is passed over, and the not-found line names it.
- The tool, or a folder above it, can be changed by another account: it is not run.
