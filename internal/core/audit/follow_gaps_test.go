package audit_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

func named(f audit.Followed, why string) bool {
	return slices.ContainsFunc(lost(f), func(s string) bool { return strings.Contains(s, why) })
}

func TestTheFollowingOfOneRunHasABound(t *testing.T) {
	t.Parallel()
	files, targets := map[string]string{}, map[string]audit.Target{}
	for i := range 31 {
		files[fmt.Sprintf("s%d.sh", i)] = fmt.Sprintf("sh s%d.sh\nsh s%d.sh\n", i+1, i+1)
		next := fmt.Sprint("t", i+1)
		targets[fmt.Sprint("make t", i)] = audit.Target{File: "Makefile", Calls: []string{next, next}}
	}
	files["s31.sh"] = "true\n"
	targets["make t31"] = audit.Target{File: "Makefile"}
	for _, hook := range []string{"sh s0.sh", "make t0"} {
		if got := followed(hook, files, targets); !named(got, "more than gragas follows") {
			t.Errorf("%q: lost %d, steps %d", hook, len(got.Lost), len(got.Steps))
		}
	}
}

func TestWhatRunsInAnotherFolderIsNamed(t *testing.T) {
	t.Parallel()
	files := map[string]string{"package.json": `{"scripts":{"test":"vitest run"}}`, "t.sh": "#!/bin/sh\ntrue\n"}
	for _, hook := range []string{
		"cd web\nnpm test", "pushd web\nmake check", "cd web && npm test", "cd web || exit 1\nnpm test",
		"if true; then cd web; fi\nnpm test", "cd web\n./t.sh", "cd web\ntask push", "cd web\nsh t.sh", "cd\nnpm test",
	} {
		if got := followed(hook, files, nil); !named(got, "in another folder") {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
	for _, hook := range []string{
		"cd \"$(git rev-parse --show-toplevel)\"\nnpm test", "cd .\nnpm test", "(cd web && ls)\nnpm test",
		"cd web\ngo test ./...", "sh -c 'cd web'\nnpm test",
	} {
		if got := followed(hook, files, nil); len(got.Lost) != 0 {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
	const job = "jobs:\n  t:\n    steps:\n      - run: npm test\n"
	for name, config := range map[string][2]string{
		"root of a job":        {"lefthook.yml", "pre-push:\n  jobs:\n    - root: web/\n      run: npm test\n"},
		"root of a group":      {"lefthook.yml", "pre-push:\n  jobs:\n    - root: web/\n      group:\n        jobs:\n          - run: npm test\n"},
		"defaults of the file": {".github/workflows/c.yml", "defaults:\n  run:\n    working-directory: web\n" + job},
		"defaults of a job":    {".github/workflows/c.yml", "jobs:\n  t:\n    defaults:\n      run:\n        working-directory: web\n    steps:\n      - run: npm test\n"},
		"a default shell":      {".github/workflows/c.yml", "defaults:\n  run:\n    shell: pwsh\n" + job},
	} {
		_, open := judged(map[string]string{config[0]: config[1], "package.json": files["package.json"]})
		if len(open) != 3 {
			t.Errorf("%s: not judged %q", name, open)
		}
	}
	for name, repo := range map[string]fstest.MapFS{
		"a task": {"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  push:\n    dir: web\n    cmds: [npm test]\n")}},
		"an include": {
			"Taskfile.yml":     {Data: []byte("version: '3'\nincludes:\n  web:\n    taskfile: web/Taskfile.yml\n    dir: web\ntasks:\n  push:\n    cmds: [task: 'web:unit']\n")},
			"web/Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  unit:\n    cmds: [npm test]\n")},
		},
	} {
		if got := followGates("task push", repo, nil); !named(got, "in another folder") {
			t.Errorf("%s: steps %q, lost %q", name, said(got), lost(got))
		}
	}
}

func TestASourcedFileCarriesWhatItSets(t *testing.T) {
	t.Parallel()
	files := map[string]string{"env.sh": "export UPDATE_GOLDEN=1\n", "off.sh": "set +e\n", "web.sh": "cd web\n"}
	got := followed(". ./env.sh\ngo test ./...", files, nil)
	if want := []string{"UPDATE_GOLDEN=1"}; len(got.Steps) != 1 || !slices.Equal(got.Steps[0].Vars, want) {
		t.Errorf("env: steps %q", said(got))
	}
	if got := said(followed("source ./off.sh\na\nb", files, nil)); !slices.Equal(got, []string{"~a", "b"}) {
		t.Errorf("off: steps %q", got)
	}
	if got := followed(". ./web.sh\nnpm test", files, nil); !named(got, "in another folder") {
		t.Errorf("web: lost %q", lost(got))
	}
	husky := followed(". \"$(dirname -- \"$0\")/_/husky.sh\"\na", nil, nil)
	if len(husky.Lost) != 0 || !slices.Contains(said(husky), "a") {
		t.Errorf("husky: steps %q, lost %q", said(husky), lost(husky))
	}
	// a husky.sh the project tracks may set anything
	own := followed(". \"$(dirname -- \"$0\")/_/husky.sh\"\na", map[string]string{".husky/_/husky.sh": "set +e\n"}, nil)
	if !named(own, "husky.sh") {
		t.Errorf("own husky: steps %q, lost %q", said(own), lost(own))
	}
}

