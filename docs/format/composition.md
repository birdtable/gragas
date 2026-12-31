---
type: spec
status: current
as-of: 2026-12-31
---

# A rulebook on a base

A rulebook may stand on one other, its base. Its `rulebook.json` names it under `base`, and says beside that how it differs; `gragas release` writes a release that holds the combined rules, so a project that follows it never reads the base (spec S4). [identity](identity.md) has the fields of `base`.

## Name the base

No command writes `base`. Write it into `rulebook.json`:

```text
"base": {"name": "std", "version": "1.4.0", "source": "https://example.com/std.git", "fingerprint": "t2:...", "publishers": ["acme"]}
```

Leave `fingerprint` empty where you don't have it: `gragas release --apply` is refused and shows the one the fetched release has. `gragas fetch --apply` in the rulebook brings the base's release into the releases cache. Only the direct base is fetched.

`publishers` is the yes to the base's checker code: each check of the base that a remaining rule binds is copied into the release, so it is refused, before anything is run or written, unless the list names its publisher. A base moved to a release with a check by a new publisher asks again, and a third layer names the publishers of every check it takes, whoever wrote it first. A project that follows the release says its own yes besides.

## The lines on its rules

| Line | Where | What it does |
|---|---|---|
| `take` | in `base` | Takes only the rules or subjects it names |
| `skip` | beside `base` | Leaves a rule out, with a reason |
| `change` | beside `base` | Gives a rule another value, with a reason |
| `level` | beside `base` | Says how loud a rule is in a project whose own lines say nothing of it; a quieter one states a reason |

A line holds for the whole rulebook and for good: one that names a folder or a last day is refused. A rule of the base is never edited in place and never rebound. Who wants another check for it leaves it out and writes an own rule in the own prefix. An own rule under an id or alias of the base is refused, retired ones too.

`release` runs no code of the base. A binding on a check of the base stands as the direct base's release has it in its proof: proven there, it is proven here; not proven there, it is not proven here either. `release` names the release it has such a proof from. The rulebook's own tested set asks nothing of such a binding, and `prove` leaves it out and says so. Its proof is over the versions the base was tested on: one the base has no cell for is written as not run, and where the base's set doesn't name the tool, the binding has no proof. So two things are refused that hold elsewhere: a `change` line that gives such a binding another value, and an own rule that binds a check of the base. Bind an own check instead. `take`, `skip`, `level` and `change` otherwise do what they do in a project's pin.

## What the release holds

- The base's rules that stay, a changed value written into the binding, and the own rules. A base rule says in `from` which rulebook it was born in, and `upgrade` and `check` decide by it whether a line of a project still names the rule it was written for ([a new id](ids.md#a-new-id)).
- A check of the base that a remaining rule binds, copied with its files. A row of `checkers.jsonl` written by hand with `from` is refused.
- `bases`: every layer below, as name, version and fingerprint; at most 7, none twice and none the rulebook itself.
- `differences.json`: each rule that differs from a base, with the rulebook whose lines made it differ.

The next release counts what moved here too. A rule that a line of `level` now builds quieter is a check that got looser, a major on a rule that is a must and not on trial, and a louder one is a minor. A layer under it at another version or fingerprint is a patch, a new one a minor and one gone a major, so a release is made where the base moved and no rule did.

`validate` reads the rulebook over its base from the releases cache, and `check` judges the rulebook's own lines.
