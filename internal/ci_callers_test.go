package internal

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// callerFile is the part of a workflow that the caller contract reads: its jobs, each with the
// workflow or action it calls, the keys it gives, and the jobs it waits for; and, for a workflow that is
// called, the inputs it requires.
type callerFile struct {
	On struct {
		Call struct {
			Inputs map[string]struct {
				Required bool `json:"required"`
			} `json:"inputs"`
		} `json:"workflow_call"`
	} `json:"on"`
	Jobs map[string]struct {
		Uses  string      `json:"uses"`
		With  ciTexts     `json:"with"`
		Needs callerNeeds `json:"needs"`
		Steps []ciStep    `json:"steps"`
	} `json:"jobs"`
}

// callerNeeds is a job's needs: a name or a list of them.
type callerNeeds []string

func (n *callerNeeds) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*n = callerNeeds{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(n))
}

var fortyHex = regexp.MustCompile(`@[0-9a-f]{40}$`)

// callerProblems is what is wrong with the workflow doc at path, called name, against the caller
// contract: every remote workflow or action is pinned to a full commit (40 hex), a call of a workflow of
// this repository gives each input that workflow requires, a call of the shared Go setup passes scope: gragas, and a verdict job waits for every other job
// of its workflow, so a job it does not wait for can fail unseen. required says the required inputs of each
// local workflow, by path.
func callerProblems(t *testing.T, name, doc string, required map[string][]string) []string {
	t.Helper()
	var f callerFile
	ciDocInto(t, doc, &f)
	var out []string
	for job, j := range f.Jobs {
		type call struct {
			uses string
			with ciTexts
		}
		var calls []call
		if j.Uses != "" {
			calls = append(calls, call{j.Uses, j.With})
		}
		for _, s := range j.Steps {
			if s.Uses != "" {
				calls = append(calls, call{s.Uses, s.With})
			}
		}
		for _, c := range calls {
			u := c.uses
			// Every call of the shared Go setup names the one cache folder, so a system keeps one across the tiers.
			if strings.Contains(u, "setup-go-lib") && c.with["scope"] != "gragas" {
				out = append(out, name+": job "+job+" calls "+u+" without scope: gragas, so its cache folder is not the one every tier shares")
			}
			if strings.HasPrefix(u, "./") {
				continue
			}
			if !fortyHex.MatchString(u) {
				out = append(out, name+": job "+job+" uses "+u+", which is not pinned to a 40-hex commit")
			}
		}
		if rel, ok := strings.CutPrefix(j.Uses, "./"); ok {
			for _, in := range required[rel] {
				if _, set := j.With[in]; !set {
					out = append(out, name+": job "+job+" does not set the required input "+in+" of "+rel)
				}
			}
		}
	}
	if v, ok := f.Jobs["verdict"]; ok {
		for job := range f.Jobs {
			if job != "verdict" && !slices.Contains(v.Needs, job) {
				out = append(out, name+": the verdict does not need job "+job)
			}
		}
	}
	return out
}

