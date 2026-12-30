package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const heldFlow = ".github/workflows/ci.yml"

// TestAJobHoldsOnlyWhereEveryRunRunsIt: a job of a CI workflow is a wired
// place where a change starts it and nothing lets it pass or skip the command.
// Risk: a rule counted as held by a job that no change runs, or that is green
// when the check fails.
func TestAJobHoldsOnlyWhereEveryRunRunsIt(t *testing.T) {
	t.Parallel()
	flow := func(on, job string) string {
		return "name: ci\n" + on + "jobs:\n  lint:\n    runs-on: ubuntu-latest\n" + job
	}
	const push, step = "on: push\n", "    steps:\n      - uses: actions/checkout@v5\n      - run: npm run authz\n"
	for _, c := range []struct{ name, text, fault string }{
		{"a push", flow(push, step), ""},
		{"a list of events", flow("on: [workflow_dispatch, pull_request]\n", step), ""},
		{"a merge queue", flow("on:\n  merge_group:\n", step), ""},
		{"one event with paths and one without", flow("on:\n  push:\n    paths: [docs/**]\n  pull_request:\n", step), ""},
		{"a pull request of some branches", flow("on:\n  pull_request:\n    branches: [main]\n    types: [opened, synchronize]\n", step), ""},
		{"branches and tags", flow("on:\n  push:\n    branches: [main]\n    tags: [v*]\n", step), ""},
		{"several lines under bash", flow(push, "    steps:\n      - shell: bash\n        run: |\n          set -e\n          npm run authz\n          echo done\n"), ""},
		{"several lines, each of which ends the step", flow(push, "    steps:\n      - run: |\n          npm run authz\n          npm test\n"), ""},
		{"a runner named by its labels", strings.Replace(flow(push, "    steps:\n      - run: |\n          npm run authz\n          npm test\n"), "ubuntu-latest", "{labels: [ubuntu-24.04]}", 1), ""},
		{"a Windows runner with bash", strings.Replace(flow(push, "    defaults: {run: {shell: bash}}\n"+step), "ubuntu", "windows", 1), ""},
		{"a runner of a matrix with bash", strings.Replace(flow(push, "    steps:\n      - run: npm run authz\n        shell: bash\n"), "ubuntu-latest", "${{ matrix.os }}", 1), ""},
		{"a checkout of the head by an expression", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {fetch-depth: 0, ref: '${{ github.event.pull_request.head.sha }}'}\n      - run: npm run authz\n"), ""},
		{"a skipped step beside it", flow(push, "    steps:\n      - if: always()\n        run: echo done\n      - run: npm run authz\n"), ""},
		{"after a job that always runs", flow(push, "    needs: build\n"+step) + "  build:\n    steps: [{run: make}]\n", ""},

		{"no job", strings.Replace(flow(push, step), "lint:", "other:", 1), "has no job lint"},
		{"no mapping", "- a\n", "is not a mapping"},
		{"by hand alone", flow("on: workflow_dispatch\n", step), "no push, pull request or merge queue"},
		{"no event", flow("", step), "no push, pull request or merge queue"},
		{"some paths alone", flow("on:\n  pull_request:\n    paths: [docs/**]\n", step), "no push, pull request or merge queue"},
		{"all paths but some", flow("on:\n  push:\n    paths-ignore: [src/**]\n", step), "no push, pull request or merge queue"},
		{"tags alone", flow("on:\n  push:\n    tags: [v*]\n", step), "no push, pull request or merge queue"},
		{"a closed pull request", flow("on:\n  pull_request:\n    types: [closed]\n", step), "no push, pull request or merge queue"},
		{"a pull request that is only pushed to", flow("on:\n  pull_request:\n    types: [synchronize]\n", step), "no push, pull request or merge queue"},
		{"a pull request that is only opened", flow("on:\n  pull_request:\n    types: opened\n", step), "no push, pull request or merge queue"},
		{"a pull request opened, and opened again", flow("on:\n  pull_request:\n    types: [opened, reopened]\n", step), "no push, pull request or merge queue"},
		{"a checkout of the run's commit", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ github.sha }}\"}\n      - run: npm run authz\n"), ""},
		{"a checkout of the run's ref, without blanks", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{github.ref}}\"}\n      - run: npm run authz\n"), ""},
		{"a checkout of the branch it goes to", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ github.base_ref }}\"}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a checkout of the change's base", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ github.event.pull_request.base.sha }}\"}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a checkout of a branch in an expression", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ 'main' }}\"}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a checkout of a branch by its name", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ github.head_ref }}\"}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a checkout of one of two", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: \"${{ github.sha }}-${{ github.sha }}\"}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"an env that bash runs, of the job", flow(push, "    env: {BASH_ENV: ci/env.sh}\n    steps:\n      - run: npm run authz\n"), "sets BASH_ENV"},
		{"an env that bash runs, of the step", flow(push, "    steps:\n      - run: npm run authz\n        env: {BASH_ENV: ci/env.sh}\n"), "sets BASH_ENV"},
		{"an env that turns the shell's options", flow(push, "    env: {SHELLOPTS: noexec}\n    steps:\n      - run: npm run authz\n"), "sets SHELLOPTS"},
		{"an env of the container", flow(push, "    container: {image: node, env: {PATH: ci}}\n    steps:\n      - run: npm run authz\n"), "sets PATH"},
		{"an env in the letters of Windows", flow(push, "    env: {Path: ci}\n    steps:\n      - run: npm run authz\n        shell: bash\n"), "sets Path"},
		{"an env in small letters", flow(push, "    steps:\n      - run: npm run authz\n        env: {bash_env: ci/env.sh}\n"), "sets bash_env"},
		{"an env by an expression", flow(push, "    env: ${{ fromJSON(vars.ENV) }}\n    steps:\n      - run: npm run authz\n"), "no list of names"},
		{"an env of other names", flow(push, "    env: {CI: 1}\n    steps:\n      - run: npm run authz\n        env: {TITLE: '${{ github.event.pull_request.title }}'}\n"), ""},
		{"a message put into the text before the command", flow(push, "    steps:\n      - run: |\n          echo \"${{ github.event.head_commit.message }}\"\n          npm run authz\n"), "its step's text holds a ${{ }}"},
		{"an expression in another step", flow(push, "    steps:\n      - run: echo \"${{ github.sha }}\"\n      - run: npm run authz\n"), ""},
		{"a checkout of one branch", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {ref: main}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a checkout of another repository", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {repository: a/b}\n      - run: npm run authz\n"), "its checkout has repository"},
		{"a checkout into a folder", flow(push, "    steps:\n      - uses: actions/checkout@v5\n        with: {path: src}\n      - run: npm run authz\n"), "its checkout has path"},
		{"a checkout in other letters", flow(push, "    steps:\n      - uses: Actions/Checkout@v5\n        with: {REF: main}\n      - run: npm run authz\n"), "its checkout has a ref"},
		{"a job on a condition", flow(push, "    if: false\n"+step), "the job has if"},
		{"a job that may fail", flow(push, "    continue-on-error: true\n"+step), "the job has continue-on-error"},
		{"a job another one skips", flow(push, "    needs: [build]\n"+step) + "  build:\n    needs: first\n    steps: [{run: make}]\n  first:\n    if: false\n    steps: [{run: make}]\n", "it needs the job first, which has if"},
		{"a job that needs one that is gone", flow(push, "    needs: build\n"+step), "it needs the job build, which is not there"},
		{"a job in another folder", flow(push, "    defaults:\n      run:\n        working-directory: docs\n"+step), "defaults have working-directory"},
		{"a workflow in another folder", "defaults: {run: {working-directory: docs}}\n" + flow(push, step), "defaults have working-directory"},
		{"a workflow of another shell", "defaults: {run: {shell: python}}\n" + flow(push, step), "defaults have a shell that is neither"},
		{"a step on a condition", flow(push, "    steps:\n      - if: false\n        run: npm run authz\n"), "its step has if"},
		{"a step that may fail", flow(push, "    steps:\n      - run: npm run authz\n        continue-on-error: true\n"), "its step has continue-on-error"},
		{"a step in another folder", flow(push, "    steps:\n      - run: npm run authz\n        working-directory: docs\n"), "its step has working-directory"},
		{"a step of another shell", flow(push, "    steps:\n      - run: npm run authz\n        shell: bash {0}\n"), "its step has a shell that is neither"},
		{"a Windows runner's own shell", strings.Replace(flow(push, step), "ubuntu", "windows", 1), "takes another than bash"},
		{"a runner of a matrix", strings.Replace(flow(push, step), "ubuntu-latest", "${{ matrix.os }}", 1), "write shell: bash"},
		{"set -e on a runner of a matrix", strings.Replace(flow(push, "    steps:\n      - run: |\n          set -e\n          npm run authz\n          npm test\n"), "ubuntu-latest", "${{ matrix.os }}", 1), "write shell: bash"},
		{"a runner of the project's own", strings.Replace(flow(push, step), "ubuntu-latest", "[self-hosted, big]", 1), "write shell: bash"},
		{"an expression in the command's line", flow(push, "    steps:\n      - run: npm run authz ${{ inputs.more }}\n"), "its step's text holds a ${{ }}"},
		{"several lines that go on after a failure", flow(push, "    steps:\n      - run: |\n          set +e\n          npm run authz\n          npm test\n"), "a line comes after it"},
		{"a key written twice", flow(push, "    steps:\n      - run: npm run authz\n        run: make\n"), "the key run twice"},
		{"a step that hides it", flow(push, "    steps:\n      - run: npm run authz || true\n"), "what follows it"},
		{"the name of a step", flow(push, "    steps:\n      - name: npm run authz\n        run: make\n"), "does not run"},
		{"a job of another workflow", flow(push, "    uses: ./.github/workflows/x.yml\n"), "does not run"},
	} {
		files := map[string]string{heldFlow: c.text, "package.json": `{"scripts": {"authz": "node authz.js"}}`}
		h := model.HeldCheck{Rule: "a.b.1", Command: "npm run authz", Wired: model.HeldWired{File: heldFlow, Name: "lint"}}
		got := ciWords(t).JudgeHeld(heldFiles(files), []model.HeldCheck{h}, func(string) project.Seat { return project.Seat{} })
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}

