package audit_test

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// scriptRun checks the folder gate of a tree given as path and text in turn,
// and answers the files found and the rows.
func scriptRun(uncalled []model.UncalledScript, pairs ...string) ([]string, string) {
	tree := fstest.MapFS{}
	in := audit.ScriptInput{Folders: []string{"gate"}, Uncalled: uncalled, Src: tree, TaskFiles: []string{"Taskfile.yml"},
		Tiers: []string{"commit", "full"}, Hooks: []string{"lefthook.yml", "hooks/pre-commit", ".lefthook.yaml", ".gitlab-ci.yml"}, Today: "2026-06-01",
		Read: func(n string) (string, error) { b, err := fs.ReadFile(tree, n); return string(b), err }}
	for pair := range slices.Chunk(pairs, 2) {
		tree[pair[0]] = &fstest.MapFile{Data: []byte(strings.Join(pair[1:], ""))}
		in.Tracked = append(in.Tracked, pair[0])
	}
	slices.Sort(in.Tracked)
	fs, ns := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, in)
	var files []string
	for _, f := range fs {
		files = append(files, f.File)
	}
	var why []string
	for _, n := range ns {
		why = append(why, n.Why)
	}
	return files, strings.Join(why, "; ")
}

const flow = ".github/workflows/ci.yml"

func runs(line string) string { return "jobs:\n  a:\n    steps:\n      - run: " + line + "\n" }

func TestAScriptNothingCallsIsFound(t *testing.T) {
	t.Parallel()
	got, why := scriptRun(nil, flow, runs("./gate/used.sh"), "gate/used.sh", "true\n", "gate/dead.sh", "true\n", "other/x.sh", "true\n")
	if !slices.Equal(got, []string{"gate/dead.sh"}) || why != "" {
		t.Errorf("found %v, rows %q", got, why)
	}
}

