package audit_test

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// interpreters are the programs of the words file whose scripts are not read.
// A list that cannot be read is empty, and the cases that name one fail.
func interpreters() []string {
	out, _ := shippedList("script_interpreters")
	return out
}

// followed follows one hook that stops at a failed line, over files and the
// targets a Makefile or Taskfile is said to hold.
func followed(hook string, files map[string]string, targets map[string]audit.Target) audit.Followed {
	return audit.Follow(audit.FollowInput{
		GoCheckers:   []string{"golangci-lint"},
		Interpreters: interpreters(),
		Tracked:      slices.Collect(maps.Keys(files)),
		Gates:        []audit.GateText{{File: "hooks/pre-push", Text: hook, Errexit: true}},
		Read: func(name string) (string, error) {
			if text, ok := files[name]; ok {
				return text, nil
			}
			return "", fs.ErrNotExist
		},
		Target: func(tool, name string) (audit.Target, string) {
			if t, ok := targets[tool+" "+name]; ok {
				return t, ""
			}
			return audit.Target{}, "there is no " + tool + " target " + name
		},
	})
}

// said is each step as its words, a step whose failing stops nothing marked ~.
func said(f audit.Followed) []string {
	var out []string
	for _, s := range f.Steps {
		line := strings.Join(s.Words, " ")
		if !s.Counts {
			line = "~" + line
		}
		out = append(out, line)
	}
	return out
}

func lost(f audit.Followed) []string {
	var out []string
	for _, l := range f.Lost {
		out = append(out, l.Why)
	}
	return out
}

func TestAHookIsFollowedIntoWhatItCalls(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"package.json":   `{"scripts":{"test":"vitest run","pretest":"tsc","gate":"sh tools/check.sh"}}`,
		"tools/check.sh": "#!sh\nset -e\nshellcheck a.sh\n",
		"t.sh":           "#!env bash\nset -eu\ngo test ./...\n",
	}
	targets := map[string]audit.Target{
		"make check": {File: "Makefile", Calls: []string{"lint"}, Runs: []audit.TargetRun{{Text: "node --test"}}},
		"make lint":  {File: "Makefile", Runs: []audit.TargetRun{{Text: "eslint .", Forgiven: true}}},
		"task push":  {File: "Taskfile.yml", Runs: []audit.TargetRun{{Text: "go vet ./..."}}},
	}
	for _, c := range []struct {
		hook string
		want []string
	}{
		{"npm test", []string{"tsc", "vitest run"}},
		{"npm run gate", []string{"shellcheck a.sh"}},
		{"yarn gate", []string{"shellcheck a.sh"}},
		{"./t.sh", []string{"go test ./..."}},
		{"exec make check", []string{"~eslint .", "node --test"}},
		{"make -s check lint", []string{"~eslint .", "node --test", "~eslint ."}},
		{"task push", []string{"go vet ./..."}},
		{"sh -c 'go build ./...'", []string{"go build ./..."}},
		{"env A=1 time go list", []string{"go list"}},
		{"command -v shellcheck\necho done", []string{"command -v shellcheck", "echo done"}},
	} {
		got := followed(c.hook, files, targets)
		if !slices.Equal(said(got), c.want) || len(got.Lost) != 0 {
			t.Errorf("%q: steps %q, lost %q, want %q", c.hook, said(got), lost(got), c.want)
		}
	}
}

func TestWhatAHookCannotBeFollowedThroughIsNamed(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"package.json":  `{"scripts":{"a":"npm run b","b":"npm run a","test":"vitest","pretest":"tsc"}}`,
		"tools/gate.py": "print(1)\n",
	}
	for hook, why := range map[string]string{
		"npm run a":               "`npm run a` and `npm run b` call each other",
		"make check":              "there is no make target check",
		"make -n check":           "make is given -n",
		"./bin/gate":              "bin/gate is not a file of the project",
		"./tools/gate.py":         "tools/gate.py is not a shell script",
		"$CHECK":                  "the program's name holds a variable",
		"sh \"$ROOT/check.sh\"":   "the script's path holds a variable",
		"bash ../shared/check.sh": "../shared/check.sh is outside the project",
		"yarn gate":               "yarn gate names no script of package.json",
		"pnpm run test":           "pnpm may not run the scripts before and after test",
		"npm run missing":         "package.json has no script missing",
		"npm --prefix web test":   "npm is given an option before the script",
		"npm test -- -u":          "arguments are handed to the script test",
		"ls | xargs sh":           "xargs runs what it is given",
		"if true; then":           "hooks/pre-push does not parse as shell",
	} {
		got := followed(hook, files, nil)
		if !slices.ContainsFunc(lost(got), func(s string) bool { return strings.Contains(s, why) }) {
			t.Errorf("%q: lost %q, want %q", hook, lost(got), why)
		}
	}
}