func TestAGroupsVariablesAndATaskfilesDotenvAreSeen(t *testing.T) {
	t.Parallel()
	red, _ := judged(map[string]string{"lefthook.yml": "pre-push:\n  jobs:\n    - env:\n        UPDATE_GOLDEN: 1\n      group:\n        jobs:\n          - run: go test -count=1 ./...\n"})
	if !slices.Contains(red, audit.KeyGolden) {
		t.Errorf("group env: found %q", red)
	}
	for name, tasks := range map[string]string{
		"of the file": "version: '3'\ndotenv: ['.env']\ntasks:\n  push:\n    cmds: [go test ./...]\n",
		"of a task":   "version: '3'\ntasks:\n  push:\n    deps: [unit]\n  unit:\n    dotenv: ['.env']\n    cmds: [go test ./...]\n",
	} {
		if got := followGates("task push", fstest.MapFS{"Taskfile.yml": {Data: []byte(tasks)}}, nil); !named(got, "dotenv") {
			t.Errorf("%s: lost %q", name, lost(got))
		}
	}
}

func TestARingAndAMissingTaskOfATaskfileAreNamed(t *testing.T) {
	t.Parallel()
	const head = "version: '3'\ntasks:\n"
	for why, tasks := range map[string]string{
		"call each other": head + "  push:\n    cmds: [task: b]\n  b:\n    cmds: [task: push]\n",
		"no task nothing": head + "  push:\n    deps: [nothing]\n",
	} {
		if got := followGates("task push", fstest.MapFS{"Taskfile.yml": {Data: []byte(tasks)}}, nil); !named(got, why) {
			t.Errorf("%s: lost %q", why, lost(got))
		}
	}
	twice := head + "  push:\n    deps: [a, b]\n  a:\n    deps: [c]\n  b:\n    deps: [c]\n  c:\n    cmds: [go test ./...]\n"
	if got := followGates("task push", fstest.MapFS{"Taskfile.yml": {Data: []byte(twice)}}, nil); len(got.Lost) != 0 {
		t.Errorf("twice: lost %q", lost(got))
	}
}