// TestATaskAJobCallsCarriesNoCondition: a job is held to the same of a task it
// calls as a hook is, and wired beside a task it stands where the task does not.
// Risk: a rule counted as held by a job whose task is skipped, or a task that
// nothing starts counted because a job is.
func TestATaskAJobCallsCarriesNoCondition(t *testing.T) {
	t.Parallel()
	hook, job := model.HeldWired{File: heldHook}, model.HeldWired{File: heldFlow, Name: "lint"}
	for _, c := range []struct {
		name, task string
		wired      model.HeldWired
		fault      string
	}{
		{"a job that calls a task", "cmds: [node a.js]", job, ""},
		{"a hook that calls it", "cmds: [node a.js]", hook, ""},
		{"a task wired by itself", "cmds: [node a.js]", model.HeldWired{File: "Taskfile.yml", Name: "x"}, "name the hook or the CI job"},
		{"a job that calls a task on a condition", "if: 'false', cmds: [node a.js]", job, "condition (if)"},
		{"a hook that calls it on a condition", "if: 'false', cmds: [node a.js]", hook, "condition (if)"},
		{"a job that calls a merged task", "<<: {cmds: [node a.js]}", job, ""},
		{"a job that calls a task with a merged condition", "<<: {if: 'false'}, cmds: [node a.js]", job, "condition (if)"},
		{"a job that calls a task in another folder", "dir: docs, cmds: [node a.js]", job, "condition (dir)"},
	} {
		files := heldFiles(map[string]string{
			heldFlow:       "on: push\njobs: {lint: {runs-on: ubuntu-latest, steps: [{run: task x}]}}\n",
			heldHook:       "task x\n",
			"Taskfile.yml": "tasks: {x: {" + c.task + "}}\n",
		})
		got := ciWords(t).JudgeHeld(files, []model.HeldCheck{{Rule: "a.b.1", Command: "task x", Wired: c.wired}}, func(string) project.Seat { return project.Seat{} })
		if c.fault == "" {
			wantHeld(t, c.name, got)
			continue
		}
		wantFault(t, c.name, got, c.fault)
	}
}

