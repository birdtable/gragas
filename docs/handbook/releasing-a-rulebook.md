---
type: reference
status: current
as-of: 2026-12-22
---

# Making and releasing a rulebook

This page takes a new rulebook, kept in tables, to its first tagged release.

## Before you start

Make the folder a git repository, and name git in your [settings file](../settings.md):

```yaml
version: 1
programs:
  git: /usr/bin/git
base-ref: main
```

Every command that writes is a dry run until you add `--apply`. The dry run shows the plan and ends on the line to type.

## The commands

```text
gragas init --kind rulebook --name my-rules --owner me --apply
gragas rule new --concern base.style --statement "Wrap errors." --strength must --apply
gragas validate
git add <the files init and rule new wrote>
git commit -m "first rules"
gragas check
gragas release --releases ../releases --apply
gragas release tag ../releases/1.0.0 --apply
git add rulebook.jsonl history.jsonl
git commit -m "release 1.0.0"
git push origin HEAD v1.0.0
```

## What you see

- `init` writes the table files, `.gitattributes` and `history.jsonl`, and asks you to have git ignore `.gragas/state.json`.
- `rule new` adds a draft rule, `base.style.1`, with the status proposed.
- `validate` and `check` end done, with their counts of findings.
- `release` shows the version, the changelog, the proof and the fingerprint. It writes the release folder, `1.0.0` under the releases folder, and records the version and the tested set in the rulebook. It makes no commit.
- `release tag` stores that folder as one commit and the tag `v1.0.0`. It moves no branch and pushes nothing.

For the next release, give `--previous` the folder of the last one; gragas computes the version.

## What can stop you

- git is not named: not ready. Set `programs.git`, or `GRAGAS_GIT`.
- The settings file, or a folder above it, can be written by another account: refused, naming it.
- `check` with no base ref: not ready. Set `base-ref`: once you have a remote, to its main branch.
- The release folder for that version is there already: refused. A release folder is written once.
- A tag of that name is there already: refused. A tag is never moved.
- git names no author for `release tag`: not ready.

A project then takes the release by the hash of its content ([pinning a release](pinning-a-release.md)).