func TestAVariableAmongATestRunsFlagsIsNamed(t *testing.T) {
	t.Parallel()
	for _, hook := range []string{"go test -count=1 $FLAGS ./...", "go test -count=1 \"$PKG\"", "GOFLAGS=$X go test ./...", "vitest run $ARGS"} {
		if got := followed(hook, nil, nil); !named(got, "flags hold a variable") {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
	for _, hook := range []string{"go test -count=1 -coverprofile=$OUT ./...", "go build $FLAGS ./..."} {
		if got := followed(hook, nil, nil); len(got.Lost) != 0 {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
}

func TestAProgramThatRunsAnythingIsNamed(t *testing.T) {
	t.Parallel()
	files := map[string]string{"tools/gate.mjs": "#!/usr/bin/env node\n", "tools/gate.py": "print(1)\n", "tools/gate": "#!/usr/bin/env python3\n", "tools/blob": "x\n"}
	foreign := func(f audit.Followed) bool { return len(f.Lost) == 1 && f.Lost[0].Foreign }
	for _, hook := range []string{
		"node tools/gate", "node .", "python3 -m gate", "perl x.pl", "php x.php", "npx tsx x.ts", "zsh x.sh", "node -e 'x()'", "cat x | python3",
		"./tools/gate.mjs", "./tools/gate.py", "./tools/gate",
	} {
		if got := followed(hook, files, nil); !foreign(got) {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
	for _, hook := range []string{"eval \"$CMD\"", "go run ./tools/gate", "go tool x", "just check", "./tools/blob"} {
		if got := followed(hook, files, nil); len(got.Lost) != 1 || got.Lost[0].Foreign {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
	for _, hook := range []string{"node --version", "go tool golangci-lint run", "go tool cover -func=c.out", "go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.1.0 run", "go -C tools vet ./..."} {
		if got := followed(hook, files, nil); len(got.Lost) != 0 || len(got.Steps) != 1 {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
}

func TestTheOptionsOfAShellAndAWrapperAreRead(t *testing.T) {
	t.Parallel()
	files := map[string]string{"t.sh": "a\nb\n"}
	for _, c := range []struct {
		hook string
		want []string
	}{
		{"bash --noprofile t.sh", []string{"~a", "b"}},
		{"bash --norc -e t.sh", []string{"a", "b"}},
		{"bash -euo pipefail t.sh", []string{"a", "b"}},
		{"timeout -s KILL 5 go test -count=1 ./p", []string{"go test -count=1 ./p"}},
		{"timeout --signal=KILL -k 2 5 go list", []string{"go list"}},
		{"nice -n 5 go list", []string{"go list"}},
		{"env -u X go list", []string{"go list"}},
		{"env -i go list", []string{"go list"}},
		{"sudo -u me go list", []string{"go list"}},
	} {
		got := followed(c.hook, files, nil)
		if !slices.Equal(said(got), c.want) || len(got.Lost) != 0 {
			t.Errorf("%q: steps %q, lost %q, want %q", c.hook, said(got), lost(got), c.want)
		}
	}
	if got := followed("env -C web npm test", files, nil); !named(got, "env is given -C") {
		t.Errorf("env -C: lost %q", lost(got))
	}
}

func TestOnlyWhatStopsTheShellIsHeld(t *testing.T) {
	t.Parallel()
	for hook, want := range map[string][]string{
		"a && b &\nc":                     {"~a", "~b", "c"},
		"{ a; } &\nb":                     {"~a", "b"},
		"! { a; }\nb":                     {"~a", "b"},
		"set +e\na || exit 1\nb":          {"a", "~exit 1", "b"},
		"set +e\na || { e; exit 1; }\nb":  {"a", "~e", "~exit 1", "b"},
		"set +e\na || false\nb":           {"~a", "~false", "b"},
		"set +e\na || { e; exit; }\nb":    {"~a", "~e", "~exit", "b"},
		"set +e\n{ a || exit 1; } &\nb":   {"~a", "~exit 1", "b"},
		"set +e\n! a || exit 1\nb":        {"~a", "~exit 1", "b"},
		"set +e\na || { exit 1; } \nc\nd": {"a", "~exit 1", "~c", "d"},
	} {
		if got := said(followed(hook, nil, nil)); !slices.Equal(got, want) {
			t.Errorf("%q: steps %q, want %q", hook, got, want)
		}
	}
}

func TestTheTestRulesHoldWhatAShellHandsOn(t *testing.T) {
	t.Parallel()
	for hook, want := range map[string]string{
		"GOFLAGS=-count=1\ngo test ./...":                                            audit.KeyCached,
		"export GOFLAGS=-count=1\ngo test ./...":                                     "",
		"GOFLAGS=-count=1\nexport GOFLAGS\ngo test ./...":                            "",
		"set -a\nGOFLAGS=-count=1\ngo test ./...":                                    "",
		"go test -count=1 -run '^$' -bench=. ./...\ngo test -count=1 -run TestX ./p": audit.KeySelected,
		"go test -count=1 ./... -args -update":                                       audit.KeyGolden,
	} {
		red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\n"})
		if strings.Join(red, " ") != want {
			t.Errorf("%q: found %q, want %q", hook, red, want)
		}
	}
	// a step lost before a commit is not one of the push
	red, open := judged(map[string]string{"hooks/pre-commit": "#!/bin/sh\npython3 x.py\n", "hooks/pre-push": "#!/bin/sh\nset -e\ngo test -count=1 ./...\n"})
	if len(red) != 0 || !slices.Equal(open, []string{"gragas " + audit.KeyGolden}) {
		t.Errorf("pre-commit: found %q, not judged %q", red, open)
	}
}

func TestAStepLostOutsideThePushHookHidesNothingItLacks(t *testing.T) {
	t.Parallel()
	reusable := "jobs:\n  t:\n    uses: o/r/.github/workflows/w.yml@v1\n"
	noHook := map[string]string{"tools/leak.sh": sh, ".github/workflows/c.yml": reusable}
	if red, open := ownScripts(noHook); red != 1 || open {
		t.Errorf("no push hook: %d findings, open %v", red, open)
	}
	python := "jobs:\n  t:\n    steps:\n      - run: python3 x.py\n"
	noLint := pushed("node --check tools/count.mjs\nnode --test", ".github/workflows/c.yml", python)
	if red, open := ownScripts(noLint); red != 1 || open {
		t.Errorf("no lint: %d findings, open %v", red, open)
	}
	for name, hook := range map[string]string{
		"|| true after make": "make check || true",
		"a push hook's own":  "shellcheck tools/leak.sh\nnode --check tools/count.mjs\npython3 x.py",
	} {
		files := pushed(hook, "Makefile", "check:\nshellcheck tools/leak.sh\nnode --check tools/count.mjs\nnode --test")
		if red, open := ownScripts(files); red != 0 || !open {
			t.Errorf("%s: %d findings, open %v", name, red, open)
		}
	}
	// a step lost before a commit leaves a whole push hook a pass
	files := pushed("shellcheck tools/leak.sh\nnode --check tools/count.mjs\nnode --test", "hooks/pre-commit", "#!/bin/sh\npython3 x.py\n")
	if red, open := ownScripts(files); red != 0 || open {
		t.Errorf("python before a commit: %d findings, open %v", red, open)
	}
}

func TestAWrapperWithNothingBehindItIsNoInterpreter(t *testing.T) {
	t.Parallel()
	for _, hook := range []string{"npx --version", "npx --yes", "npm exec --", "pnpm exec"} {
		if got := followed(hook, nil, nil); len(got.Lost) != 0 {
			t.Errorf("%q: lost %q", hook, lost(got))
		}
	}
}

func TestTheBoundIsHeardByEveryKey(t *testing.T) {
	t.Parallel()
	const whole = "jobs:\n  t:\n    steps:\n      - run: go test -count=1 ./...\n"
	diamond := func(files map[string]string) map[string]string {
		for i := range 31 {
			files[fmt.Sprintf("d/s%d.sh", i)] = fmt.Sprintf("sh d/s%d.sh\nsh d/s%d.sh\n", i+1, i+1)
		}
		files["d/s31.sh"] = "true\n"
		return files
	}
	_, open := judged(diamond(map[string]string{
		"hooks/pre-commit": "#!/bin/sh\nsh d/s0.sh\n", "hooks/pre-push": "#!/bin/sh\ngo test ./...\n", ".github/workflows/c.yml": whole,
	}))
	for _, key := range []string{audit.KeyCached, audit.KeySelected} {
		if !slices.Contains(open, "gragas "+key) {
			t.Errorf("before a commit: %s is judged, not judged %q", key, open)
		}
	}
	seen := diamond(pushed("shellcheck tools/leak.sh\nnode --check tools/count.mjs\nnode --test", ".github/workflows/z.yml", "jobs:\n  t:\n    steps:\n      - run: sh d/s0.sh\n"))
	if red, open := ownScripts(seen); red != 0 || !open {
		t.Errorf("all seen before the bound: %d findings, open %v", red, open)
	}
	files := diamond(pushed("shellcheck tools/leak.sh\nnode --check tools/count.mjs\nnode --test", ".github/workflows/c.yml", "jobs:\n  t:\n    steps:\n      - run: sh d/s0.sh\n"))
	if red, open := ownScripts(files); red != 0 || !open {
		t.Errorf("workflow: %d findings, open %v", red, open)
	}
}

func TestPipefailIsNotHandedToAProgram(t *testing.T) {
	t.Parallel()
	files := map[string]string{"x.sh": "#!/bin/bash -e\nshellcheck x | tee log\n"}
	for hook, want := range map[string][]string{
		"set -euo pipefail\n./x.sh":  {"~shellcheck x", "tee log"},
		"bash -e -o pipefail x.sh":   {"shellcheck x", "tee log"},
		"set -euo pipefail\nsh x.sh": {"~shellcheck x", "tee log"},
	} {
		if got := said(followed(hook, files, nil)); !slices.Equal(got, want) {
			t.Errorf("%q: steps %q, want %q", hook, got, want)
		}
	}
}

func TestAStepInAnotherFolderDoesNotStandForTheRoot(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, text, red string }{
		"cd":              {"hooks/pre-push", "#!/bin/sh\nset -e\ngo test -count=1 -run TestX ./p\ncd web && go test -count=1 ./...\n", audit.KeySelected},
		"both there":      {"hooks/pre-push", "#!/bin/sh\nset -e\ncd web\ngo test -count=1 -run TestX ./p\ngo test -count=1 ./...\n", ""},
		"cd . stays":      {"hooks/pre-push", "#!/bin/sh\nset -e\ngo test -count=1 -run TestX ./p\ncd web\ncd .\ngo test -count=1 ./...\n", audit.KeySelected},
		"a lefthook root": {"lefthook.yml", "pre-push:\n  jobs:\n    - run: go test -count=1 -run TestX ./p\n    - root: web/\n      run: go test -count=1 ./...\n", audit.KeySelected},
		"red stays red":   {"hooks/pre-push", "#!/bin/sh\nset -e\ncd web\ngo test ./...\n", audit.KeyCached},
	} {
		if red, _ := judged(map[string]string{c.file: c.text}); strings.Join(red, " ") != c.red {
			t.Errorf("%s: found %q, want %q", name, red, c.red)
		}
	}
	for _, lint := range []string{"cd web && npx eslint .", "cd web && shellcheck *.sh"} {
		hook := "node --test\nshellcheck tools/leak.sh\n" + lint
		if strings.Contains(lint, "shellcheck") {
			hook = "node --test\nnode --check tools/count.mjs\n" + lint
		}
		found, rows := ownScriptsSaid(pushed(hook))
		if len(found) != 0 || len(rows) != 1 || !strings.Contains(fmt.Sprint(rows), "after `cd web`") {
			t.Errorf("%q: found %+v, rows %+v", lint, found, rows)
		}
	}
}

func TestASyntaxCheckRunsNothingOfTheScript(t *testing.T) {
	t.Parallel()
	files := map[string]string{"t.sh": "UPDATE_GOLDEN=1 go test ./...\n"}
	for _, hook := range []string{"bash -n t.sh", "sh -o noexec t.sh", "bash -en t.sh"} {
		if got := followed(hook, files, nil); !slices.Equal(said(got), []string{hook}) || len(got.Lost) != 0 {
			t.Errorf("%q: steps %q, lost %q", hook, said(got), lost(got))
		}
	}
}

func TestOnlyANumberOtherThanZeroIsASureExit(t *testing.T) {
	t.Parallel()
	got := said(followed("set +e\na || { e; exit $?; }\nb", nil, nil))
	if len(got) == 0 || got[0] != "~a" {
		t.Errorf("steps %q", got)
	}
}

func TestTheCopiesOfVariablesAreInTheBound(t *testing.T) {
	t.Parallel()
	got := followed(strings.Repeat("export a=1\n", 4000), nil, nil)
	if !strings.Contains(strings.Join(lost(got), ";"), "more than gragas follows") {
		t.Errorf("lost %q", lost(got))
	}
	steps := followed("export a=1\nb\nc", nil, nil).Steps
	if len(steps) != 2 || &steps[0].Vars[0] != &steps[1].Vars[0] {
		t.Errorf("each step keeps a copy of its own: %+v", steps)
	}
}

func TestTheRulesAskOfAWholeRunOnce(t *testing.T) {
	t.Parallel()
	for _, n := range []int{100, 400} {
		f := followed(strings.Repeat("go test -run X ./p\n", n), nil, nil)
		if got := audit.WholeAsks(f); got != n {
			t.Errorf("%d runs: asked %d times", n, got)
		}
	}
}

func TestWhatABranchSetsCountsAsSet(t *testing.T) {
	t.Parallel()
	files := map[string]string{"env.sh": "export UPDATE_GOLDEN=1\n"}
	for _, hook := range []string{
		"if [ -n \"$CI\" ]; then export UPDATE_GOLDEN=1; fi",
		"if [ -n \"$CI\" ]; then . ./env.sh; fi",
		"for x in a; do declare -x UPDATE_GOLDEN=1; done",
		"[ -z \"$CI\" ] || export UPDATE_GOLDEN=1",
		"[ -z \"$CI\" ] || . ./env.sh",
		"export UPDATE_GOLDEN\nUPDATE_GOLDEN=1",
		"declare -x UPDATE_GOLDEN=1",
		"typeset -x UPDATE_GOLDEN=1",
	} {
		all := map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\ngo test -count=1 ./...\n", "env.sh": files["env.sh"]}
		if red, _ := judged(all); !slices.Equal(red, []string{audit.KeyGolden}) {
			t.Errorf("%q: found %q", hook, red)
		}
	}
	for _, hook := range []string{"set -e\nif x; then set +e; fi\na\nb", "set +e\nx && set -e\na\nb"} {
		if got := said(followed(hook, nil, nil)); !slices.Contains(got, "~a") {
			t.Errorf("%q: steps %q", hook, got)
		}
	}
	// what a branch sets passes nothing
	for _, hook := range []string{
		"x && export GOFLAGS=-count=1", "x || export GOFLAGS=-count=1", "if x; then export GOFLAGS=-count=1; fi",
		"if x; then GOFLAGS=-count=1; fi\nexport GOFLAGS",
	} {
		red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\ngo test ./...\n"})
		if !slices.Equal(red, []string{audit.KeyCached}) {
			t.Errorf("%q: found %q", hook, red)
		}
	}
	for _, hook := range []string{"[ -d web ] || cd web\nnpm test", "builtin cd web\nnpm test", "if x; then cd web; fi\nnpm test"} {
		if got := followed(hook, map[string]string{"package.json": `{"scripts":{"test":"vitest run"}}`}, nil); len(got.Lost) == 0 {
			t.Errorf("%q: nothing is lost, steps %q", hook, said(got))
		}
	}
}

func TestAProgramOfTheProjectIsNoKnownChecker(t *testing.T) {
	t.Parallel()
	files := map[string]string{"go.mod": "module example.com/app\n"}
	for _, hook := range []string{"go run ./tools/golangci-lint", "go run ./tools/gotestsum ./...", "go run example.com/app/tools/golangci-lint"} {
		if got := followed(hook, files, nil); len(got.Steps) != 0 || len(got.Lost) != 1 {
			t.Errorf("%q: steps %q lost %q", hook, said(got), lost(got))
		}
	}
	if got := followed("go run github.com/golangci/golangci-lint/cmd/golangci-lint@v1 run", files, nil); len(got.Lost) != 0 {
		t.Errorf("lost %q", lost(got))
	}
}

func TestACallThatRunsWhatIsNotReadIsNamed(t *testing.T) {
	t.Parallel()
	for _, hook := range []string{"python3.12 x.py", "bun x.ts", "pwsh ./gate.ps1", "npx $TOOL run"} {
		if got := followed(hook, nil, nil); len(got.Lost) != 1 {
			t.Errorf("%q: steps %q lost %q", hook, said(got), lost(got))
		}
	}
	for _, hook := range []string{"bash -c -e 'go test -update ./p'", "sh -c -- 'go test -update ./p'"} {
		if got := said(followed(hook, nil, nil)); !slices.Equal(got, []string{"go test -update ./p"}) {
			t.Errorf("%q: steps %q", hook, got)
		}
	}
}

func names(line string, n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, line, i)
	}
	return b.String()
}

func TestNoStepIsAddedPastTheBoundWithinAStatement(t *testing.T) {
	t.Parallel()
	for name, hook := range map[string]func(int) string{
		"an if":   func(n int) string { return "if x; then\n" + strings.Repeat("export a=1\nb=1 c\n", n) + "fi" },
		"a chain": func(n int) string { return "x" + names(" && export a%d=1 && b=1 c", n) },
		"a body":  func(n int) string { return "f() {\n" + strings.Repeat("export a=1\nb=1 c\n", n) + "}" },
	} {
		one, two := len(followed(hook(4000), nil, nil).Steps), len(followed(hook(8000), nil, nil).Steps)
		if one >= 4000 || two > one {
			t.Errorf("%s: %d steps, and %d at twice the length", name, one, two)
		}
	}
	for _, hook := range []string{"export" + strings.Repeat(" a=1", 8000), "make" + strings.Repeat(" a=1", 8000)} {
		if got := lost(followed(hook, nil, nil)); !strings.Contains(strings.Join(got, ";"), "more than gragas follows") {
			t.Errorf("%.10q: lost %.200q", hook, got)
		}
	}
}

func TestAFileOfTheProjectIsReadOnceForAllItsCommands(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"go.mod":       strings.Repeat("// x\n", 2000) + "module example.com/app\n",
		"package.json": `{"scripts":{"a":"true"}}`,
	}
	for _, line := range []string{"go vet\n", "npm run a\n"} {
		work := func(n int) int {
			parsed := 0
			f := followed(strings.Repeat(line, n), files, nil)
			parsed += f.Parsed
			return parsed
		}
		if one, many := work(1), work(50); one != 1 || many != 1 {
			t.Errorf("%q: parsed %d times for one command, %d for 50", line, one, many)
		}
	}
}

func TestEachArmStartsFromBeforeItsBranch(t *testing.T) {
	t.Parallel()
	const toTop = `cd "$(git rev-parse --show-toplevel)"`
	for hook, want := range map[string]string{
		"if x; then export UPDATE_GOLDEN=1; else export UPDATE_GOLDEN=0; fi":                 audit.KeyGolden,
		"case $x in a) export UPDATE_GOLDEN=1 ;; *) export UPDATE_GOLDEN=0 ;; esac":          audit.KeyGolden,
		"if x; then UPDATE_GOLDEN=1; else UPDATE_GOLDEN=0; fi\nexport UPDATE_GOLDEN":         audit.KeyGolden,
		"if x; then export UPDATE_GOLDEN; fi\nUPDATE_GOLDEN=1":                               audit.KeyGolden,
		"if x; then :; elif y; then export UPDATE_GOLDEN=1; else export UPDATE_GOLDEN=0; fi": audit.KeyGolden,
		"set -a\nif x; then set +a; fi\nUPDATE_GOLDEN=1":                                     audit.KeyGolden,
		"x && set -a\nUPDATE_GOLDEN=1":                                                       audit.KeyGolden,
		"if x; then export GOFLAGS=-run=TestX; else export GOFLAGS=-count=1; fi":             audit.KeyCached + " " + audit.KeySelected,
		"if x; then set -a; fi\nGOFLAGS=-count=1":                                            audit.KeyCached,
		"x && set -a\nGOFLAGS=-count=1":                                                      audit.KeyCached,
	} {
		red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\ngo test ./...\n"})
		if want == audit.KeyGolden {
			red = slices.DeleteFunc(red, func(k string) bool { return k == audit.KeyCached })
		}
		slices.Sort(red)
		if got := strings.Join(red, " "); got != want {
			t.Errorf("%q: found %q, want %q", hook, got, want)
		}
	}
	if got := said(followed("if x; then set +e; else set -e; fi\na\nb", nil, nil)); !slices.Contains(got, "~a") {
		t.Errorf("set +e in one arm: %q", got)
	}
	files := map[string]string{"package.json": `{"scripts":{"test":"vitest run"}}`}
	if got := followed("if x; then cd web; else "+toTop+"; fi\nnpm test", files, nil); len(got.Lost) == 0 {
		t.Errorf("nothing is lost, steps %q", said(got))
	}
}

func TestAFolderThatIsNotKnownPairsNoRuns(t *testing.T) {
	t.Parallel()
	const some, all = "go test -count=1 -run X ./p", "go test -count=1 ./..."
	for name, hook := range map[string]string{
		"two cd":           "(cd web && cd app && " + some + ")\n(cd app && " + all + ")",
		"two variables":    "(cd \"$A\" && " + some + ")\n(cd \"$B\" && " + all + ")",
		"one arm moves":    some + "\nif x; then cd web; fi\n" + all,
		"up from a folder": "(cd web/.. && " + some + ")\n" + all,
	} {
		red, open := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\n"})
		if len(red) != 0 || !slices.Contains(open, "gragas "+audit.KeySelected) {
			t.Errorf("%s: found %q, not judged %q", name, red, open)
		}
	}
	red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + some + "\ngo -C web test -count=1 ./...\n"})
	if !slices.Equal(red, []string{audit.KeySelected}) {
		t.Errorf("go -C: found %q", red)
	}
	both := "#!/bin/sh\nset -e\ngo -C web test -count=1 -run X ./p\ncd web\n" + all + "\n"
	if red, open := judged(map[string]string{"hooks/pre-push": both}); len(red)+len(open) != 0 {
		t.Errorf("go -C beside cd: found %q, not judged %q", red, open)
	}
	if found, rows := ownScriptsSaid(map[string]string{
		"tools/leak.sh": sh, "hooks/pre-push": "#!/bin/sh\nset -e\nshellcheck tools/leak.sh\ngo -C web test ./...\n",
	}); len(found) != 0 || len(rows) != 1 {
		t.Errorf("go -C for the scripts: found %+v, rows %+v", found, rows)
	}
}

func TestASureAssignmentEndsWhatMayHaveBeenSet(t *testing.T) {
	t.Parallel()
	const maybe = "if x; then export UPDATE_GOLDEN=1; fi\n"
	for hook, want := range map[string]int{
		maybe + "UPDATE_GOLDEN=0 go test -count=1 ./...":                                             0,
		maybe + "export UPDATE_GOLDEN=0\ngo test -count=1 ./...":                                     0,
		maybe + "unset UPDATE_GOLDEN\ngo test -count=1 ./...":                                        0,
		"if x; then export UPDATE_GOLDEN=0; else export UPDATE_GOLDEN=1; fi\ngo test -count=1 ./...": 1,
		"export GOFLAGS=-count=1\nunset GOFLAGS\ngo test ./...":                                      1,
		"if x; then export GOFLAGS=-count=1; else go test ./...; fi":                                 1,
		"if x; then\nx && export GOFLAGS=-count=1\ngo test ./...\nfi":                                1,
		"for f in a; do export GOFLAGS=-count=1; done\ngo test ./...":                                1,
	} {
		red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\n"})
		if len(red) != want {
			t.Errorf("%q: found %q", hook, red)
		}
	}
}

func TestEveryCopyOfVariablesIsCounted(t *testing.T) {
	t.Parallel()
	// a value that was set many times is one value it may have
	local := "if x; then\n" + strings.Repeat("A=1\n", 100) + "fi\n" + strings.Repeat("export A\n", 100) + "true"
	got := followed(local, nil, nil)
	if last := got.Steps[len(got.Steps)-1]; got.Over || len(last.May) > 2 {
		t.Errorf("export of local names: over %t, %d values", got.Over, len(last.May))
	}
	for name, hook := range map[string]string{
		"make":               "make" + names(" A%d=1", 8000),
		"assignments of one": names("A%d=1 ", 8000),
	} {
		if got := followed(hook, nil, nil); !got.Over {
			t.Errorf("%s: within the bound, lost %.200q", name, lost(got))
		}
	}
}

func TestBunRunsAScriptOnlyWhereOneIsGiven(t *testing.T) {
	t.Parallel()
	if got := followed("bun build src/index.ts\nbun test a.test.ts", nil, nil); len(got.Lost) != 0 {
		t.Errorf("lost %q", lost(got))
	}
}

func TestTheFolderOfAGoCommandIsReadInEverySpelling(t *testing.T) {
	t.Parallel()
	const some = "go test -count=1 -run X ./p\n"
	for _, hook := range []string{
		some + "go test -C web -count=1 ./...",
		some + "go test -C=web -count=1 ./...",
		some + "go --C=web test -count=1 ./...",
		some + "gotestsum -- -C web -count=1 ./...",
	} {
		red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + hook + "\n"})
		if !slices.Equal(red, []string{audit.KeySelected}) {
			t.Errorf("%q: found %q", hook, red)
		}
	}
	red, _ := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\ngo test -count=1 ./...\ngo -C=web test ./...\n"})
	if !slices.Equal(red, []string{audit.KeyCached}) {
		t.Errorf("go -C=web: found %q", red)
	}
	for _, line := range []string{"go test -C web ./...", "go -C=web test ./..."} {
		found, rows := ownScriptsSaid(map[string]string{"tools/leak.sh": sh, "hooks/pre-push": "#!/bin/sh\nset -e\nshellcheck tools/leak.sh\n" + line + "\n"})
		if len(found) != 0 || len(rows) != 1 {
			t.Errorf("%q: found %+v, rows %+v", line, found, rows)
		}
	}
}

func TestGoingBackAndStayingAreReadAsTheyAre(t *testing.T) {
	t.Parallel()
	const some, all = "go test -count=1 -run X ./p", "go test -count=1 ./..."
	red, open := judged(map[string]string{"hooks/pre-push": "#!/bin/bash\nset -e\npushd web\n" + some + "\npopd\n" + all + "\n"})
	if len(red) != 0 || !slices.Contains(open, "gragas "+audit.KeySelected) {
		t.Errorf("popd: found %q, not judged %q", red, open)
	}
	for _, move := range []string{"cd \".\"\n" + all, "go -C ./ test -count=1 ./..."} {
		red, open := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + some + "\n" + move + "\n"})
		if len(red) != 0 || len(open) != 0 {
			t.Errorf("%q: found %q, not judged %q", move, red, open)
		}
	}
}

