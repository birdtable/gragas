---
type: reference
status: current
as-of: 2026-12-31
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

## Take a rule that waits into force

An upgrade turns no build red and loosens none. A new rule waits at report, and a rule that got stricter or looser keeps the value it had. The plan lists them under "Rules that wait", and the lock keeps both values. Take the one that waits, a rule at a time:

```text
gragas raise <rule>            what the waiting value changes, and nothing written
gragas raise <rule> --apply    take it, and write the placed files again
```

A rule of which nothing waits is refused.

## Move to another rulebook

```text
gragas switch globex 2.0.0 --from https://github.com/globex/rules.git \
  --content-hash t2:91c0...                 what each rule becomes, and nothing written
```

You name the release, the address its releases are read from and the content hash its publisher gives you. To move, run the same line with `--confirm globex --apply`. Without the name the run ends declined and says which one to type.

The plan says what each rule becomes, which checks you lose, keep at a lower level or gain, and which of your decisions find no new rule. It reads this from a rule map that either rulebook publishes toward the other. Where neither publishes one, gragas pairs no rule. It names the new rules that use the same linter setting, and that is a hint alone.

You can pair rules yourself with `--same old=new`, once for each pair. The plan shows both texts before you confirm.

With a pair, what you decided about the old rule counts for the new one, and your lines stay as written. A line is written anew only where the new rulebook uses its number for another rule. A line that gragas cannot write anew is refused by name, and you change it. A baseline of a rule that the map marks as gone is dropped. A waiver of such a rule stays in the pin, the plan lists it, and `gragas check` names it until you take it out.

A switch moves the project you run it in. Unlike an upgrade it moves none in a folder below, also none that follows the same rulebook: run it there too.

## Write the placed files again

Where a release places tool configs in the project, `gragas preset` writes one that is gone, and refuses one that someone changed.

```text
gragas preset --check    fail where a placed file differs
gragas preset --apply    write what is missing
```

## Test that your settings hold the rules

```text
gragas verify
```

It runs the rulebook's example pairs through your project's own tools with your project's own config files, and says of each bound rule whether it holds, doesn't hold, with the file and the setting, or is not checked, with why. A rule that was not run never counts as holding. No source file of yours is read into the run, and nothing is written below the project. `gragas check` does not start it, so run it after you change a tool's config.

A claim can name a command that tries its rule's examples. `gragas verify` runs it only after you said yes to it on this machine:

```text
gragas verify approve                                              each command, and nothing recorded
gragas verify approve --digest command-sha256:<digest> --apply     record your yes to one
```

Read each command whole, and give the digest only of one you would run. A change to what is shown gives another digest, which you have not said yes to.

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
gragas baseline golangci-report.json --findings-owner team-a --ticket acme/app#12 --zero-by 2027-06-30 --apply
gragas baseline golangci-report.json --check
```

The plan shows the rules of the subject bugs first, and `--apply` writes `.gragas/baseline.jsonl`. A count only goes down: a report with fewer findings makes the record smaller, and one with more is refused. `--new-rules` takes in the findings of rules counted for the first time, and `--moved` those of a moved file. A rule counted for the first time needs `--findings-owner`, `--ticket` and `--zero-by`: who owns its old findings, in which ticket, and the day or stage by which they are zero. The record holds them beside the counts; the flags fill each rule that lacks them and change none. `--check` writes nothing and ends with findings where the report holds more than the record, or fewer until the record is made smaller, so run it in your pipeline after the linter. `gragas check` counts no findings.

## Leave the rulebook

```text
gragas leave                            what goes, what stays and why, and nothing written
gragas leave --apply                    take out the files gragas wrote
gragas leave --keep-settings --apply    the same, and your linters keep their placed files
```

A file goes only where it is as gragas wrote it, and every other file stays. The plan names what is lost with the records, such as each skip with its reason, and says which records git has no copy of. It lists the lines you wrote for gragas in a linter's config, a task or a CI file: take those out yourself. A linter whose config still names a file that is gone fails until you do.