func TestAStepWhoseFailingStopsNothingIsMarked(t *testing.T) {
	t.Parallel()
	for hook, want := range map[string][]string{
		"a\nb":                   {"a", "b"},
		"a || true\nb":           {"~a", "~true", "b"},
		"a || exit 1\nb":         {"a", "~exit 1", "b"},
		"a && b\nc":              {"~a", "b", "c"},
		"a && b":                 {"a", "b"},
		"a | b\nc":               {"~a", "b", "c"},
		"set -o pipefail\na | b": {"a", "b"},
		"a &\nb":                 {"~a", "b"},
		"! a\nb":                 {"~a", "b"},
		"if a; then b; fi\nc":    {"~a", "~b", "c"},
		"set +e\na\nb":           {"~a", "b"},
		"x=$(a)\nb":              {"~a", "b"},
		"{ a; b; }":              {"a", "b"},
	} {
		if got := said(followed(hook, nil, nil)); !slices.Equal(got, want) {
			t.Errorf("%q: steps %q, want %q", hook, got, want)
		}
	}
}

func TestAStepHoldsItsVariablesAndTheWayToIt(t *testing.T) {
	t.Parallel()
	got := followed("export A=1\nB=2 make check", nil, map[string]audit.Target{
		"make check": {File: "Makefile", Runs: []audit.TargetRun{{Text: "C=3 go test ./...", Vars: []string{"D=4"}}}},
	})
	last := got.Steps[len(got.Steps)-1]
	if !slices.Equal(last.Vars, []string{"A=1", "B=2", "D=4", "C=3"}) {
		t.Errorf("vars %q", last.Vars)
	}
	if last.File != "hooks/pre-push" || last.Line != 2 || !slices.Equal(last.Chain, []string{"hooks/pre-push", "make check"}) {
		t.Errorf("at %s:%d by %q", last.File, last.Line, last.Chain)
	}
}

// A program a package manager installed, called by its path, is the command of
// that name.
func TestAnInstalledProgramIsReadAsItsName(t *testing.T) {
	t.Parallel()
	for hook, want := range map[string][]string{
		"node_modules/.bin/vitest run":                {"vitest run"},
		"{{.TOOLS}}/golangci-lint run":                {"golangci-lint run"},
		"npx vitest run":                              {"npx vitest run"},
		"npx vitest@3 run":                            {"npx vitest@3 run"},
		"npx --yes vitest run":                        {"npx --yes vitest run"},
		"npx -y --no-install -q -- vitest run":        {"npx -y --no-install -q -- vitest run"},
		"bunx --bun --silent vitest run":              {"bunx --bun --silent vitest run"},
		"npm exec vitest -- --package=x":              {"npm exec vitest -- --package=x"},
		"npx @biomejs/biome@2 check":                  {"npx @biomejs/biome@2 check"},
		"./node_modules/.bin/eslint .":                {"eslint ."},
		"web/node_modules/.bin/tsc --noEmit":          {"tsc --noEmit"},
		"env A=1 node_modules/.bin/vitest run":        {"vitest run"},
		"timeout 60 ./node_modules/.bin/vitest":       {"vitest"},
		"cd web && node_modules/.bin/vitest run":      {"cd web", "vitest run"},
		"node_modules/.bin/turbo run test":            {"turbo run test"},
		"node_modules/.bin/set +e\nshellcheck a\nb":   {"set +e", "shellcheck a", "b"},
		"node_modules/.bin/source x.sh\nshellcheck a": {"source x.sh", "shellcheck a"},
	} {
		got := followed(hook, nil, nil)
		if !slices.Equal(said(got), want) || len(lost(got)) != 0 {
			t.Errorf("%q: steps %q, lost %q, want %q and none lost", hook, said(got), lost(got), want)
		}
	}
}

