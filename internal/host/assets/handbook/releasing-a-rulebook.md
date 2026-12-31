---
type: reference
status: current
as-of: 2026-12-27
---

# Making and releasing a rulebook

This page takes a new rulebook, kept in tables, to its first tagged release.

## Before you start

Make the folder a git repository, and name git in your [settings file](../../../../docs/settings.md):

```json
{
  "version": 1,
  "programs": {"git": "/usr/bin/git"},
  "base-ref": "main"
}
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
git add rulebook.json history.jsonl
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

A must that is weakened makes the release a major, and a check of it that is looser, or that gragas can't compare with the old one, is such a weakening. Where the rule is on trial in both releases, a check like that is a minor.

What the release ships counts as a change too, also where no rule changed: a plugin, a guide or a checker's code. A guide or a checker's code that differs makes the release a patch at least. A plugin that moved to another version makes it the step its own number made, a new plugin a minor, one no longer shipped a major, and other contents under one version a patch. The plan and the changelog name each.

A file under `presets/` that a plugin builds its preset from is compared with the last release's too. One that is new, has other contents or is no longer shipped makes the release a minor at least, and the changelog names it by its path. gragas can't tell which way such a file moved.

## What can stop you

- git is not named: not ready. Set `programs.git`, or `GRAGAS_GIT`.
- The settings file, or a folder above it, can be written by another account: refused, naming it.
- `check` with no base ref: not ready. Set `base-ref`: once you have a remote, to its main branch.
- The release folder for that version is there already: refused. A release folder is written once.
- A tag of that name is there already: refused. A tag is never moved.
- git names no author for `release tag`: not ready.

A project then takes the release by the hash of its content ([pinning a release](pinning-a-release.md)).

## What a built checker is held to

`release` refuses a built checker when a file given to `--checkers` isn't in `checkers/<name>/` at the same path with the same bytes. Where that folder has a `dist`, every file of it must be given. Build the checker, prove it, and give `--checkers` its files as the checkout holds them. Tests and sources you leave out are fine.

It also refuses a checker while a binding that names it has no current passing proof, and names the rule. A binding at `off`, of a retired rule or judged by a review needs none. This writes the proof:

```text
gragas prove --apply
```

A row with `from` is held to neither of the two: its code is the other rulebook's.

## A checker that needs a review

Where `checker_second_reviewer` is true, `release` refuses a built checker until an owner who is not its publisher has reviewed its files. That owner reads the files, then runs this and gives their own name:

```text
gragas release review no-loops --checkers dist/checkers --reviewer ann --apply
```

The review counts for those bytes alone. The reviewer's name is a statement of whoever runs the command: gragas can't prove who read the code.

## Opening the explorer

The explorer shows a rulebook's rules in a browser. Run it in the rulebook's repo, or in a project that pins a release:

```text
gragas explorer --packaging standalone --out site
```

Then open `site/index.html`. It opens from the folder and needs no server.

- In a rulebook the rules are its own files, and every page says that they are unreleased. In a project they are those of the pinned release.
- `standalone` keeps its data in the page, and is meant for up to {{inline-data-limit}} of it. Over that it still writes the folder and says so in one line. Then give `--packaging iframe` or `element`, which keep the rows beside the page.
- For a site that serves the folder, give `--packaging iframe`, which keeps the data beside the page, or `--packaging element`, which has no page: load `gragas-element.js` with a module script and set `src` of `<gragas-explorer>` to the folder's URL, ending in `/`.
- A docs site or a portal mounts the explorer with a plugin instead of the script. Give `--packaging element`, serve the folder, and take the plugin into your site's build from `explorer/packages` in the engine's source, as it is on no package registry. It needs React 19.
- In a Docusaurus site, the docs plugin is one page: a component among the site's pages that returns `<DocsExplorer src="/rulebook/" history={useHistory()} />` from `@gragas/plugin-docs`, with `useHistory` from `@docusaurus/router`. A site that builds its own route table adds `docsRoute({ src: "/rulebook/" })` to it, which answers at `/standards/explorer`.
- In a portal with react-router 6, the portal plugin is one route, `/standards/*`, whose page returns `<PortalExplorer src="/rulebook/" base="/standards" location={useLocation()} navigate={useNavigate()} />` from `@gragas/plugin-portal`.
- Keep `NOTICES.txt` with the folder wherever you copy it.
- The next write replaces the files it made, also ones edited by hand, and names the edited ones. If another file is where one has to go, nothing is written.