// TestEveryCallerGivesWhatItCallsItsContract holds the workflows' caller contract: remote workflows and
// actions are pinned by full commit, a local reusable workflow's required inputs are set by its callers,
// and a verdict needs every other job of its workflow. It plants each fault. Risk: a floating tag
// that changes what runs under a green check, a call that lacks an input and runs on a default, a job the
// verdict does not wait for.
func TestEveryCallerGivesWhatItCallsItsContract(t *testing.T) {
	files, err := filepath.Glob("../.github/workflows/*.yml")
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	required := map[string][]string{}
	docs := map[string]string{}
	for _, file := range files {
		path := strings.TrimPrefix(file, "../")
		docs[path] = read(t, path)
		var f callerFile
		ciDocInto(t, docs[path], &f)
		for in, spec := range f.On.Call.Inputs {
			if spec.Required {
				required[path] = append(required[path], in)
			}
		}
	}
	for path, doc := range docs {
		for _, p := range callerProblems(t, path, doc, required) {
			t.Error(p)
		}
	}

	// A full pin is built here, so no 40-digit hex literal sits in the file.
	pin := strings.Repeat("ab12", 10)
	pinned := "      - uses: actions/checkout@" + pin + " # v7.0.1\n"
	floating := "      - uses: actions/checkout@v7\n"
	for name, tc := range map[string]struct {
		doc  string
		want string
	}{
		"a floating tag": {
			"jobs:\n  a:\n    steps:\n" + floating, "not pinned",
		},
		"a short sha": {
			"jobs:\n  a:\n    steps:\n      - uses: actions/checkout@3d3c42e\n", "not pinned",
		},
		"a verdict that skips a job": {
			"jobs:\n  a:\n    steps:\n" + pinned + "  b:\n    steps:\n" + pinned + "  verdict:\n    needs: [a]\n    steps:\n" + pinned, "does not need job b",
		},
		"a setup call with another scope": {
			"jobs:\n  a:\n    steps:\n      - uses: o/setup-go-lib/.github/actions/x@" + pin + "\n        with:\n          scope: other\n", "without scope: gragas",
		},
		"a setup call with no scope": {
			"jobs:\n  a:\n    steps:\n      - uses: o/setup-go-lib/.github/actions/x@" + pin + "\n", "without scope: gragas",
		},
		"a call without its input": {
			"jobs:\n  a:\n    uses: ./.github/workflows/x.yml\n", "required input need",
		},
	} {
		got := strings.Join(callerProblems(t, "plant", tc.doc, map[string][]string{".github/workflows/x.yml": {"need"}}), "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
	sound := "jobs:\n  a:\n    steps:\n" + pinned + "  verdict:\n    needs: [a]\n    steps:\n" + pinned
	if got := callerProblems(t, "sound", sound, nil); len(got) != 0 {
		t.Errorf("a sound workflow is judged unsound: %v", got)
	}
}

// extraCheck is one entry of the go-lib call's extra-checks: the Taskfile target it runs and, where it
// gives one, the most time it may take, a whole number of minutes from 1 to 10, as GitHub's timeout-minutes.
type extraCheck struct {
	Task    string          `json:"task"`
	Timeout json.RawMessage `json:"timeout"`
	Paths   []string        `json:"paths"`
}

// pathGated is the one target whose entry may carry paths, the files a change must touch for it to run on a pull request, and
// gatedInputs() is every file or folder that check reads, which its paths must name: the tools module and the file that pins
// its builds, the Taskfile that names the tools, the systems and the flags, and the gate program that does the build and
// holds each file to its pin, with the module files and the internal packages it is built from. A check that skips a
// change to any of them would go green on a change that moves what it reads.
const pathGated = "ci-cross-tools"

func gatedInputs() []string {
	return []string{"tools/**", "tools.yaml", "Taskfile.yml", "go.mod", "go.sum", "cmd/gragas-dev/**", "internal/digest/**"}
}

// gatedCommands is each command the check runs and the function that implements it, in the gate program's own folder.
func gatedCommands() map[string]string {
	return map[string]string{
		"cmd/gragas-dev/toolscross.go": "runToolsCross",
		"cmd/gragas-dev/toolsgo.go":    "runToolsGo",
		"cmd/gragas-dev/toolscheck.go": "runToolsCheck",
	}
}

// gatedProblems is what is wrong with the paths of the path-gated entry, as a list of what the check reads: a command whose
// function is gone from its file, an internal package a command is built from (its imports, but the one that only writes
// output) that the paths do not name, and an internal path that names no package. A change to the checker itself, which the
// paths cannot name, is still caught on main's push, in the nightly and on a tag.
func gatedProblems(t *testing.T, paths []string) (out []string) {
	t.Helper()
	const module, output = "github.com/birdtable/gragas/", "internal/dev/say"
	for file, fn := range gatedCommands() {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, read(t, file), 0)
		if err != nil {
			out = append(out, file+": "+err.Error())
			continue
		}
		declared := false
		for _, d := range parsed.Decls {
			if decl, ok := d.(*ast.FuncDecl); ok && decl.Recv == nil && decl.Name.Name == fn {
				declared = true
			}
		}
		if !declared {
			out = append(out, file+" no longer declares "+fn+", the command the check runs")
		}
		for _, imp := range parsed.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			dir, ok := strings.CutPrefix(path, module)
			if ok && strings.HasPrefix(dir, "internal/") && dir != output && !slices.Contains(paths, dir+"/**") {
				out = append(out, "the paths do not name "+dir+", which "+fn+" is built from")
			}
		}
	}
	for _, p := range paths {
		dir, ok := strings.CutSuffix(p, "/**")
		if !ok || !strings.HasPrefix(dir, "internal/") {
			continue
		}
		if files, err := filepath.Glob(filepath.Join(root, filepath.FromSlash(dir), "*.go")); err != nil || len(files) == 0 {
			out = append(out, "the paths name "+dir+", which holds no package")
		}
	}
	slices.Sort(out)
	return out
}

