---
type: board
status: current
as-of: 2026-11-08
---

# Init

Init runs in any folder. In a folder that is neither a project nor a rulebook it asks one question first. The answer can be given as an argument, so that a script never waits. In a folder already pinned, or already a rulebook, it ends not ready and says so. One pin it replaces: a pin written by hand to a tag that holds the rulebook's source and no bundle, in a project with no lock. One pin it keeps: a pin of a built release in a project with no lock, as after the lock was deleted. Init then makes the lock and the files beside that pin, at the version and the content hash the pin names. It asks nothing, and a flag that says something else than the pin ends refused.

In a folder that holds a rulebook's own file, `rulebook.jsonl` or `rulebook.yaml`, `gragas check` reads the rulebook and never a pin. `gragas init --kind project` makes no project there and ends not ready with that reason, and so does `gragas upgrade` over a pin with no lock. A repository that keeps its rulebook in `rulebook/` can be a project too. Without a pin it says so with `--kind project`, and the plan then says in one line that `gragas check` in this folder reads the project from then on, and the rulebook from inside `rulebook/`.

## The first question

```text
init

reading the folder
no pin and no rulebook file here

What is this folder?
  1  A project that follows a rulebook
  2  A rulebook
Pick one [1/2]:
```

Ends: nothing yet, the form for the answer follows.
Answered by: `gragas init --kind project` or `gragas init --kind rulebook`. The same two answers work without a terminal.

## Without a terminal and without the argument

```text
init

reading the folder
no pin and no rulebook file here

  usage   init needs to know what this folder is
    gragas init --kind project
    gragas init --kind rulebook
```

Ends: usage, exit 2.
Answered by: the argument.

## A folder that is already set up

```text
init

reading the folder
this folder is pinned to the base rulebook at 1.2.0

  not ready   already pinned
    gragas status
```

Ends: not ready, exit 4.
Answered by: nothing.

Over a `.gragas/pin.yaml`, the pin as gragas 0.1 wrote it, init says what `gragas check` says of it, to take it out with the lock and the state beside it, and ends not ready on the line that then sets the project up again: `gragas init --kind project` with the rulebook, the source, the parts and the kinds that pin names.

## A part the release does not have

```text
init --kind project --rulebook base --from https://example.com/base.git --version 1.2.0 --parts core,go

  usage   --parts gives core, which release 1.2.0 of base does not have; its parts are std, go
    gragas help init
```

Ends: usage, exit 2, with every such part and kind in the one answer. A kind is judged only when the release states its kinds.
Answered by: `--parts` and `--kinds`. At a terminal the question is asked again.
