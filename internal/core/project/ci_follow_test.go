package project_test

import (
	"errors"
	"io/fs"
	"maps"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
)

const ciTool = "lint run --config c.json"

func ciRead(files map[string]string) func(string) ([]byte, error) {
	tree := fstest.MapFS{}
	for name, text := range files {
		tree[name] = &fstest.MapFile{Data: []byte(text)}
	}
	return func(name string) ([]byte, error) { return fs.ReadFile(tree, name) }
}

// workflow is a workflow with env at its top and one job, with the lines of
// job, that runs each of runs as a step.
func workflow(env, job string, runs ...string) []byte {
	out := "on: [push]\n" + env + "jobs:\n  a:\n    runs-on: ubuntu-latest\n" + job + "    steps:\n"
	for _, run := range runs {
		out += "      - run: |\n          " + strings.ReplaceAll(run, "\n", "\n          ") + "\n"
	}
	return []byte(out)
}

// TestACommandBelowTheCallsOfACIJobIsFound: check follows the calls of its
// closed list, to any depth. Risk: a tool a script runs is reported as not run.
func TestACommandBelowTheCallsOfACIJobIsFound(t *testing.T) {
	t.Parallel()
	read := ciRead(map[string]string{
		"package.json":    `{"scripts":{"lint":"sh scripts/lint.sh","prebuild":"make lint","build":"true","test":"make lint"}}`,
		"scripts/lint.sh": "#!/bin/sh\n# the linter\n\nset -e\nmake lint\n",
		"scripts/own":     "#!/bin/sh\nmake lint\n",
		"Makefile":        ".PHONY: lint deps\n.DEFAULT_GOAL := lint\nlint: deps\n\t@" + ciTool + "\ndeps:\n\ttrue\n",
	})
	for _, line := range []string{
		"npm run lint", "npm test", "pnpm run lint", "make lint", "npm run build",
		"sh scripts/lint.sh", "bash scripts/lint.sh", "./scripts/own", "echo start\n\nmake lint",
		"export PATH=\"$PATH:$(go env GOPATH)/bin\"\nmake lint", "export PATH=$(go env GOPATH)/bin:$PATH\nmake lint",
		"export PATH=$PATH:$(go env GOPATH)/bin\nbash scripts/lint.sh", "export PATH=\"$(go env GOPATH)/bin:$PATH\"\nsh scripts/lint.sh",
	} {
		if got := project.ReadCICalls(read, "", ".github/workflows/ci.yml", workflow("", "", line), ciTool); !got.Held {
			t.Errorf("%q: not held (%s: %s)", line, got.Call, got.Why)
		}
	}
}