// extraChecksProblems is what is wrong with the extra-checks of each call of the shared go-lib workflow in the
// workflow doc called name: a call with none, an entry naming no target of the Taskfile (targets), an entry whose
// timeout is not a whole number of minutes from 1 to 10 or its seconds are over its target's budget (budgets, in seconds, by task), and a ci-* target that no entry runs or an
// entry that runs a target that is not ci-*, so the caller and the Taskfile hold the same set. calls is the number
// of go-lib calls the doc holds.
func extraChecksProblems(t *testing.T, name, doc string, targets map[string]bool, budgets map[string]int) (out []string, calls int) {
	t.Helper()
	var f struct {
		Jobs map[string]struct {
			Uses string                     `json:"uses"`
			With map[string]json.RawMessage `json:"with"`
		} `json:"jobs"`
	}
	ciDocInto(t, doc, &f)
	for job, j := range f.Jobs {
		if !strings.Contains(j.Uses, "/go-lib.yml@") {
			continue
		}
		calls++
		raw, ok := j.With["extra-checks"]
		if !ok {
			out = append(out, name+": job "+job+" calls go-lib without extra-checks, so the tests and checks of this repository run nowhere")
			continue
		}
		// An input is a string at the workflow's edge, so a list may arrive as its JSON text.
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		var entries []extraCheck
		if err := json.Unmarshal(raw, &entries); err != nil {
			out = append(out, name+": job "+job+": extra-checks is not a list of {task, timeout}: "+err.Error())
			continue
		}
		named := map[string]bool{}
		for _, e := range entries {
			named[e.Task] = true
			if !targets[e.Task] {
				out = append(out, name+": job "+job+": extra-checks runs "+e.Task+", which is no target of the Taskfile")
			}
			if !strings.HasPrefix(e.Task, "ci-") {
				out = append(out, name+": job "+job+": extra-checks runs "+e.Task+", which is not a ci-* target")
			}
			narrow := e.Paths
			if len(narrow) == 1 && narrow[0] == "**" {
				narrow = nil // every file: the same as no paths
			}
			if e.Task != pathGated && len(narrow) > 0 {
				out = append(out, name+": job "+job+": the entry of "+e.Task+" has paths, which only "+pathGated+" may carry")
			}
			if e.Task == pathGated && len(narrow) > 0 {
				for _, want := range gatedInputs() {
					if !slices.Contains(narrow, want) {
						out = append(out, name+": job "+job+": the paths of "+e.Task+" miss "+want+", which the check reads")
					}
				}
			}
			if len(e.Timeout) == 0 {
				continue
			}
			limit, ok := budgets[e.Task]
			if !ok {
				out = append(out, name+": job "+job+": "+e.Task+" has no row in gate/budgets.yaml to hold its timeout to")
				continue
			}
			var minutes int
			if json.Unmarshal(e.Timeout, &minutes) != nil || strings.ContainsAny(string(e.Timeout), ".eE") {
				out = append(out, name+" job "+job+": the timeout of "+e.Task+" is "+string(e.Timeout)+", which is not a whole number of minutes")
				continue
			}
			if minutes < 1 || minutes > 10 {
				out = append(out, name+" job "+job+": the timeout of "+e.Task+" is "+strconv.Itoa(minutes)+" minutes, outside 1 to 10")
				continue
			}
			if minutes*60 > limit {
				out = append(out, name+" job "+job+": the timeout of "+e.Task+" is "+strconv.Itoa(minutes)+" minutes, over its budget of "+strconv.Itoa(limit)+" seconds")
			}
		}
		for target := range targets {
			if strings.HasPrefix(target, "ci-") && !named[target] {
				out = append(out, name+": job "+job+": extra-checks does not run "+target)
			}
		}
	}
	slices.Sort(out)
	return out, calls
}