func TestWordsReadForEachValueAreInTheBound(t *testing.T) {
	t.Parallel()
	run := "go test" + strings.Repeat(" a", 2000) + "\n"
	values := "if x; then\n" + names("export GOFLAGS=-a%d\n", 400) + "fi\n"
	if followed(strings.Repeat(run, 100), nil, nil).Over {
		t.Error("runs with no value to ask are past the bound")
	}
	if got := followed(values+strings.Repeat(run, 100), nil, nil); !got.Over {
		t.Errorf("within the bound with %d steps", len(got.Steps))
	}
}

func TestATasksFolderHoldsItsIncludesFolder(t *testing.T) {
	t.Parallel()
	const task = "version: '3'\ntasks:\n  t:\n    dir: sub\n    cmds:\n      - go test ./...\n"
	got := followGates("task a:t\ntask b:t", fstest.MapFS{
		"Taskfile.yml": {Data: []byte("version: '3'\nincludes:\n  a: {taskfile: ./A.yml, dir: ./a}\n  b: {taskfile: ./B.yml, dir: ./b}\n")},
		"A.yml":        {Data: []byte(task)},
		"B.yml":        {Data: []byte(task)},
	}, nil)
	if len(got.Steps) != 2 || got.Steps[0].Away == got.Steps[1].Away {
		t.Errorf("steps %q, lost %q", said(got), lost(got))
	}
}