// TestAScriptReachedIsNotFound: each way to a file counts, to any depth.
func TestAScriptReachedIsNotFound(t *testing.T) {
	t.Parallel()
	for name, tree := range map[string][]string{
		"a plain on key":    {flow, "on: push\n" + runs("gate/a.sh")},
		"a hook file":       {"lefthook.yml", "pre-push:\n  commands:\n    a:\n      run: sh gate/a.sh\n"},
		"a husky hook":      {".husky/pre-commit", "./gate/a.sh\n"},
		"a tier":            {"Taskfile.yml", "tasks:\n  full:\n    cmds: [bash gate/a.sh]\n"},
		"a merged tier":     {"Taskfile.yml", "tasks:\n  full:\n    <<: {cmds: [bash gate/a.sh]}\n"},
		"a tier's dep":      {"Taskfile.yml", "tasks:\n  full:\n    deps: [x]\n  x:\n    cmds: [gate/a.sh]\n"},
		"a task call":       {"Taskfile.yml", "tasks:\n  y:\n    cmds: [gate/a.sh]\n", flow, runs("task y")},
		"an included task":  {"Taskfile.yml", "includes:\n  g: tools\ntasks: {}\n", "tools/Taskfile.yml", "tasks:\n  y:\n    cmds: [gate/a.sh]\n", flow, runs("task g:y")},
		"a package script":  {"package.json", `{"scripts": {"lint": "node gate/a.sh"}}`, flow, runs("npm run lint")},
		"a called script":   {flow, runs("bash tools/run.sh"), "tools/run.sh", "gate/a.sh\n"},
		"a sibling":         {flow, runs("gate/b.sh"), "gate/b.sh", `. "$(dirname "$0")/a.sh"` + "\n"},
		"a glob":            {flow, runs("for f in gate/*.sh; do $f; done")},
		"the folder":        {flow, runs("go run ./gate")},
		"a Go pattern":      {flow, runs("go vet ./gate/...")},
		"a Go test file":    {flow, runs("gate/a.sh"), "gate/x_test.go", "package x\n"},
		"a root variable":   {flow, runs(`"$GITHUB_WORKSPACE/gate/a.sh"`)},
		"the task variable": {"Taskfile.yml", "tasks:\n  full:\n    cmds: ['{{.TASK_EXE}} y']\n  y:\n    cmds: ['{{.ROOT_DIR}}/gate/a.sh']\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestAWayThatIsNotReadGivesNoFinding: a row says why, and no script is judged.
func TestAWayThatIsNotReadGivesNoFinding(t *testing.T) {
	t.Parallel()
	for name, tree := range map[string][]string{
		"a local action":   {flow, "jobs:\n  a:\n    steps:\n      - uses: ./.github/actions/x\n"},
		"a computed path":  {flow, runs("bash gate/$NAME.sh")},
		"an unread task":   {flow, runs("task nope")},
		"an include":       {"Taskfile.yml", "includes:\n  g: nope\ntasks: {}\n"},
		"a workflow":       {flow, "a: [\n"},
		"a package script": {flow, runs("npm run nope")},
		"remote hooks":     {"lefthook.yml", "remotes: []\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || !strings.Contains(why, "no script was judged") {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

func TestAnUncalledRowHoldsUntilItsDate(t *testing.T) {
	t.Parallel()
	row := []model.UncalledScript{{Path: "gate/a.sh", Reason: "people", Until: "2026-06-01"}}
	if got, why := scriptRun(row, "gate/a.sh", "true\n"); len(got) != 0 || !strings.Contains(why, "exempt until 2026-06-01") {
		t.Errorf("a live row: found %v, rows %q", got, why)
	}
	row[0].Until = "2026-05-31"
	if got, _ := scriptRun(row, "gate/a.sh", "true\n"); !slices.Equal(got, []string{"gate/a.sh"}) {
		t.Errorf("an ended row: found %v", got)
	}
}

func TestNoFolderNamedIsNotAsked(t *testing.T) {
	t.Parallel()
	fs, ns := audit.CheckScripts(audit.RepoRules{audit.KeyScripts: "x.y.1"}, audit.ScriptInput{Tracked: []string{"gate/a.sh"}})
	if len(fs) != 0 || len(ns) != 1 || !strings.Contains(ns[0].Why, "no check_folders") {
		t.Errorf("found %v, rows %v", fs, ns)
	}
}

// TestAScriptReachedFromAFolderOrAValueIsNotFound: a command's own folder, a
// value a variable holds and a Makefile each lead to a file.
// Risk: a script that is run is reported as one that nothing calls.
func TestAScriptReachedFromAFolderOrAValueIsNotFound(t *testing.T) {
	t.Parallel()
	const tf = "Taskfile.yml"
	step := "jobs:\n  a:\n    steps:\n      - run: ./a.sh\n        working-directory: "
	for name, tree := range map[string][]string{
		"a step's folder":     {flow, step + "gate\n"},
		"a rooted folder":     {flow, step + "${{ github.workspace }}/gate\n"},
		"a job's default":     {flow, "jobs:\n  a:\n    defaults: {run: {working-directory: gate}}\n    steps:\n      - run: ./a.sh\n"},
		"a file's default":    {flow, "defaults: {run: {working-directory: gate}}\n" + runs("./a.sh")},
		"a task's folder":     {tf, "tasks:\n  full:\n    dir: gate\n    cmds: [./a.sh]\n"},
		"the task's root":     {tf, "tasks:\n  full:\n    dir: '{{.ROOT_DIR}}'\n    cmds: [gate/a.sh]\n"},
		"an include's folder": {tf, "includes:\n  g: {taskfile: tools, dir: gate}\ntasks: {}\n", "tools/Taskfile.yml", "tasks:\n  y:\n    cmds: [./a.sh]\n", flow, runs("task g:y")},
		"a task variable":     {tf, "tasks:\n  full:\n    vars: {S: gate/a.sh}\n    cmds: ['bash {{.S}}']\n"},
		"a file variable":     {tf, "vars: {S: gate/a.sh}\ntasks:\n  full:\n    cmds: ['bash {{.S}}']\n"},
		"a shell variable":    {tf, "tasks:\n  full:\n    vars: {S: {sh: gate/a.sh}}\n    cmds: [echo]\n"},
		"a precondition":      {tf, "tasks:\n  full:\n    preconditions: [{sh: gate/a.sh}]\n    cmds: [echo]\n"},
		"a loop":              {tf, "tasks:\n  full:\n    cmds: [{for: [gate/a.sh], cmd: 'bash {{.ITEM}}'}]\n"},
		"a workflow value":    {flow, "env: {S: gate/a.sh}\n" + runs(`bash "$S"`)},
		"an action's input":   {flow, "jobs:\n  a:\n    steps:\n      - uses: x/retry@v1\n        with: {command: gate/a.sh}\n"},
		"a matrix":            {flow, "jobs:\n  a:\n    strategy: {matrix: {s: [gate/a.sh]}}\n    steps:\n      - run: bash ${{ matrix.s }}\n"},
		"a Makefile":          {flow, runs("make lint"), "Makefile", "lint:\n\tgate/a.sh\n"},
		"a hook's folder":     {"lefthook.yml", "pre-push:\n  commands:\n    a:\n      root: gate/\n      run: ./a.sh\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
	for name, tree := range map[string][]string{
		"a computed folder":    {flow, step + "${{ matrix.dir }}\n"},
		"a task written short": {tf, "tasks:\n  full: [gate/a.sh]\n"},
		"a package elsewhere":  {flow, "jobs:\n  a:\n    steps:\n      - run: npm run lint\n        working-directory: web\n", "web/package.json", "{}", "package.json", `{"scripts": {"lint": "true"}}`},
		"make elsewhere":       {flow, runs("make -C web")},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || !strings.Contains(why, "no script was judged") {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestACallThatIsNotFollowedSaysSo: a call the check can't follow gives a row,
// and no script is judged.
// Risk: a script that is run is reported as one that nothing calls.
func TestACallThatIsNotFollowedSaysSo(t *testing.T) {
	t.Parallel()
	const pkg = `{"scripts": {"lint": "true"}}`
	call := func(line string) []string { return []string{flow, runs(line)} }
	for name, tree := range map[string][]string{
		"another CI's file":          {".gitlab-ci.yml", "a: {script: [gate/a.sh]}\n"},
		"a computed name":            {flow, runs("gate/all.sh"), "gate/all.sh", `for n in lint; do "$(dirname "$0")/$n.sh"; done` + "\n"},
		"a name with no ending":      {flow, runs("gate/all.sh"), "gate/all.sh", `"$HERE/$n"` + "\n"},
		"a cd":                       call("cd web && ../gate/a.sh"),
		"a cd in a script":           {flow, runs("cd tools && ./x.sh"), "tools/x.sh", "true\n"},
		"npm with a prefix":          {flow, runs("npm --prefix web run lint"), "package.json", pkg},
		"npm with an option":         {flow, runs("npm -s run lint"), "package.json", pkg},
		"pnpm in a folder":           {flow, runs("pnpm -C web lint"), "package.json", pkg},
		"a prefix, script elsewhere": {flow, runs("npm --prefix web test:x"), "package.json", pkg},
		"a workspace":                {flow, runs("yarn workspace web lint"), "package.json", pkg},
		"a cd after do":              call("for d in web; do cd web && ../gate/a.sh; done"),
		"pushd":                      call("pushd web && ../gate/a.sh"),
		"a cd in a shell's command":  call(`bash -c "cd web && ../gate/a.sh"`),
		"a cd in a Makefile":         {flow, runs("make x"), "Makefile", "x:\n\t@cd web && ../gate/a.sh\n"},
		"a silent call":              {flow, runs("make x"), "Makefile", "x:\n\t@task y\n"},
		"a zsh file":                 {flow, runs("gate/b.zsh"), "gate/b.zsh", "npm run nope\n"},
		"make joined":                call("make -Cweb"),
		"make long":                  call("make --directory=web"),
		"task joined":                call("task --dir=web y"),
		"task short":                 call("task -dweb y"),
		"sudo":                       call("sudo make lint"),
		"timeout":                    call("timeout 60 task y"),
		"env after then":             call("if true; then env A=1 task y; fi"),
		"a shell's command":          call(`bash -c "task y"`),
		"env":                        call("env A=1 task y"),
		"time":                       call("time make lint"),
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || !strings.Contains(why, "no script was judged") {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestAHookAndALanguageAreReadAsTheyRun: a hook runs at the root, another
// language is no shell and a lone star names no file.
func TestAHookAndALanguageAreReadAsTheyRun(t *testing.T) {
	t.Parallel()
	for name, tree := range map[string][]string{
		"a pre-commit hook":   {"hooks/pre-commit", "gate/a.sh\n"},
		"a hook runner":       {".lefthook.yaml", "pre-commit: {commands: {a: {run: gate/a.sh}}}\n"},
		"make from a hook":    {".husky/pre-commit", "make lint\n", "Makefile", "lint:\n\tgate/a.sh\n"},
		"a cd to the root":    {flow, runs("gate/b.sh"), "gate/b.sh", `cd "$(dirname "$0")/.." && gate/a.sh` + "\n"},
		"a cd to the top":     {flow, runs("gate/b.sh"), "gate/b.sh", `cd "$(git rev-parse --show-toplevel)" && gate/a.sh` + "\n"},
		"Go that says make":   {flow, runs("gate/a.sh; go run gate/m.go"), "gate/m.go", "x := append(make([]T, 0), y)\n"},
		"Go that says task":   {flow, runs("gate/a.sh; go run gate/m.go"), "gate/m.go", "task := f()\nif task != nil {}\n"},
		"an import of others": {flow, runs("gate/a.sh; python gate/b.py"), "gate/b.py", "import os\n"},
	} {
		got, why := scriptRun(nil, append(tree, "gate/a.sh", "true\n")...)
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
	for name, script := range map[string]string{
		"a case branch":  "case $1 in\n*) true ;;\nesac\n",
		"a comment line": "/**\n * text\n */\n",
	} {
		got, why := scriptRun(nil, flow, runs("gate/b.sh"), "gate/b.sh", script, "gate/a.sh", "true\n")
		if !slices.Equal(got, []string{"gate/a.sh"}) || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestARunnerAnotherLanguageRunsIsFollowed: a quoted call of a known task,
// script or target is a call, and any other string is not.
// Risk: a script that is run is reported as one that nothing calls.
func TestARunnerAnotherLanguageRunsIsFollowed(t *testing.T) {
	t.Parallel()
	const pkg = `{"scripts": {"x": "gate/a.sh"}}`
	const tf = "tasks:\n  y:\n    cmds: [gate/a.sh]\n"
	from := func(line string) []string {
		return []string{flow, runs("go run tool.go"), "tool.go", line + "\n", "Taskfile.yml", tf, "package.json", pkg}
	}
	for name, line := range map[string]string{
		"one string":  `execSync("task y")`,
		"a list":      `spawn("npm", ["run", "x"])`,
		"two strings": `exec.Command("task", "y")`,
	} {
		got, why := scriptRun(nil, append(from(line), "gate/a.sh", "true\n")...)
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
	for name, line := range map[string]string{
		"a message":        `log("make sure that it runs", "task %s failed")`,
		"make and a slice": `x := append(make([]T, 0), "y")`,
		"a variable":       "task := f()\nif task != nil {}",
	} {
		got, why := scriptRun(nil, append(from(line), "Makefile", "lint:\n", "gate/a.sh", "true\n")...)
		if !slices.Equal(got, []string{"gate/a.sh"}) || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
	for name, line := range map[string]string{
		"a name added":  `execSync("task " + name)`,
		"a name given":  `exec.Command("task", name)`,
		"a name inside": "spawnSync(`npm run ${name}`)",
	} {
		got, why := scriptRun(nil, append(from(line), "gate/a.sh", "true\n")...)
		if len(got) != 0 || !strings.Contains(why, "a line in tool.go calls") {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestANameThatStandsInWhatWasReadIsNoFinding: that script alone gets a row.
// Risk: a script that is run is reported as one that nothing calls.
func TestANameThatStandsInWhatWasReadIsNoFinding(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ file, script, text string }{
		"a list in another language": {"gate/x.sh", "gate/run.mjs", `spawn("bash", ["gate/x.sh"])`},
		"a package's init":           {"gate/lib/__init__.py", "gate/run.py", "from lib.helper import f"},
		"a package's main":           {"gate/lib/__main__.py", "gate/run.sh", "python -m gate.lib"},
		"a Go import":                {"gate/lib/lib.go", "gate/x/main.go", `import "example.com/m/gate/lib"`},
		"require_relative":           {"gate/helper.rb", "gate/run.rb", `require_relative "helper"`},
		"a tsx with no ending":       {"gate/Foo.tsx", "gate/run.mjs", `import "./Foo"`},
		"an mjs name for an mts one": {"gate/x.mts", "gate/run.mjs", `import "./x.mjs"`},
		"an import":                  {"gate/helper.py", "gate/run.py", "from helper import (a, b)"},
		"a js name for a ts one":     {"gate/x.ts", "gate/run.mjs", `import "./x.js"`},
	} {
		got, why := scriptRun(nil, flow, runs("run "+c.script), c.script, c.text+"\n", c.file, "true\n", "gate/dead.sh", "true\n")
		want := c.file + " is named in " + c.script + " in a way that is not followed"
		if !slices.Equal(got, []string{"gate/dead.sh"}) || why != want {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
	// a part nothing reaches was not read
	got, why := scriptRun(nil, "Taskfile.yml", "tasks:\n  y:\n    cmds: [gate/x.sh]\n", "gate/x.sh", "true\n")
	if !slices.Equal(got, []string{"gate/x.sh"}) || why != "" {
		t.Errorf("an uncalled task: found %v, rows %q", got, why)
	}
}

// TestACdInASubshellEndsWithIt: what follows runs where it stood.
func TestACdInASubshellEndsWithIt(t *testing.T) {
	t.Parallel()
	for name, line := range map[string]string{
		"a subshell":     "(cd web && npm ci) && gate/a.sh",
		"an own install": "pnpm -C web install && gate/a.sh",
	} {
		got, why := scriptRun(nil, flow, runs(line), "gate/a.sh", "true\n")
		if len(got) != 0 || why != "" {
			t.Errorf("%s: found %v, rows %q", name, got, why)
		}
	}
}

// TestProseThatIsReachedTurnsNothingOff: only a shell's file is read for the
// calls of a runner. Risk: a bracket in prose ends the whole check.
func TestProseThatIsReachedTurnsNothingOff(t *testing.T) {
	t.Parallel()
	got, why := scriptRun(nil, flow, runs("cat gate/notes.yaml"), "gate/notes.yaml", "why: (task no-such-task, in the full tier)\n", "gate/dead.sh", "true\n")
	if !slices.Contains(got, "gate/dead.sh") || why != "" {
		t.Errorf("found %v, rows %q", got, why)
	}
}

// TestASentenceThatQuotesARunnerTurnsNothingOff: a comma and more words
// after a runner's quoted name are no call. Risk: a sentence ends the whole
// check, and a call with a computed name is taken for a sentence.
func TestASentenceThatQuotesARunnerTurnsNothingOff(t *testing.T) {
	t.Parallel()
	row := func(line string) (dead bool, why string) {
		got, why := scriptRun(nil, flow, runs("cat gate/notes.yaml"), "gate/notes.yaml", line+"\n",
			"Taskfile.yml", "tasks:\n  y:\n    cmds: [\"true\"]\n", "gate/dead.sh", "true\n")
		return slices.Contains(got, "gate/dead.sh"), why
	}
	for name, line := range map[string]string{
		"a sentence":    `why: the word "task", and no more`,
		"in brackets":   `why: a runner ("task", for one) is named`,
		"after a colon": `why: "task", then the rest`,
		"in a list":     `- 'task', which runs things`,
		"in a heading":  "# `task`, the runner",
		"two on a line": "why: \"task\", not `task`, is meant here",
	} {
		if dead, why := row(line); !dead || why != "" {
			t.Errorf("%s: found %v, rows %q", name, dead, why)
		}
	}
	want := "no script was judged: a line in gate/notes.yaml calls task with a name that is computed"
	for name, line := range map[string]string{
		"an argument":        `spawn("task", name)`,
		"a list":             `run(["task", args.name])`,
		"a choice":           `call("task", name if ok else other)`,
		"a default":          `call("task", name or other)`,
		"an awaited name":    `spawn("task", await pick())`,
		"a cast":             `spawn("task", name as string)`,
		"no brackets":        `system "task", name`,
		"a remark after it":  `run("task", name # the one`,
		"a Rake block":       `sh "task", name do |ok, res|`,
		"a Ruby unless":      `system "task", name unless dry`,
		"a Ruby rescue":      `system "task", name rescue nil`,
		"a satisfies":        `spawn("task", name satisfies string)`,
		"one word at an end": `why: "task", too.`,
	} {
		if _, why := row(line); why != want {
			t.Errorf("%s: rows %q", name, why)
		}
	}
}

// TestAScriptsGlobTakesTheLengthBoundOfAFileSet: a glob of 200 bytes is
// followed, and one of 201 is said as not followed. Risk: a longer one is
// passed over without a word.
func TestAScriptsGlobTakesTheLengthBoundOfAFileSet(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		length int
		row    string
	}{
		"at the bound":   {200, ""},
		"over the bound": {201, "names a glob of more than 200 bytes, which is not followed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := "gate/" + strings.Repeat("a", c.length-len("gate/*"))
			found, rows := audit.CheckScripts(audit.RepoRules{}, audit.ScriptInput{
				Folders: []string{"gate"}, Src: fstest.MapFS{}, TaskFiles: []string{"Taskfile.yml"},
				Tracked: []string{".githooks/pre-commit", file + ".sh"}, Hooks: []string{".githooks/pre-commit"},
				Read: func(string) (string, error) { return "run " + file + "*\n", nil },
			})
			said := fmt.Sprint(rows)
			if len(found) != 0 || (c.row == "") != (len(rows) == 0) || !strings.Contains(said, c.row) {
				t.Errorf("found %v, rows %v, want the row %q", found, rows, c.row)
			}
		})
	}
}
