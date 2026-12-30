---
type: spec
status: current
as-of: 2026-12-30
---

# Checkers: the checkers folder

Checker code is code a consumer's tools load: a plugin, an analyzer, a pattern rule or a policy that a rule's binding needs beyond a tool's own entries (S23, S3). A rulebook keeps each artifact in a folder of its own, `checkers/<name>/`, with its own tests, and declares it by a row of the table `checkers.jsonl`, which makes it known by name and publisher. The declaration is no trust: gragas reads it and lists it, and never loads or runs the code, and the release digests it. The index of [the format](README.md) says how to read a table.

A check is the rulebook's own, or one taken from a rulebook it extends or imports, by a row with `from`, and the release carries its files as that rulebook released them. Either way an import brings checker code only when the importer declares it by name and publisher (S3). An overlay publishes only its own checker code as its own: its parent's stays the parent's, which the parent's release lists. A name the parent carries is the parent's: the overlay holds it only by a row from the parent itself, by the parent's publisher, never as its own and never from an import, and a name the parent and an import both carry is a finding until the overlay takes it from the parent. A binding names the check its entry comes from in its `checker` key ([rules](rules.md)), so an overlay's rule is checked by its parent's checker code through a row from the parent.

## The table

A rulebook lists its checker code in one table, `checkers.jsonl` in its folder, one row a check. The built code of each check is handed to the release with `--checkers <folder>`, which holds one folder a check, by its name.

| Key of a row | Required | Meaning |
|---|---|---|
| `name` | yes | The check's name, in small letters, digits and hyphens, and its folder in the release's `checkers/`. It begins with no hyphen and is no name a system keeps for a device, such as `con`. No two rows have one name |
| `tool` | yes | The tool the check is for |
| `publisher` | yes | Who publishes it: small letters, digits, `.`, `_` and `-`, with one `@` at the start or none, at most 64 characters, and neither `-` nor `.` first |
| `from` | no | The rulebook the check is taken from, one this rulebook extends or imports; absent for its own |
| `tests` | for a release | The check's tests, a path below `checkers/<name>/` at the repository's root. `gragas release` refuses a row that gives none, or whose path holds no committed file with more than white space in it |
| `licence` | no | The check's licence |
| `digest` | no | The digest of the check's files. The release works it out and writes it; one written by hand is replaced |