// What the project tracks is never read as an installed program.
func TestAScriptOfTheProjectIsNoInstalledProgram(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		hook, tracked, why string
	}{
		{"node_modules/.bin/tsx x.ts", "", "tsx runs x.ts"},
		{"sh node_modules/.bin/vitest", "", "node_modules/.bin/vitest is not a file of the project"},
		{"../node_modules/.bin/vitest", "", "../node_modules/.bin/vitest is outside the project"},
		{"web/../node_modules/.bin/vitest", "", "node_modules/.bin/vitest is not a file of the project"},
		{"$DIR/node_modules/.bin/vitest", "", "the program's name holds a variable"},
		{`cd "$DIR" && node_modules/.bin/vitest`, "", "in a folder that is not known"},
		{"node_modules/.bin/vitest", "node_modules", "goes through node_modules, which the project tracks"},
		{"node_modules/.bin/vitest", "Node_Modules", "goes through Node_Modules, which the project tracks"},
		{"cd web && node_modules/.bin/vitest", "web/node_modules", "goes through web/node_modules, which the project tracks"},
		{"cd web && node_modules/.bin/vitest", "web/node_modules/.bin/vitest", "is run after `cd web`, in another folder"},
		// no path that is not plain is looked for at another than the one the shell runs
		{"{{.WEB}}/node_modules/.bin/vitest run", "web/node_modules/.bin/vitest", "the program's name holds a variable"},
		{"cd {{.WEB}}/app && node_modules/.bin/vitest", "web/app/node_modules/.bin/vitest", "in a folder that is not known"},
		{"cd w*b && node_modules/.bin/vitest run", "web/node_modules/.bin/vitest", "in a folder that is not known"},
		{`node_modules/.bin/vites\t -u`, "node_modules/.bin/vitest", "is not a file of the project"},
		{`cd w\eb && node_modules/.bin/vitest`, "web/node_modules/.bin/vitest", "in a folder that is not known"},
		// the shell may be elsewhere than a plain folder says: a program the project tracks anywhere is not read
		{"export CDPATH=a\ncd web\nnode_modules/.bin/vitest", "a/web/node_modules/.bin/vitest", "may be a/web/node_modules/.bin/vitest, which the project tracks"},
		{"set +e\ncd nosuch\nnode_modules/.bin/vitest", "node_modules/.bin/vitest", "may be node_modules/.bin/vitest, which the project tracks"},
		{"node_modules/.bin/vitest", "web/Node_Modules/.bin/Vitest", "may be web/Node_Modules/.bin/Vitest, which the project tracks"},
		{"cd web && node_modules/.bin/vitest", "a/node_modules", "may go through a/node_modules, which the project tracks"},
		{"cd web && node_modules/.bin/vitest", "a/x/.bin", "may go through a/x/.bin, which the project tracks"},
		// behind a runner only a plain name or a package is read, and no tracked program
		{"npx ./tools/vitest run", "tools/vitest", "npx runs ./tools/vitest, which is no plain name of a program"},
		{"pnpm exec ./tools/vitest run", "tools/vitest", "pnpm runs ./tools/vitest, which is no plain name of a program"},
		{"npx tools/vitest run", "", "npx runs tools/vitest, which is no plain name of a program"},
		{"npx -p vitest ./tools/x run", "tools/x", "npx is given -p, which is not followed"},
		{"npx --package=./tools/x vitest run", "tools/x", "npx is given --package=./tools/x, which is not followed"},
		{"npm exec --package=./tools/x -- vitest run", "tools/x", "npm is given --package=./tools/x, which is not followed"},
		{"npx -p=./tools/x vitest run", "tools/x", "npx is given -p=./tools/x, which is not followed"},
		{"npm exec -w web -- vitest run -u", "", "npm is given -w, which is not followed"},
		{`npx --call="vitest run -u"`, "", "which is not followed"},
		// npm reads its own options after the program too, up to a --
		{"npm exec vitest --package=./tools/x", "tools/x", "npm is given --package=./tools/x, which is not followed"},
		// what runs something else is no unknown step behind a runner
		{"npx sh tools/x.sh", "", "not followed"},
		{"pnpm exec bash -c 'true'", "", "not followed"},
		{"npx env vitest run -u", "", "not followed"},
		{"npx timeout 60 vitest run", "", "not followed"},
		{"npx task t", "", "not followed"},
		{"npx task@3 t", "", "not followed"},
		{"npx make t", "", "not followed"},
		{"npx npm test", "", "not followed"},
		{"npx xargs vitest", "", "not followed"},
		{"npx just t", "", "not followed"},
		{"npx eval x", "", "not followed"},
		// what npm takes for a folder or an archive is no package by its name
		{"npx vitest@. run", "", "no plain name of a program"},
		{"npx vitest@~x.tgz run", "", "no plain name of a program"},
		{"npx vitest@~x.tar run", "", "no plain name of a program"},
		{"npx vitest@~x.tar.gz run", "", "no plain name of a program"},
		{"npx vitest@~x.tar.zst run", "", "no plain name of a program"},
		{"npx vitest@~x.TZST run", "", "no plain name of a program"},
		{"npx vitest.tgz run", "", "no plain name of a program"},
		// a wrapper that comes from the installed programs hides what it runs
		{"node_modules/.bin/timeout 60 vitest run -u", "", "is a path, and timeout is read by its plain name alone"},
		{"web/node_modules/.bin/env vitest run -u", "", "is a path, and env is read by its plain name alone"},
		{"npx vitest run", "node_modules/.bin/vitest", "vitest may be node_modules/.bin/vitest, which the project tracks"},
		{"bunx vitest@3 run", "web/node_modules/.bin/vitest", "vitest may be web/node_modules/.bin/vitest, which the project tracks"},
	} {
		var files map[string]string
		if c.tracked != "" {
			files = map[string]string{c.tracked: ""}
		}
		got := followed(c.hook, files, nil)
		if len(said(got)) != 0 && (strings.HasPrefix(c.hook, "np") || strings.Contains(c.hook, "/.bin/env") || strings.Contains(c.hook, "/.bin/timeout")) {
			t.Errorf("%q: steps %q, want none", c.hook, said(got))
		}
		if !slices.ContainsFunc(lost(got), func(s string) bool { return strings.Contains(s, c.why) }) {
			t.Errorf("%q with %q tracked: steps %q, lost %q, want %q", c.hook, c.tracked, said(got), lost(got), c.why)
		}
	}
	files := map[string]string{"node_modules/.bin/vitest": "#!bash\nshellcheck a.sh\n"}
	got := followed("node_modules/.bin/vitest run", files, nil)
	if !slices.Equal(said(got), []string{"shellcheck a.sh"}) || len(lost(got)) != 0 {
		t.Errorf("a tracked script: steps %q, lost %q", said(got), lost(got))
	}
}