// ciTargetsAndBudgets reads the Taskfile's targets and the budget rows of kind: task, and holds the two to one set of ci-*.
func ciTargetsAndBudgets(t *testing.T) (map[string]bool, map[string]int) {
	t.Helper()
	var tf struct {
		Tasks map[string]json.RawMessage `json:"tasks"`
	}
	ciDocInto(t, read(t, "Taskfile.yml"), &tf)
	targets := map[string]bool{}
	for name := range tf.Tasks {
		targets[name] = true
	}
	budgets := map[string]int{}
	row := regexp.MustCompile(`(?m)^  - \{id: (\S+), kind: task, unit: seconds, limit: ([0-9]+)\}$`)
	for _, m := range row.FindAllStringSubmatch(read(t, "gate/budgets.yaml"), -1) {
		n, _ := strconv.Atoi(m[2])
		budgets[m[1]] = n
	}
	for target := range targets {
		if _, ok := budgets[target]; strings.HasPrefix(target, "ci-") && !ok {
			t.Errorf("gate/budgets.yaml has no row of kind: task for %s", target)
		}
	}
	for id := range budgets {
		if !targets[id] {
			t.Errorf("gate/budgets.yaml has a row of kind: task for %s, which is no target of the Taskfile", id)
		}
	}
	return targets, budgets
}

