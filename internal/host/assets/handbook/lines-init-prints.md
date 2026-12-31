---
type: reference
status: current
as-of: 2026-12-30
---

# The lines init prints

`gragas init` in a project ends with lines for you to place. gragas does not write them into your hooks, your CI or your agent's file.

| Where | The line |
| --- | --- |
| the pre-commit hook | `gragas check` |
| the pre-push hook | `gragas check` |
| one step of your CI | `gragas check --ci` |
| the shell that runs `gragas check`, before it, in a project with no CI file | `export GRAGAS_BASE_REF=origin/main`, in the form of your shell |
| the same job on GitHub Actions, before that step, where a tool runs as node | the lines that put node in a folder of the job's own account, first on PATH |
| AGENTS.md | a line that points the agent at `gragas status` and `gragas explain <path>` |
| `.gitignore` | `.gragas/state.json` |

The base ref is the branch yours merges into. `gragas check` compares the project with the commit the two share, and the first check of a project needs it to say that no file was there before that could name a linter's placed config. `gragas init` prints the first of `origin/HEAD`, `origin/main`, `origin/master`, `main` and `master` that shares a commit with your branch, so change the line if yours merges into another. Where none does, it says so and names no branch. The line holds in that shell alone; `base-ref` in the settings file keeps it, for every project of yours. `gragas check` takes no branch it was not told.

For a project at its repository's root whose CI is GitHub Actions, `gragas init` also prints a whole workflow to save in `.github/workflows`, unless a workflow there already has the line `gragas check --ci`. It installs the gragas that `.gragas/lock.json` names and holds the download to the sum in the lock, fetches the rulebook's release, approves the lock's plugins by the digest you type in, and runs `gragas check --ci`. That fails where the release is not installed. When `gragas upgrade` gives the lock its first `gragas` row, it reads your CI files too, and says of your CI what `gragas init` says.

The sum in the lock does not say who built gragas. The releases of gragas after v0.12.0 are signed, by GitHub's attestation; v0.12.0 and older have no signature. To check an archive of gragas that you downloaded, with GitHub's CLI logged in, run this, with its name and version:

```sh
gh attestation verify "gragas_${VERSION}_linux_amd64.tar.gz" --repo birdtable/gragas --signer-workflow birdtable/ci/.github/workflows/go-release.yml --source-ref "refs/tags/v${VERSION}"
```

A pass says that birdtable/ci's release workflow, run for gragas's repository at that tag, built these bytes. It does not say that anybody reviewed them.

If a workflow of the project already runs `gragas check` without `--ci`, `gragas init` names the file and the first such line in it, and every one in it is meant. Take each out, or have its job install the gragas the lock names and run `gragas check --ci`. If `.github/workflows` already holds a workflow named gragas.yml, put the printed job `gragas` in it, in place of the job there that runs gragas, or beside its jobs where none does. That file has to start on `push` and `pull_request`, and not on `pull_request_target` or `workflow_run`. Where a workflow has `gragas check --ci` after a step that spoils it, such as one that writes the `PATH`, `gragas init` names the step to change and prints no whole workflow.

Where a project at its repository's root whose CI is GitHub Actions has no package manager, and its rulebook's source is an address, `gragas init` prints a second workflow. Once a week it runs `gragas upgrade`, which writes nothing, and it is red where a newer release is out or the source could not be read.

To have a commit print the rules of the files it holds, add this line to the pre-commit hook too, above the line that runs `gragas check`, so that check's result is the hook's. It ends 0 whatever it finds, so it never stops a commit (a machine without gragas gets the shell's own error), and over the size guard it prints the first part and the command for the next.

```sh
git -c core.quotePath=false diff --cached --name-only --relative --diff-filter=ACMR | gragas query rules-for-files --files-from - --hook
```

An agent harness with a before-edit hook can ask for a file's rules before the file is written. `gragas init --agents <plugin>` opts a pinned project in to the harness, and prints the settings file the hook goes in, the event, and the line to run. No hook is written for you. Everybody who works in this project needs the gragas that printed this line, or a later one: an older one ends it with an error, and a harness may then refuse the edit. The line has this form, with the harness's own key:

```sh
gragas query rules-for-files --file-at <key> --hook
```

`--file-at` takes the file's path from the harness's event on standard input. For a harness that reads a JSON document back, the line also has `--answer-at <key>`, and `--answer-with <key>=<word>` for a constant beside the answer. A file no rule covers prints nothing. A file that is not there yet is answered by its path, and a line says so.

A hook from an older init may run `guard staged` of gragas. gragas has no guard command, so that line fails: take it out. `gragas init` names the file and the line number of each it finds.

For a tool that has an adapter on this machine, `gragas init` also prints the line that takes the preset into the tool's config, and the line that installs the tool.

The state file holds facts of one machine, such as the last fetch, so keep it out of version control.