// A program by a path of the project's own is never read as the program its
// last part names.
func TestAPathOfTheProjectIsReadAsNoProgramOfThatName(t *testing.T) {
	t.Parallel()
	for _, hook := range []string{
		"./tools/timeout 60 vitest run", "./tools/env vitest run", "./tools/sudo vitest run", "./tools/npx vitest run",
		"./tools/npm exec vitest run", "./tools/pnpm test",
		"./tools/node x", "./tools/python3 x", "./tools/npx node x", "./tools/task test", "./tools/make test", "./tools/sh x.sh",
	} {
		// with the script tracked it is followed, and nothing else is read
		name, _, _ := strings.Cut(strings.TrimPrefix(hook, "./"), " ")
		got := followed(hook, map[string]string{name: "#!bash\nshellcheck a.sh\n"}, nil)
		if !slices.Equal(said(got), []string{"shellcheck a.sh"}) || len(lost(got)) != 0 {
			t.Errorf("%q tracked: steps %q, lost %q, want the script's own", hook, said(got), lost(got))
		}
		got = followed(hook, nil, nil)
		if len(said(got)) != 0 || len(lost(got)) == 0 {
			t.Errorf("%q: steps %q, lost %q, want none and why", hook, said(got), lost(got))
		}
	}
	got := followed("/elsewhere/timeout 60 vitest run", nil, nil)
	if len(said(got)) != 0 || len(lost(got)) == 0 {
		t.Errorf("a timeout by its path: steps %q, lost %q, want none and why", said(got), lost(got))
	}
	got = followed("timeout 60 vitest run\nenv vitest run", nil, nil)
	if !slices.Equal(said(got), []string{"vitest run", "vitest run"}) || len(lost(got)) != 0 {
		t.Errorf("steps %q, lost %q", said(got), lost(got))
	}
}

// A version behind a runner hides no name from the rules.
func TestAVersionBehindARunnerHidesNoName(t *testing.T) {
	t.Parallel()
	for hook, key := range map[string]string{
		"npx vitest run\nnpx vitest@3 run -u": audit.KeyGolden,
		"npx vitest@3 run --changed":          audit.KeySelected,
	} {
		if red, _ := judged(map[string]string{"hooks/pre-push": "#!sh\nset -eu\n" + hook + "\n"}); !slices.Contains(red, key) {
			t.Errorf("%q: red %q, want %s", hook, red, key)
		}
	}
}