func TestTheLengthOfGOFLAGSIsInTheBoundForEveryRun(t *testing.T) {
	t.Parallel()
	runs := strings.Repeat("go test\n", 200)
	long := `GOFLAGS="` + strings.Repeat("a ", 20000) + `"`
	for name, hook := range map[string]string{
		"sure": "export " + long + "\n" + runs,
		"may":  "if x; then export " + long + "; fi\n" + runs,
	} {
		if !followed(hook, nil, nil).Over {
			t.Errorf("%s: within the bound", name)
		}
	}
	if followed("export GOFLAGS=-count=1\n"+runs, nil, nil).Over {
		t.Error("a short value is past the bound")
	}
}

func TestTheTopOfTheDiskIsNotTheRoot(t *testing.T) {
	t.Parallel()
	const some, all = "go test -count=1 -run X ./p", "go test -count=1 ./..."
	for _, move := range []string{"cd /\n" + all, "go -C / test -count=1 ./..."} {
		red, open := judged(map[string]string{"hooks/pre-push": "#!/bin/sh\nset -e\n" + some + "\n" + move + "\n"})
		if len(red) != 0 || !slices.Contains(open, "gragas "+audit.KeySelected) {
			t.Errorf("%q: found %q, not judged %q", move, red, open)
		}
	}
}