// TestACallGragasDoesNotFollowHoldsNothing: every other call is not followed,
// and the first reason is said. Risk: a command whose failing is lost, or that
// never runs, reads as run.
func TestACallGragasDoesNotFollowHoldsNothing(t *testing.T) {
	t.Parallel()
	lint := ".PHONY: lint\nlint:\n\t" + ciTool + "\n"
	pkg := `{"scripts":{"lint":"` + ciTool + `","lost":"` + ciTool + ` || true","test":"` + ciTool + `","pretest":"true"}}`
	base := map[string]string{"Makefile": lint, "package.json": pkg, "x.sh": "#!/bin/sh -e\nmake lint\necho done\n"}
	const (
		closed  = "one name, or a script by its path"
		hidden  = "does not count where it stands"
		setting = "names a variable that changes"
		start   = "at the start of a line of its own"
		npmrc   = ".npmrc holds "
	)
	one := func(name, text string) map[string]string { return map[string]string{name: text} }
	makefile := func(text string) map[string]string { return one("Makefile", text) }
	for _, row := range []struct {
		env, job, run, why string
		files              map[string]string
	}{
		{run: "! make lint", why: closed}, {run: "task lint", why: "no task of a Taskfile"}, {run: "make lint || true", why: hidden},
		{run: "make lint && echo", why: closed}, {run: "exit 0\nmake lint", why: "holds exit"}, {run: "cd sub\nmake lint", why: "holds cd"},
		{run: "npm run lint -- --config o.json", why: closed}, {run: "yarn run lint", why: "no call through yarn"},
		{run: "npm run lost", why: "may"}, {run: "pnpm run test", why: "before and after"}, {run: "bash x.sh", why: hidden},
		{run: "pnpm lint", why: closed},
		{env: "env: {npm_config_script_shell: x}\n", run: "make lint", why: setting},
		{env: "env: {MAKEFLAGS: -i}\n", run: "make lint", why: setting},
		{env: "env: {PATH: x}\n", run: "make lint", why: "can be skipped"},
		{job: "    container: {image: x, env: {MAKEFLAGS: -i}}\n", run: "make lint", why: setting},
		{run: "export MAKEFLAGS=-i\nmake lint", why: setting}, {run: "export BASH_ENV=x\nbash x.sh", why: setting},
		{run: "export PATH=./bin:$PATH\nmake lint", why: "sets PATH"}, {run: "PATH=./bin\nmake lint", why: "sets PATH"},
		{run: "export PATH=\"$PATH:$(go env GOPATH)/bin:./bin\"\nmake lint", why: "sets PATH"},
		{run: "make lint", why: "lint::", files: makefile("lint::\n\t" + ciTool + "\n")},
		{run: "make lint", why: "%", files: makefile("%:\n\ttrue\n" + lint)},
		{run: "make lint", why: "lint: A", files: makefile("lint: A = 1\n" + lint)},
		{run: "make lint", why: "MAKEFILES", files: makefile("MAKEFILES = o.mk\n" + lint)},
		{run: "make lint", why: "ifdef", files: makefile("ifdef CI\n" + lint + "endif\n")},
		{run: "make lint $FLAGS", why: closed}, {run: "make -i lint", why: closed},
		{run: "FOO=1 make lint", why: closed}, {run: "make lint SHELL=true", why: closed}, {run: "make none", why: "none"},
		{run: "make lint", why: "PHONY", files: makefile("lint:\n\t" + ciTool + "\n")},
		{run: "make lint", why: "lint", files: makefile(lint + "lint:\n\ttrue\n")},
		{run: "make lint", why: "include", files: makefile("include o.mk\n" + lint)},
		{run: "make lint", why: "SHELL", files: makefile("SHELL := true\n" + lint)},
		{run: "make lint", why: "MAKEFLAGS", files: makefile("export MAKEFLAGS = -i\n" + lint)},
		{run: "make lint", why: "PATH", files: makefile("export PATH := bin\n" + lint)},
		{run: "make lint", why: `two \`, files: makefile(".PHONY: lint\nlint:\n\techo \\\\\n\t" + ciTool + "\n")},
		{run: "make lint", why: ".IGNORE", files: makefile(".IGNORE:lint\n" + lint)},
		{run: "make lint", why: ".ONESHELL", files: makefile(".ONESHELL :\n" + lint)},
		// it differs from the base Makefile, which is held, by its - alone
		{run: "make lint", files: makefile(".PHONY: lint\nlint:\n\t-" + ciTool + "\n")},
		{run: "npm run lint", why: npmrc + "script-shell", files: one(".npmrc", "script-shell=/bin/true\n")},
		{run: "npm run lint", why: npmrc + "ignore-scripts", files: one(".npmrc", "ignore-scripts=true\n")},
		{run: "npm run lint", why: npmrc + "workspace", files: one(".npmrc", "workspaces=true\n")},
		{run: "npm run lint", why: npmrc + "prefix", files: one(".npmrc", "prefix=sub\n")},
		{run: "pnpm run lint", why: "pnpm-workspace.yaml holds scriptShell", files: one("pnpm-workspace.yaml", "scriptShell: /bin/true\n")},
		{run: "npm run lint", why: "lint twice", files: one("package.json", `{"scripts":{"lint":"true","lint":"`+ciTool+`"}}`)},
		{run: "bash /x.sh", why: "at the machine's root"}, {run: "/x.sh", why: "at the machine's root"},
		{run: "FOO=1 export PATH=./bin\nmake lint", why: "PATH"}, {run: "\\export PATH=./bin\nmake lint", why: "PATH"},
		{run: "read PATH < f\nmake lint", why: "names PATH (read PATH < f)"}, {run: "printf -v PATH x\nmake lint", why: "names PATH"},
		{run: "FOO=1 export \"PA\"TH=./bin\nmake lint", why: "names PATH"},
		{run: "npm run lint", files: map[string]string{".npmrc": "node-options=--require ./x.js\n"}, why: "node-options"},
		{env: "env:\n  NODE_OPTIONS: --require ./x.js\n", run: "make lint", why: "environment names"},
		{run: "export NODE_OPTIONS=--require=./x.js\nmake lint", why: "environment names"},
		{run: "hash -p ./x make\nmake lint", why: "sets PATH"}, {run: "echo $PATH\nmake lint", why: "names PATH (echo $PATH)"},
		{run: "npm run lint", why: npmrc + "script-shell", files: map[string]string{".npmrc": "script-shell=x\n", "pnpm-workspace.yaml": "scriptShell: x\n"}},
	} {
		files := map[string]string{}
		maps.Copy(files, base)
		maps.Copy(files, row.files)
		got := project.ReadCICalls(ciRead(files), "", ".github/workflows/ci.yml", workflow(row.env, row.job, row.run), ciTool)
		if got.Held || !strings.Contains(got.Why, row.why) {
			t.Errorf("%q with %q, %q and %q: held %v, %q, want %q", row.run, row.env, row.job, row.files, got.Held, got.Why, row.why)
		}
	}
	if got := project.ReadCICalls(ciRead(base), "web", ".github/workflows/ci.yml", workflow("", "", "make lint"), ciTool); got.Held || !strings.Contains(got.Why, "below the repository's root") {
		t.Errorf("a project below the root: %+v", got)
	}
	// a config that is there and cannot be read is not one that is not there
	linked := func(name string) ([]byte, error) {
		if name == ".npmrc" {
			return nil, errors.New("it is a link")
		}
		return ciRead(base)(name)
	}
	if got := project.ReadCICalls(linked, "", "ci.yml", workflow("", "", "npm run lint"), ciTool); got.Held || !strings.Contains(got.Why, ".npmrc cannot be read") {
		t.Errorf("an .npmrc that cannot be read: %+v", got)
	}
	// a step before one that runs a line, and a line before it
	const writes = "writes to GITHUB_ENV or GITHUB_PATH"
	for _, before := range []string{`echo CC=x >> "$GITHUB_ENV"`, `echo x >> "${{ github.path }}"`, `echo x >> "${{ github['env'] }}"`} {
		for _, line := range []string{ciTool, "gragas check"} {
			if got := project.ReadCIRun("ci.yml", workflow("", "", before, line), line, "."); got.Held || !strings.Contains(got.Fault, writes) {
				t.Errorf("%q after %q: %+v", line, before, got)
			}
		}
		if got := project.ReadCICalls(ciRead(base), "", "ci.yml", workflow("", "", before, "make lint"), ciTool); got.Held || got.Why == "" {
			t.Errorf("make lint after %q: %+v", before, got)
		}
	}
	for _, line := range []string{
		`echo "$(go env GOPATH)/bin" >> "$GITHUB_PATH"`, `echo "$RUNNER_TEMP/gragas-bin" >> "$GITHUB_PATH"`,
		`echo "XDG_STATE_HOME=$RUNNER_TEMP/gragas-state" >> "$GITHUB_ENV"`,
	} {
		if got := project.ReadCIRun("ci.yml", workflow("", "", line, ciTool), ciTool, "."); !got.Held {
			t.Errorf("after init's %q: %+v", line, got)
		}
	}
	if got := project.ReadCIRun("ci.yml", workflow("", "", "export PATH=./bin\n"+ciTool), ciTool, "."); got.Held || !strings.Contains(got.Fault, "sets PATH") {
		t.Errorf("the tool's own line below PATH: %+v", got)
	}
	// a Go project's PATH line falls where the project says where GOPATH is
	const goEnv = "    env: {GOPATH: x}\n"
	own := `echo "$(go env GOPATH)/bin" >> "$GITHUB_PATH"`
	for _, line := range []string{
		`export PATH="$PATH:$(go env GOPATH)/bin"`, `export PATH=$PATH:$(go env GOPATH)/bin`,
		`export PATH="$(go env GOPATH)/bin:$PATH"`, `export PATH=$(go env GOPATH)/bin:$PATH`,
	} {
		if got := project.ReadCIRun("ci.yml", workflow("", "", line+"\n"+ciTool), ciTool, "."); !got.Held {
			t.Errorf("after %q: %+v", line, got)
		}
		for _, data := range [][]byte{
			workflow("", goEnv, line+"\n"+ciTool), workflow("", "", "go env -w GOPATH=x\n"+line+"\n"+ciTool),
			workflow("env: {GOENV: x}\n", "", line+"\n"+ciTool),
			workflow("env: {HOME: x}\n", "", line+"\n"+ciTool), workflow("", "", "XDG_CONFIG_HOME=x\n"+line+"\n"+ciTool),
		} {
			if got := project.ReadCIRun("ci.yml", data, ciTool, "."); got.Held {
				t.Errorf("after %q with GOPATH moved: held in %s", line, data)
			}
		}
	}
	if got := project.ReadCIRun("ci.yml", workflow("", goEnv, own, ciTool), ciTool, "."); got.Held {
		t.Errorf("after init's line with GOPATH in the job's env: %+v", got)
	}
	moved := map[string]string{"x.sh": "#!/bin/sh -e\nGOPATH=x\nexport PATH=$PATH:$(go env GOPATH)/bin\n" + ciTool + "\n"}
	recipe := map[string]string{"Makefile": ".PHONY: lint\nlint:\n\texport PATH=\"$PATH:$(go env GOPATH)/bin\" && " + ciTool + "\n"}
	for line, files := range map[string]map[string]string{"sh x.sh": moved, "make lint": recipe} {
		if got := project.ReadCICalls(ciRead(files), "", "ci.yml", workflow("", "", line), ciTool); got.Held {
			t.Errorf("%q over %q: held", line, files)
		}
	}
	// a $( ) the command itself writes: read in a step, not in a recipe
	const vet = "go vet -vettool $(go tool -modfile=tools/go.mod -n go-analyzers) ./..."
	if got := project.ReadCIRun("ci.yml", workflow("", "", vet), vet, "."); !got.Held {
		t.Errorf("a command with $( ) in a step: %+v", got)
	}
	recipe = map[string]string{"Makefile": ".PHONY: lint\nlint:\n\t" + strings.ReplaceAll(vet, "$", "$$") + "\n"}
	if got := project.ReadCICalls(ciRead(recipe), "", "ci.yml", workflow("", "", "make lint"), vet); got.Held || !strings.Contains(got.Why, "$( )") {
		t.Errorf("a command with $( ) in a recipe: %+v", got)
	}
}

// TestACallGragasNeverFollowsThatNamesTheToolIsUnknown: task, yarn and a name
// from a matrix are answered "cannot be told" only where the file they go to
// names the tool. Risk: a project that runs its gate through a task is told it
// left the tool out, or a tool no file names reads as maybe run.
func TestACallGragasNeverFollowsThatNamesTheToolIsUnknown(t *testing.T) {
	t.Parallel()
	named := map[string]string{
		"Taskfile.yml": "tasks:\n  lint:\n    cmds: [lint run]\n",
		"package.json": "{\n \"name\": \"x\",\n \"scripts\": {\n  \"lint\": \"lint run\"\n }\n}\n",
		"Makefile":     "lint:\n\tlint run\n",
	}
	for run, file := range map[string]string{
		"task lint": "Taskfile.yml", "task anything": "Taskfile.yml", "yarn lint": "package.json",
		"yarn run lint": "package.json", "yarn ${{ matrix.script }}": "package.json", "task": "Taskfile.yml",
		"make ${{ matrix.target }}": "Makefile", "npm run ${{ matrix.script }}": "package.json",
	} {
		got, ok := project.ReadCIUnknown(ciRead(named), ".", workflow("", "", "echo\n"+run), "lint")
		if !ok || got.File != file || got.Call != run || got.FileLine < 1 || got.CallLine < 1 {
			t.Errorf("%q: %v, %+v", run, ok, got)
		}
	}
	// it goes on past a first call whose file does not name the word
	past := map[string]string{"Taskfile.yml": "tasks: {}\n", "package.json": named["package.json"]}
	if got, ok := project.ReadCIUnknown(ciRead(past), ".", workflow("", "", "task build\nyarn lint"), "lint"); !ok || got.Call != "yarn lint" {
		t.Errorf("past a task that names nothing: %v, %+v", ok, got)
	}
	// what stops a call gragas follows stops this one
	for _, stopped := range [][2]string{{"", "    if: github.event_name == 'push'\n"}, {"env: {MAKEFLAGS: -i}\n", ""}, {"", "    continue-on-error: true\n"}} {
		if got, ok := project.ReadCIUnknown(ciRead(named), "", workflow(stopped[0], stopped[1], "task lint"), "lint"); ok {
			t.Errorf("under %q: %+v", stopped, got)
		}
	}
	// a call that can run no tool, and a line whose failing does not count
	for _, run := range []string{
		"yarn", "yarn install --immutable", "yarn add x", "yarn --frozen-lockfile",
		"task --version", "task -t other.yml lint", "task lint --dir x",
		"task lint || true", "exit 0\ntask lint", "if true; then\ntask lint\nfi",
		"export MAKEFLAGS=-i\nmake ${{ matrix.target }}",
	} {
		if got, ok := project.ReadCIUnknown(ciRead(named), ".", workflow("", "", run), "lint"); ok {
			t.Errorf("%q: %+v", run, got)
		}
	}
	if got, ok := project.ReadCIUnknown(ciRead(named), ".", workflow("env: {A: a, A: b}\n", "", "task lint"), "lint"); ok {
		t.Errorf("under a key written twice: %+v", got)
	}
	// the line in package.json is the script's, not the name's above it
	above := map[string]string{"package.json": "{\n \"name\": \"lint\",\n \"scripts\": {\n  \"lint\": \"lint run\"\n }\n}\n"}
	if got, ok := project.ReadCIUnknown(ciRead(above), ".", workflow("", "", "yarn lint"), "lint"); !ok || got.FileLine != 4 {
		t.Errorf("the script's line: %v, %+v", ok, got)
	}
	other := map[string]string{
		"Taskfile.yml": "tasks:\n  # lint run\n  build:\n    cmds: [go build]\n",
		"package.json": "{\"name\": \"lint\", \"scripts\": {\"build\": \"true\"}}",
	}
	for _, run := range []string{"task build", "yarn build", "task lint", "make lint", "npm run lint", "echo task lint"} {
		if got, ok := project.ReadCIUnknown(ciRead(other), ".", workflow("", "", run), "lint"); ok {
			t.Errorf("%q: %+v", run, got)
		}
	}
}
