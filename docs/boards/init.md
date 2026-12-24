---
type: board
status: current
as-of: 2026-11-08
---

# Init

Init runs in any folder. In a folder that is neither a project nor a rulebook it asks one question first. The answer can be given as an argument, so that a script never waits. In a folder already pinned, or already a rulebook, it ends not ready and says so. One pin it replaces: a pin of a release that holds no `rulebook.json`, or whose tag was not made with `gragas release tag`, in a project with no lock. The plan says which of the two it is. One pin it keeps: a pin of a built release in a project with no lock, as after the lock was deleted. Init then makes the lock and the files beside that pin, at the version and the content hash the pin names. It asks nothing, and a flag that says something else than the pin ends refused.

In a folder that holds a rulebook's own file, `rulebook.json` or `rulebook.yaml`, `gragas check` reads the rulebook and never a pin. `gragas init --kind project` makes no project there and ends not ready with that reason, and so does `gragas upgrade` over a pin with no lock. A repository that keeps its rulebook in `rulebook/` can be a project too. Without a pin it says so with `--kind project`, and the plan then says in one line that `gragas check` in this folder reads the project from then on, and the rulebook from inside `rulebook/`.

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

## A rulebook in the old layout

Over a rulebook in the old layout, format 2, `gragas init --kind rulebook` ends not ready, exit 4, before it asks for a name, and writes nothing. It says which file is there, that this gragas does not read it and that no command brings it over. The next step is in words: start the new rulebook in a folder of its own, and move the rules by hand by the table of the format page. The file is `rulebook/parts.yaml`, or `parts.yaml` in the folder itself with `sources.yaml` or `tools.yaml` beside it. A `parts.yaml` alone is a file of the repository's own. `gragas init --kind project` stays open in such a folder.

## A part the release does not have

Where `--parts` gives a part the release does not have, or `--kinds` a kind it does not state, init ends usage, exit 2, before it writes anything. The one answer names every such part and says which parts the release has. A kind is judged only when the release states its kinds. At a terminal init says the same and asks the question again.