`gragas validate` holds the rows to what a binding names and to what the parent and the imports carry, [as below](#what-validate-finds). `gragas release` holds them to the files, and a project holds the release to the same points before it takes it:

- each row has its folder with a file in it, one with `from` too, each folder has its row, and no file stands straight in `checkers/`;
- the digest of a row is the digest of its folder's files;
- a row with `from` has the name, the tool, the publisher and the digest that rulebook's own release lists.

The last point is held where the release is made: a release where one of these differs, or where that rulebook's own release isn't read, is refused.

### What ships is what was proven

The release holds the files it is given to the checkout, since those files are what other repositories run:

- **Each file given is the checkout's.** It stands in `checkers/<name>/` at the same path with the same bytes, and where that folder has a `dist`, each file of it is given. Else the release is refused, naming the check and the first file. A committed file that isn't given, such as a test or a source, is no finding. `gragas release review` refuses the same.
- **Every binding that names the check is proven.** `gragas release` wants a current cell of `proof.json` that passes for each, and the refusal names the rule and `gragas prove --apply`, which writes the cell. A cell made on other inputs, the check's files among them, does not count. A binding at severity `off`, of a retired rule or judged by a review can never pass, so it asks for none. A binding of a proposed rule asks for one, since its code ships.

The row `go-analyzers` is held to neither. Nor is a row with `from`: its code is the other rulebook's.

### The yes of a project

A project says yes to each publisher whose checks it takes, and its pin keeps the names in `publishers`. The plan of `gragas init` and of `gragas upgrade` names each check by a publisher the pin does not name, with its digest and the rulebook it is from, and the line that says yes with `--publisher <name>`, once for each name. Without that yes nothing is written. The history keeps the release, the publisher and each check with its digest. In a project that is set up, `gragas init --publisher <name>` alone gives the yes for the release its pin and its lock hold.

- A yes is for what the plan shows: a name no check of the release is by is refused.
- A check that goes from one publisher to another wants a yes again, though the pin names both.
- The names are kept for one rulebook from one source. For another the list starts empty.
- `gragas check` has a finding, `check-publisher`, for each check by a publisher the pin does not name. It always ends the run on findings, and no waiver, exemption or baseline covers it. `gragas status` warns of the same.
- The same finding ends `gragas check` where the pin was moved by hand to a release that could not be read, one that was not fetched among them, and where a release holds checks and no `rulebook.json`. A pin of a folder has no release: where the folder holds checks, `gragas check` says in a row that they were not held.
- The yes approves no plugin and runs no check.

What it does not hold:

- A publisher's name is text the release states and nothing signs it. The release's fingerprint holds the bytes.
- In a pin moved by hand, `gragas check` sees that a check went from one named publisher to another only while the lock still holds the release before.

The identity's two settings for checker code, an owner's `checker_publishers` and `checker_second_reviewer`, are held when a release is made: `gragas release` refuses a row over either, as [below](#what-the-release-refuses). `gragas validate` refuses none over them, and where one is set it says in a notice that a release holds the rows to it.

## What validate finds

`gragas validate` reads the rows and the files under `checkers/` below the rulebook's folder, and finds:

- a file under `checkers/<name>/` that no row declares, or a file straight in `checkers/`;
- a `.git` anywhere in `checkers/`, a repository's folder or the file that stands for one, such as a submodule's: no release can hold it, so the code is kept as plain files of the rulebook;
- an import's checker code the rulebook does not declare by its name and publisher, a row from a rulebook it neither extends nor imports, and one from an import that carries no such artifact;
- an overlay's row by a name its parent carries, its own or one from an import, unless it is from the parent by the parent's publisher;
- a name more than one carries, as one finding: the parent and an import, the rulebook's own check and an import's, or two imports. A rulebook holds one artifact by a name, so the fix keeps one: the parent's, taken from the parent; the rulebook's own, renamed, with the import's taken by a row under the name it leaves; or one import's, the others dropped. Where the rulebook's own code sits under the name, the fix never takes anything by a row there, from an import or from the parent: yours is renamed, or theirs dropped;
- a binding whose `checker` names no row, or one of another tool.

A row of `checkers.jsonl` declares the folder `checkers/<name>/` at the repository's root. So in a rulebook whose folder is below the root, a folder under the rulebook's own `checkers/` is a finding, with a row or without.

## What the release refuses

The release lists each artifact by the digest of its files. An artifact's digest is the digest of one line per file, `sha256:<hex> <path>`, the path relative to its folder, sorted bytewise by path, so the same files are the same digest from any folder. The files of a row with `from` are carried byte for byte, at the digest that rulebook's own release lists and under that rulebook's name and publisher, and the release lists the check as that rulebook's, never as its own.

Each row of a `checkers.jsonl`, one with `from` too, is held to the following when a release is made and at no other time, and the release is refused over:

- a row whose `tests` is not given, or names a path below `checkers/<name>/` at the repository's root that holds no committed file with more than white space in it; a path that is not below that folder is refused outright. Committed means held by HEAD, so `gragas release` has to run at the top of the git repository; the rulebook's folder may lie below it;
- a row whose `publisher` is not an `owner_id`, letter for letter, of an owner who may publish checker code;
- a row with no review that counts, as above, at the digest the release lists, where `governance.checker_second_reviewer` is true. A review is a `checker-review` line of [the history](history.md) whose `reviewed` is that digest, so changed code needs a review of its own. It counts only where its `who` is one of the identity's `owners` and is not the artifact's publisher, letter for letter. The refusal names the review that is missing and `gragas release review`, which records one.

A checker folder the owner hands the release is refused, by the path, where a `.git` stands anywhere in it.

### Record a review

`gragas release review <checker> --checkers <folder> --reviewer <owner>` records a review in a rulebook kept as tables. It works out the digest from the files in the folder, as `gragas release` does, and shows the line it would add to `history.jsonl`; `--apply` writes it. The row `go-analyzers` is read from the folder `--go-analyzers` names. Whichever checker is reviewed, the command needs the folders the release needs: `--go-analyzers` where `checkers.jsonl` has that row, and `--checkers` where it has any other. An owner who is not the checker's publisher reads the files, then runs the command and gives their own name. Don't run it from CI or a script: a name that no person typed says nothing.

The reviewer's name is a statement of whoever runs this command. gragas asks no server who that is. It can't prove who read the code, that anybody did, or that two names are two people. Who brought this line to the main branch is shown by its commit and its pull request: have an owner who isn't the publisher approve that.

The owners are read from the rulebook as the branch has it, so one branch can add an owner and a review by that owner: look for both in the pull request.

The plan shows the name git is set to beside the reviewer's, on the screen alone, and the command is refused where that is the publisher's id. That stops a slip and proves nothing, since anybody can set that name.

## In the release

The release lists checker code in two places:

- **The release's tree**, whose fingerprint the tag states, holds every file of each row's folder, `checkers/<name>/`, one with `from` too, so the fingerprint covers each.
- **`changelog.json`** lists, under each release's `checker_code`, each artifact, the rulebook's own and those declared by reference, by name and publisher at the artifact's digest above, with its tool, whether it has tests and its licence. An artifact declared by reference is `by_reference`, at the digest its own rulebook's release gives. A reader of a release finds a review, with its reviewer and the digest it is of, in the `checker-review` entries of the release's `history.jsonl`.

When a parent withdraws the release a carried check came from, the overlay's owner has to act: a project reads the withdrawn list of the rulebook it pins and no other, so it isn't told. `gragas fetch --apply` in the overlay warns that the release it extends is withdrawn; the owner releases the overlay over another release of the parent, and withdraws the one that carries the check with `gragas withdraw`.

## The modules of Go checkers

A release's `rulebook.json` can hold `checker_modules`, a list with one item for each Go checker: the module a project runs that checker from.

| Field | Meaning |
|---|---|
| `checker` | The checker's name, as `checkers.jsonl` holds it |
| `module` | The module's path |
| `version` | The module's version |
| `sum` | The module's `h1:` checksum, as Go's sum file writes it |
| `requires` | The modules it is built from, a list that can be empty, each with its own `module`, `version` and `sum` |

`gragas release` is to write the list, and no person writes it by hand. It does not write it yet, and no command reads it beyond the load, so a release without it is an ordinary release. A load refuses an item with another key or with a field left out, an item whose checker `checkers.jsonl` does not hold, and two items for one checker. It holds each module of `requires` to the same: no other key, no field left out, and no module twice in one item.

## Fetched code

A parent's and an import's checker code are read from their releases in the releases cache. A release the cache does not hold is left out with a notice, so on that run neither the import's half nor the overlay's rule against its parent is checked; a declaration by reference, the rulebook's own file, is read and listed now. No fix sends the author back to the finding they came from.

## Who runs the checks

gragas never runs a check. A rulebook can ship a runner beside its checks, a program for Node, and the project's own CI starts it, in a step after a green `gragas check` in the same job. gragas prints the step's line, filled from the lock, and looks for it in the CI files. It sees that the step is there, not that it ran or what it said, so `gragas check` never says that a rule such a check covers was held.

The line carries the digest of the release's `checkers.jsonl`. The runner holds the installed table to that digest, and each check's files to their row in the table, before it loads any of them. Where an upgrade changes the table, a person changes the line, and the old line ends the step with 2.

The digest does not cover the runner itself. `gragas check` does, which holds the installed release to the lock, and that is why the step stands after it. Where it could not hold the copy the line runs, it fails with `release-not-held`. For a tool of other parts than the project's, it does so only where a CI file starts the line.

A project says yes to a publisher by name, and the pin keeps it. That yes is no approval to run: what starts the checks is the CI line a person commits. A check by a publisher the pin does not name is not loaded, and its entries are not judged. One pull request can change the pin, the config and the CI line together, so those files need a person's review.

| Exit | When |
|---|---|
| 0 | every entry was judged, and nothing was found |
| 1 | a finding, or an entry that was not judged |
| 2 | the run could not be made, such as over a wrong line, another table or a tree that is not the commit's |

Each check runs in a process of its own. One that does not load, breaks off, is ended, gives no whole answer or takes over 120 seconds leaves its own entries not judged, and the other checks still run.

### With which rights

**This is no sandbox.** The runner has the rights of the CI step. A check's process is started under Node's permission model, which Node itself calls a seat belt: it holds code that makes a mistake, not code that means harm.

| A check | What holds it |
|---|---|
| reads the project's tracked files | it is given them as input, and has no need to open one |
| reads no other file, writes none and starts no program | Node's permission model, against a mistake only |
| sees none of the step's variables | its process is started without them |
| does not use the network | nothing |

Node's page on permissions names what the model leaves open. Other modules than `node:fs`, such as `node:sqlite`, may reach files. A check can also signal the runner's own process to open its debugger, and with the network open that is a way to everything the step can reach: the disk, a token the checkout left in `.git/config`, and the variables the step began with.

What stands against a check that means harm is the yes to its publisher, the digests, and a job with nothing to take:

- no secret in the job, and a token that may only read the contents. A project whose rulebook is private needs a secret to fetch it, so it can't run the checks this way;
- a checkout that does not keep its token (`persist-credentials: false`);
- no step after this one, and no step of the job that saves a cache;
- no action in the job beyond the checkout and what sets up the runtime, since an action can have a part that runs after the job's last step;
- no other job that trusts a cache this one could write;
- `pull_request`, never `pull_request_target`.

What a check says is printed with control characters escaped, and never at the start of a line. The names list is not applied to it.

### What gragas check does not see

`gragas check` holds the line to its place in the project's CI files. It does not see these, so a person looks for them:

- a reusable workflow of another repository, and an action that isn't the project's own;
- a workflow started by `workflow_call` from one with `pull_request_target`;
- a script that a CI file of another kind than a GitHub workflow calls;
- a file started by a shorter path than the line's, after a change of folder;
- what a program that is no script starts by itself, and what a shell starts from a quoted text, such as `bash -c 'x &'`;
- a command that an earlier step of the job left running in the background;
- a self-hosted runner that isn't wiped between two jobs;
- an action that saves a cache unasked, which the action's own docs say, and one with `skip-save-cache: true` that still restores a cache;
- a line left behind by a tool with no rule in play, on a run where an installed plugin can't be opened;
- a line left behind by a tool with no rule in play, where the pin names a folder or the release lists no `checkers.jsonl`;
- a file in the installed release that the lock does not name.

A file that names the start of the line and is reached by a local action, yarn, task, another interpreter or a variable is no finding: it stands under what was not checked.