// TestATaskfilesSetHoldsNothing: only a list of options that never hide a
// failure passes. Risk: a task that sets pipefail reads as not held.
func TestATaskfilesSetHoldsNothing(t *testing.T) {
	t.Parallel()
	judge := func(taskfile string) project.HeldVerdict {
		files := heldFiles(map[string]string{heldHook: "task x\n", "Taskfile.yml": taskfile})
		return ciWords(t).JudgeHeld(files, []model.HeldCheck{{Rule: "a.b.1", Command: "task x", Wired: model.HeldWired{File: heldHook}}}, func(string) project.Seat { return project.Seat{} })
	}
	for _, taskfile := range []string{
		"set: [noexec]\ntasks: {x: {cmds: [node a.js]}}\n",
		"tasks: {x: {set: [noexec], cmds: [node a.js]}}\n",
		"tasks: {x: {cmds: [{cmd: node a.js, set: [noexec]}]}}\n",
		"set: [n]\ntasks: {x: {cmds: [node a.js]}}\n",
		"set: noexec\ntasks: {x: {cmds: [node a.js]}}\n",
		"set: ['{{.OPTS}}']\ntasks: {x: {cmds: [node a.js]}}\n",
	} {
		wantFault(t, taskfile, judge(taskfile), "runs under a set")
	}
	for _, taskfile := range []string{
		"set: [pipefail]\ntasks: {x: {cmds: [node a.js]}}\n",
		"tasks: {x: {set: [errexit, nounset, pipefail], cmds: [node a.js]}}\n",
		"tasks: {x: {cmds: [{cmd: node a.js, set: [e, u, x, xtrace]}]}}\n",
	} {
		wantHeld(t, taskfile, judge(taskfile))
	}
}

// TestAWorkflowIsNamedAtTheRootWithItsJob: the CI starts no workflow of
// another folder.
// Risk: an entry that names a file nothing runs.
func TestAWorkflowIsNamedAtTheRootWithItsJob(t *testing.T) {
	t.Parallel()
	for wired, fault := range map[string]string{
		`{"file":".github/workflows/ci.yml","name":"lint"}`:     "",
		`{"file":".github/workflows/ci.yaml","name":"lint"}`:    "",
		`{"file":".github/workflows/ci.yml"}`:                   "has no wired.name",
		`{"file":"svc/.github/workflows/ci.yml","name":"lint"}`: "is not a package.json",
		`{"file":".github/workflows/old/ci.yml","name":"lint"}`: "is not a package.json",
		`{"file":".github/workflows/ci.txt","name":"lint"}`:     "is not a package.json",
	} {
		_, err := project.ParseHeldChecks("checks.json", []byte(`{"checks":[{"command":"npm run x","rule":"a.b.1","wired":`+wired+`}],"format":1}`+"\n"))
		if fault == "" && err != nil || fault != "" && (err == nil || !strings.Contains(err.Error(), fault)) {
			t.Errorf("ParseHeldChecks of %s = %v, want %q", wired, err, fault)
		}
	}
}
