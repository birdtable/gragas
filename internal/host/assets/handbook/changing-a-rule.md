---
type: reference
status: current
as-of: 2026-12-28
---

# Changing a rule

This page is for the rulebook's owner. Change a rule with a command, so that the change is planned, checked and recorded in the history. Each one shows its plan and writes only with `--apply` ([plans and the yes](plans-and-the-yes.md)).

```text
gragas rule --help                                               what the rule commands are
gragas rule new                                                  asks for what is missing, at a terminal
gragas rule new --concern go.errors --statement "Wrap errors." --strength must --apply
gragas rule edit <rule-id> --strength should --apply             its words, strength, owner or dates
gragas source --help                                             what the source commands are
gragas source new                                                records a source a rule can cite
gragas rule edit <rule-id> --source <slug> --apply               cites it; rule new takes --source too
gragas decision --help                                           what the decision commands are
gragas decision new                                              records a decision a promotion can name
gragas decision govern                                           changes a field of the governance on a decision
gragas rule promote <rule-id> --decision <slug> --apply          one step up: proposed, trial, active
gragas rule demote <rule-id> --reason "no source holds" --apply  back to proposed
gragas rule retire <rule-id> --replaced-by <other-id> --apply    the rule and its id stay
gragas bind <id> <tool> <entry> --rung 1 --run-point commit      the tool entry that holds the rule
```

A new rule starts as proposed. Promoting it needs a recorded decision, a source and, where the rulebook asks for one, an example pair. A must or a should also stays on trial until a release holds it, before it is active. A trial past its window is promoted the same way, or the rule is retired. The command names what is missing. A rule is never deleted: retire it, and its id is not given to another rule.

## Write the tool presets again

After a change to what a rule binds, write the tool configs from the rules:

```text
gragas preset            each file that is new or differs
gragas preset --apply    write them
gragas preset --check    write nothing, and fail where a file differs
```

A file that is written only once, and whose mark line you removed, is yours and is never overwritten.

## Run the check on a schedule

A date can pass while nobody pushes. In a rulebook, a must or a should that nothing holds yet may carry a date by which something must. From the day after, the check finds it:

```text
gragas check
```

It ends findings, with exit code 1, when it finds that or anything else it counts, and done, with exit code 0, when it does not. gragas keeps no timer, so put the command on a schedule in your own CI, with the full history and the base branch, as for any other run of the check. In a rulebook, a check with no base branch to compare with ends not ready, with exit code 4, likely the first result of a new job: [making and releasing a rulebook](releasing-a-rulebook.md) says under "What can stop you" how to set `base-ref`.

No run of the check flags a review date that has passed, and the trial window takes releases and {{trial-days}} days.

A project's waivers, baselines and written exceptions also run out by date. The check there ends findings on a waiver or a written exception past its day, and on a baseline past its zero-by.
