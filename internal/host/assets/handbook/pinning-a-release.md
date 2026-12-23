---
type: reference
status: current
as-of: 2026-11-19
---

# Pinning a rulebook release by its content hash

This page is for a project that uses a rulebook, and for the rulebook's owner. A rulebook release is not signed: there is [no release signing for v1](../../../../docs/reasons/release-pin-by-hash.md). A project pins a release by the hash of its content, the way `go.sum` pins a module, and the pin says that nothing changed since the person's yes.

## The first pin

- `init` fetches the release, computes the hash of its content and shows it in the plan.
- The hash is written to the pin only after a yes. An unpinned release is taken only with that yes, and the yes is recorded in the project's history, `.gragas/history.jsonl`.
- Where the pin names a version and no hash yet, `gragas fetch --apply` holds the release to what its tag states, the rulebook, the version and the fingerprint, before it prints the hash to write, and refuses one that differs. Where no tag states the fingerprint, it prints the hash and says that nothing was compared: compare it with the hash the rulebook's publisher gives.
- A release whose content does not hash to the pinned value is a mismatch, and the command ends "refused".

## An upgrade

- `upgrade` fetches the new release and shows its new hash as a re-pin.
- Nothing is re-pinned without a yes.
- A hash says that the content is the same as the content you said yes to. It does not say who published it.

## The withdrawn list

- The rulebook's own repository holds a list of withdrawn releases, `withdrawn.yaml` at its root. `fetch --apply` reads it unsigned, at the tip of the pinned source's default branch and over the fetch's own transport, and names the commit it read it at.
- When the list withdraws the pinned release, `fetch` warns with the reason and the date. A list that no longer withdraws a release this machine saw withdrawn is refused.
- When the source is out of reach, `fetch` uses the list the cache kept and says how old it is.
- `.gragas/state.json` records the last fetch and the releases it saw withdrawn. Git must not track the file: `init` and `upgrade --apply` write a `.gitignore` in `.gragas/`, which names it, where no such file is there, and never change one that is. Where yours does not name the state file, `init` prints the line to add. `check` holds a project pinned to a release to the list as this machine last read it into that file, and warns when the list names the release. When the file is missing, its last fetch is older than the `withdrawn-age` setting or dated after today, or git tracks it or whether it does is not known, `check` reads the list at the tip of the pin's source itself. A file that does not parse is "not checked", with no live read. When the list cannot be read, `check` says "withdrawn: not checked on this machine", and why. A rulebook's `fetch --apply` keeps its parent's list in its own `.gragas/state.json` the same way, and makes the day the last fetch only when it read the list live.
- A withdrawal warns at `status`, blocks an upgrade to the release it names, and refuses an `init` that chooses that release. It never changes anything by itself.
- `init` reads the list too, and the state file it writes holds it. Over a pin that names a withdrawn release already it warns, and so it does for an archived rulebook. When the source cannot be reached, it warns that the list was not read.
- A forged list can stop an `init` as it can an upgrade. A forged list can fake a withdrawal, and it can also hide one, so you can stay on a withdrawn release with no warning. Forging it takes the same access as replacing a release itself: a push to the rulebook's repository, or the transport.

## For the rulebook's owner

- `gragas release tag <folder> --apply` writes the release's content hash into the tag's message, on a `fingerprint:` line. Push the tag, and publish the hash on the rulebook's own channel with each release, so a project can compare it with what `init` shows before it says yes.
- No release key is made, kept or handed over.
- `gragas withdraw <release> --reason "<one sentence>" --apply --confirm <release>` adds the release, which must have its `v<release>` tag, to `withdrawn.yaml`, and a line to `history.jsonl`. Commit both and push them to the default branch: projects read the list there. A withdrawal is never taken back.
