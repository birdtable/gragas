---
type: reference
status: current
as-of: 2026-12-28
---

# Keeping a project current

This page is for a person who runs a project that uses a rulebook. The project's lock holds one release, and nothing moves until you say so.

## Move to a newer release

```text
gragas plan --to 1.2.0                what a move does to your rules, nothing written
gragas upgrade                        what would change, and nothing written
gragas upgrade --apply                move
gragas upgrade --to 1.2.0 --apply     move to the release you name
```

A project on GitHub Actions with no package manager can ask once a week by itself: `gragas init` prints the workflow for it.

The plan names the rules of your project that change, with each tool setting that is new, gone or set to something else, and says how many other rules do. It lists what the new releases ask you to do, and says how many of their actions are for those other rules. It lists the waivers that move or lose their rule, and the files that change. A placed file that someone edited stops the upgrade and is named, with the lines that would be lost.

Below the plan, `gragas upgrade` prints the lines of your own files that the new release asks for otherwise: the ones to add, each changed one over what it was, and the ones it asks for no more. It writes none of them. A place the rulebook declares and your pin doesn't name is in the plan, with the rules that wait for it.

## Move to another rulebook

```text
gragas switch globex 2.0.0 --from https://github.com/globex/rules.git \
  --content-hash t2:91c0...                 what each rule becomes, and nothing written
```

You name the release, the address its releases are read from and the content hash its publisher gives you. To move, run the same line with `--confirm globex --apply`. Without the name the run ends declined and says which one to type.

The plan has a line for each rule: kept, tighter, weaker, gone or new. It reads them from a rule map that either rulebook publishes toward the other. Where neither publishes one, it matches the rules by their tool settings and calls each match a guess.

With a rule map, a waiver or a baseline moves to the rule that takes the old one's place. A baseline of a rule that is gone is dropped. A waiver of such a rule stays in the pin, the plan lists it, and `gragas check` names it until you take it out. A guess moves neither of them.

A switch moves the project you run it in. Unlike an upgrade it moves none in a folder below, also none that follows the same rulebook: run it there too.

## Write the placed files again

Where a release places tool configs in the project, `gragas preset` writes one that is gone, and refuses one that someone changed.

```text
gragas preset --check    fail where a placed file differs
gragas preset --apply    write what is missing
```

## Change the project's tags

The pin's tags say what kind of program the project is, and so which rules apply. A bare `gragas tags` suggests the tags your files show and the pin does not hold, each with the file it is seen by, the number of rules that would begin to apply and the command that adds it. It writes nothing. It also names a tag of the pin that nothing shows any more.

`gragas tags add` and `gragas tags remove` change one tag, written `dimension:name`, from the tags the rulebook declares:

```text
gragas tags add <tag>                    the rules that would begin to apply
gragas tags add <tag> --apply            write the pin
gragas tags remove <tag> --apply         take it out
```

Where a part tag changes in a project of a release, the plan also writes the files that release places.

## Record an exception

A waiver is the team's record that a rule does not hold for a path until a date. It takes a reason, an owner and an expiry:

```text
gragas waive <rule-id> --path internal/legacy --reason "old code, rewritten in spring" \
  --waiver-owner platform --expiry 2027-03-31 --apply
```

A new `skip`, and a new `replaces` of an own rule, is listed by `gragas check` and not held to the merge base: put your own folder among the paths your project asks a review for.

No suppression is ever written into your code. The plan prints what each bound tool needs, for you to write.

## Count old findings down

A project that had findings before it took a rule records them once, by rule and file, so that only new ones are seen. Run your linter so that it writes a report, then give that report to gragas, which runs no linter and reads it through the tool's plugin.

```text
gragas baseline golangci-report.json
gragas baseline golangci-report.json --apply
gragas baseline golangci-report.json --check
```

The plan shows the rules of the subject bugs first, and `--apply` writes `.gragas/baseline.jsonl`. A count only goes down: a report with fewer findings makes the record smaller, and one with more is refused. `--new-rules` takes in the findings of rules counted for the first time, and `--moved` those of a moved file. `--check` writes nothing and ends with findings where the report holds more than the record, so run it in your pipeline after the linter. `gragas check` counts no findings.