// TestTheCallersExtraChecksAreTheTaskfilesCITargetsWithinTheirBudgets holds the go-lib call of test.yml to the Taskfile: every
// extra-checks entry names a target, no timeout is over its target's budget, and the entries are the ci-* targets,
// none missing and none extra. The fixture callers plant each fault, so the check is red on each, and a go-lib call
// with no extra-checks. Risk: a check that runs nowhere because the caller names a target that is gone, or one that
// a Taskfile target added and the caller never runs.
func TestTheCallersExtraChecksAreTheTaskfilesCITargetsWithinTheirBudgets(t *testing.T) {
	targets, budgets := ciTargetsAndBudgets(t)

	call := func(entries string) string {
		return "jobs:\n  ci:\n    uses: o/ci/.github/workflows/go-lib.yml@x\n    with:\n      extra-checks: |\n        " + entries + "\n"
	}
	all := func(skip, extra string) string {
		var e []string
		for target := range targets {
			if strings.HasPrefix(target, "ci-") && target != skip {
				e = append(e, `{"task": "`+target+`"}`)
			}
		}
		slices.Sort(e)
		if extra != "" {
			e = append(e, extra)
		}
		return call("[" + strings.Join(e, ", ") + "]")
	}
	fixtureTargets := targets
	if got, n := extraChecksProblems(t, "sound", all("", ""), fixtureTargets, budgets); len(got) != 0 || n != 1 {
		t.Errorf("a sound caller is judged unsound: %v (%d calls)", got, n)
	}
	var someTarget string
	// A target whose budget is under the ten minutes a timeout may be, so that ten is over it.
	for _, target := range slices.Sorted(maps.Keys(targets)) {
		if strings.HasPrefix(target, "ci-") && budgets[target] > 0 && budgets[target] < 600 {
			someTarget = target
			break
		}
	}
	if someTarget == "" {
		t.Fatal("no ci target has a budget under ten minutes: the plant of a timeout over its budget has none to plant on")
	}
	for name, tc := range map[string]struct {
		doc  string
		want string
	}{
		"a task naming no target":                {all("", `{"task": "ci-nowhere"}`), "no target of the Taskfile"},
		"an entry that is no ci target":          {all("", `{"task": "build"}`), "not a ci-* target"},
		"a ci target no entry runs":              {all(someTarget, ""), "does not run " + someTarget},
		"a timeout over the budget":              {all(someTarget, `{"task": "`+someTarget+`", "timeout": 10}`), "over its budget"},
		"a Go duration":                          {all(someTarget, `{"task": "`+someTarget+`", "timeout": "5m"}`), "not a whole number of minutes"},
		"a zero timeout":                         {all(someTarget, `{"task": "`+someTarget+`", "timeout": 0}`), "outside 1 to 10"},
		"a fraction":                             {all(someTarget, `{"task": "`+someTarget+`", "timeout": 1.5}`), "not a whole number of minutes"},
		"a negative timeout":                     {all(someTarget, `{"task": "`+someTarget+`", "timeout": -3}`), "outside 1 to 10"},
		"a timeout over ten minutes":             {all(someTarget, `{"task": "`+someTarget+`", "timeout": 11}`), "outside 1 to 10"},
		"paths missing tools.yaml":               {all(pathGated, `{"task": "`+pathGated+`", "paths": ["tools/**", "Taskfile.yml", "go.mod", "go.sum", "cmd/gragas-dev/**", "internal/**"]}`), "miss tools.yaml"},
		"paths missing the gate program":         {all(pathGated, `{"task": "`+pathGated+`", "paths": ["tools/**", "tools.yaml", "Taskfile.yml", "go.mod", "go.sum", "internal/**"]}`), "miss cmd/gragas-dev/**"},
		"paths on another target":                {all(someTarget, `{"task": "`+someTarget+`", "paths": ["tools/**"]}`), "which only " + pathGated + " may carry"},
		"a narrow list on another target of two": {all(someTarget, `{"task": "`+someTarget+`", "paths": ["**", "tools/**"]}`), "which only " + pathGated + " may carry"},
		"a go-lib call with no extra-checks":     {"jobs:\n  ci:\n    uses: o/ci/.github/workflows/go-lib.yml@x\n    with:\n      unit: false\n", "without extra-checks"},
	} {
		got, _ := extraChecksProblems(t, "plant", tc.doc, fixtureTargets, budgets)
		if !strings.Contains(strings.Join(got, "\n"), tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
	// The path-gated entry with every input is sound.
	gated := all(pathGated, `{"task": "`+pathGated+`", "timeout": 1, "paths": ["`+strings.Join(gatedInputs(), `", "`)+`"]}`)
	if got, _ := extraChecksProblems(t, "gated", gated, fixtureTargets, budgets); len(got) != 0 {
		t.Errorf("a path-gated entry with every input is judged unsound: %v", got)
	}
	// Every file, "**", is the same as no paths, on any entry.
	for _, target := range []string{someTarget, pathGated} {
		everything := all(target, `{"task": "`+target+`", "timeout": 1, "paths": ["**"]}`)
		if got, _ := extraChecksProblems(t, "everything", everything, fixtureTargets, budgets); len(got) != 0 {
			t.Errorf("paths of every file on %s are judged unsound: %v", target, got)
		}
	}
	// A timeout within the budget is sound.
	within := all(someTarget, `{"task": "`+someTarget+`", "timeout": 1}`)
	if got, _ := extraChecksProblems(t, "within", within, fixtureTargets, budgets); len(got) != 0 {
		t.Errorf("a timeout within its budget is judged over: %v", got)
	}

	// The real caller. A workflow with no go-lib call has nothing to hold yet, and says so once.
	got, calls := extraChecksProblems(t, ".github/workflows/test.yml", read(t, ".github/workflows/test.yml"), targets, budgets)
	if calls == 0 {
		t.Log("test.yml has no go-lib call yet, so its extra-checks are not held to the Taskfile; this binds as soon as the call exists")
	}
	for _, p := range got {
		t.Error(p)
	}
}

// TestThePathsOfTheCrossToolsCheckAreWhatItsCommandsAreBuiltFrom holds the internal packages in the paths of the path-gated
// entry to the imports of the three commands that do the check, and each of them to a package that exists. The plants are a
// package that does not exist and a command whose package is not named. Risk: a change to the pin compare or the lock read
// that skips the one check that holds the pins.
func TestThePathsOfTheCrossToolsCheckAreWhatItsCommandsAreBuiltFrom(t *testing.T) {
	if got := gatedProblems(t, gatedInputs()); len(got) != 0 {
		t.Errorf("the paths of %s are not what its commands are built from: %v", pathGated, got)
	}
	var without []string
	for _, p := range gatedInputs() {
		if p != "internal/digest/**" {
			without = append(without, p)
		}
	}
	if got := gatedProblems(t, without); !strings.Contains(strings.Join(got, "\n"), "do not name internal/digest") {
		t.Errorf("paths that leave out the package of the pin compare are judged sound: %v", got)
	}
	nowhere := append(slices.Clone(gatedInputs()), "internal/nowhere/**")
	if got := gatedProblems(t, nowhere); !strings.Contains(strings.Join(got, "\n"), "holds no package") {
		t.Errorf("paths naming a package that does not exist are judged sound: %v", got)
	}
}
