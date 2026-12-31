---
type: reference
status: current
as-of: 2026-11-19
---

# Pinning a rulebook release by its content hash

This page is for a project that uses a rulebook, and for the rulebook's owner. A rulebook release is not signed: there is [no release signing for v1](../../../../docs/reasons/release-pin-by-hash.md). A project pins a release by the hash of its content, the way `go.sum` pins a module, and the pin says that nothing changed since the person's yes.

## The first pin

- `init` fetches the release, computes the hash of its content, which is its fingerprint, and shows it in the plan with who vouches for it: the release's tag, or the person who typed it with `--content-hash`.
- Where the project's package manager installed the release, `init --installed <name>` reads it from that package. It asks the source for the release's tag and not for its files, and takes the package only if the tag states the hash its files have. If the tag states none and you gave `--content-hash`, `init` fetches the release, holds it to your hash and says that the package was not taken.
- The fingerprint is written to `.gragas/lock.json`, never to the pin, and only after a yes, which is recorded in the project's history, `.gragas/history.jsonl`. A release whose tag states none, with none typed, is not one a project is set up on.
- The lock is the only record of it. Where there is a pin and no lock, put `.gragas/lock.json` back as committed; only a project never locked runs `gragas init`. Until then no command reads the release.
- `gragas fetch --apply` brings the lock's release, and the pin's when it names another. A release whose content is not what the lock records, or what its tag states, ends "refused".

## An upgrade

- `upgrade` fetches the new release and shows its new fingerprint. Give the one its maintainer states with `--content-hash`, and a tree with another is refused.
- An `upgrade` to a release that is installed reads it from the package in the same way, and the plan says so.
- The lock changes only after a yes.
- A hash says that the content is the same as the content you said yes to. It does not say who published it.

## The withdrawn list

- The rulebook's own repository holds a list of withdrawn releases, `withdrawn.json` at its root. `fetch --apply` reads it unsigned, at the tip of the pinned source's default branch and over the fetch's own transport, and names the commit it read it at.
- When the list withdraws the pinned release, `fetch` warns with the reason and the date. A list that no longer withdraws a release this machine saw withdrawn is refused.
- When the list says that the rulebook is archived, `fetch` and `check` warn, and name the successor. gragas follows no successor by itself.
- When the source is out of reach, `fetch` uses the list the cache kept and says how old it is.
- `.gragas/state.json` records the last fetch and the releases it saw withdrawn. Git must not track the file: `init` and `upgrade --apply` write a `.gitignore` in `.gragas/`, which names it, where no such file is there, and never change one that is. Where yours does not name the state file, `init` prints the line to add. `check` holds a project pinned to a release to the list as this machine last read it into that file, and warns when the list names the release. When the file is missing, its last fetch is older than the `withdrawn-age` setting or dated after today, or git tracks it or whether it does is not known, `check` reads the list at the tip of the pin's source itself. A file that does not parse is "not checked", with no live read. When the list cannot be read, `check` says "withdrawn: not checked on this machine", and why. A rulebook's `fetch --apply` keeps its parent's list in its own `.gragas/state.json` the same way, and makes the day the last fetch only when it read the list live.
- A withdrawal warns at `status`, blocks an upgrade to the release it names, and refuses an `init` that chooses that release. It never changes anything by itself.
- `init` reads the list too, and the state file it writes holds it. Over a pin that names a withdrawn release already it warns, and so it does for an archived rulebook. When the source cannot be reached, it warns that the list was not read.
- A forged list can stop an `init` as it can an upgrade. A forged list can fake a withdrawal, and it can also hide one, so you can stay on a withdrawn release with no warning. Forging it takes the same access as replacing a release itself: a push to the rulebook's repository, or the transport.

## For the rulebook's owner

- `gragas release tag <folder> --apply` writes the release's content hash into the tag's message, on a `fingerprint:` line. Push the tag, and publish the hash on the rulebook's own channel with each release, so a project can compare it with what `init` shows before it says yes.
- No release key is made, kept or handed over.
- `gragas withdraw <release> --reason "<one sentence>" --apply --confirm <release>` adds the release, which must have its `v<release>` tag, to `withdrawn.json`, and a line to `history.jsonl`. Commit both and push them to the default branch: projects read the list there. A withdrawal is never taken back.
- `gragas archive <successor> --apply --confirm <this rulebook>` says in `withdrawn.json` that the rulebook takes no further changes and which rulebook takes its place. `rulebook.json` must pin a release of the successor, and `rulemap/<successor>.json` must have a row for each active rule: where it went, or `none` and why. Release first, with `--releases` and with `--previous`, the folder of the last release, so that the map is published, then push the list. A map is enough for a release, though no rule changed. An archive is never taken back or changed.
