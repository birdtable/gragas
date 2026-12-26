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
		If    string      `json:"if"`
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

// mayCall says whether uses is a workflow or an action of birdtable/ci at main, exactly as written, or anything
// else at a full commit. birdtable/ci's main is protected, so what it holds is called there.
func mayCall(uses string) bool {
	path, ref, _ := strings.Cut(uses, "@")
	if p := strings.ToLower(path); strings.HasPrefix(p, "birdtable/ci/.github/workflows/") || strings.HasPrefix(p, "birdtable/ci/actions/") {
		return ref == "main"
	}
	return fortyHex.MatchString(uses)
}

// callerProblems is what is wrong with the workflow doc at path, called name, against the caller
// contract: a workflow or action of birdtable/ci is called at main and every other remote one at a
// full commit (40 hex), a call of a workflow of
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
			if !mayCall(u) {
				out = append(out, name+": job "+job+" uses "+u+", which is not pinned as it must be: birdtable/ci's workflows and actions at @main, every other one at a 40-hex commit")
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

// TestEveryCallerGivesWhatItCallsItsContract holds the workflows' caller contract: birdtable/ci's workflows
// and actions are called at main and every other action and workflow by full commit, a local reusable workflow's required inputs are set by its callers,
// and a verdict needs every other job of its workflow. It plants each fault. Risk: a floating tag
// that changes what runs under a green check, a call that lacks an input and runs on a default, a job the
// verdict does not wait for.
func TestEveryCallerGivesWhatItCallsItsContract(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(root, ".github", "workflows", "*.yml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no workflows found: %v", err)
	}
	required := map[string][]string{}
	docs := map[string]string{}
	for _, file := range files {
		rel, err := filepath.Rel(root, file)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.ToSlash(rel)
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
		"an action of ci at a full commit": {
			"jobs:\n  a:\n    steps:\n      - uses: birdtable/ci/actions/verdict@" + pin + "\n", "not pinned",
		},
		"a workflow of ci at a full commit": {
			"jobs:\n  a:\n    uses: birdtable/ci/.github/workflows/go-release.yml@" + pin + "\n", "not pinned",
		},
		"a workflow of ci at a tag": {
			"jobs:\n  a:\n    uses: birdtable/ci/.github/workflows/go-lib.yml@v1\n", "not pinned",
		},
		"another owner's action at a branch": {
			"jobs:\n  a:\n    steps:\n      - uses: actions/checkout@main\n", "not pinned",
		},
		"another owner's workflow of the same name at main": {
			"jobs:\n  a:\n    uses: o/ci/.github/workflows/go-lib.yml@main\n", "not pinned",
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
	atMain := "jobs:\n  a:\n    uses: birdtable/ci/.github/workflows/go-release.yml@main\n"
	if got := callerProblems(t, "sound", atMain, nil); len(got) != 0 {
		t.Errorf("a workflow of ci at main is judged unsound: %v", got)
	}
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
	Systems []string        `json:"systems"`
}

// pathGated is the one target whose entry may carry paths, the files a change must touch for it to run on a pull request, and
// gatedInputs() is every file or folder that check reads, which its paths must name: the tools module and the file that pins
// its builds, the Taskfile that names the tools, the systems and the flags, and the gate program that does the build and
// holds each file to its pin, with the module files and the internal packages it is built from. A check that skips a
// change to any of them would go green on a change that moves what it reads.
const pathGated = "ci-cross-tools-1"

// isPathGated says whether a target is one of the three that share the cross-tools check (ci-cross-tools-1 to -3), each held to the same paths.
func isPathGated(task string) bool { return strings.HasPrefix(task, "ci-cross-tools-") }

// gatedWho is how a problem names the path-gated targets.
const gatedWho = "the ci-cross-tools-N targets"

// mayCarryPaths says whether a target's entry may carry paths: the path-gated one, whose paths are held to what it reads, and
// the explorer's targets, which run only when a change touches the explorer or what builds it.
func mayCarryPaths(task string) bool {
	return isPathGated(task) || strings.HasPrefix(task, "ci-explorer-")
}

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

// extraSpec is what extraChecksProblems holds a call to: the Taskfile's targets, the budget rows in seconds by task, the shared
// workflow's file name (lib), the longest timeout in minutes, and the ci-* targets the caller need not run (except).
type extraSpec struct {
	targets    map[string]bool
	budgets    map[string]int
	lib        string
	maxMinutes int
	except     map[string]bool
}

// extraChecksProblems is what is wrong with the extra-checks of each call of the shared go-lib workflow in the
// workflow doc called name: a call with none, an entry naming no target of the Taskfile (targets), an entry whose
// timeout is not a whole number of minutes from 1 to 10 or its seconds are over its target's budget (budgets, in seconds, by task), and a ci-* target that no entry runs or an
// entry that runs a target that is not ci-*, so the caller and the Taskfile hold the same set. calls is the number
// of go-lib calls the doc holds.
func extraChecksProblems(t *testing.T, name, doc string, spec extraSpec) (out []string, calls int) {
	t.Helper()
	targets, budgets, lib, maxMinutes, except := spec.targets, spec.budgets, spec.lib, spec.maxMinutes, spec.except
	var f struct {
		Jobs map[string]struct {
			Uses string                     `json:"uses"`
			With map[string]json.RawMessage `json:"with"`
		} `json:"jobs"`
	}
	ciDocInto(t, doc, &f)
	for job, j := range f.Jobs {
		if !strings.Contains(j.Uses, "/"+lib+"@") {
			continue
		}
		calls++
		raw, ok := j.With["extra-checks"]
		if !ok {
			out = append(out, name+": job "+job+" calls "+strings.TrimSuffix(lib, ".yml")+" without extra-checks, so the tests and checks of this repository run nowhere")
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
			if !mayCarryPaths(e.Task) && len(narrow) > 0 {
				out = append(out, name+": job "+job+": the entry of "+e.Task+" has paths, which only "+gatedWho+" and the explorer targets may carry")
			}
			if isPathGated(e.Task) && len(narrow) > 0 {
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
			if minutes < 1 || minutes > maxMinutes {
				out = append(out, name+" job "+job+": the timeout of "+e.Task+" is "+strconv.Itoa(minutes)+" minutes, outside 1 to "+strconv.Itoa(maxMinutes))
				continue
			}
			if minutes*60 > limit {
				out = append(out, name+" job "+job+": the timeout of "+e.Task+" is "+strconv.Itoa(minutes)+" minutes, over its budget of "+strconv.Itoa(limit)+" seconds")
			}
		}
		for target := range targets {
			if strings.HasPrefix(target, "ci-") && !named[target] && !except[target] {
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
	if got, n := extraChecksProblems(t, "sound", all("", ""), extraSpec{targets: fixtureTargets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nil}); len(got) != 0 || n != 1 {
		t.Errorf("a sound caller is judged unsound: %v (%d calls)", got, n)
	}
	var someTarget string
	// A target whose budget is under the ten minutes a timeout may be, so that ten is over it.
	for _, target := range slices.Sorted(maps.Keys(targets)) {
		if strings.HasPrefix(target, "ci-") && budgets[target] > 0 && budgets[target] < 600 && !mayCarryPaths(target) {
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
		"paths on another target":                {all(someTarget, `{"task": "`+someTarget+`", "paths": ["tools/**"]}`), "which only " + gatedWho + " and the explorer targets may carry"},
		"a narrow list on another target of two": {all(someTarget, `{"task": "`+someTarget+`", "paths": ["**", "tools/**"]}`), "which only " + gatedWho + " and the explorer targets may carry"},
		"a go-lib call with no extra-checks":     {"jobs:\n  ci:\n    uses: o/ci/.github/workflows/go-lib.yml@x\n    with:\n      unit: false\n", "without extra-checks"},
	} {
		got, _ := extraChecksProblems(t, "plant", tc.doc, extraSpec{targets: fixtureTargets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nil})
		if !strings.Contains(strings.Join(got, "\n"), tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
	// The path-gated entry with every input is sound.
	gated := all(pathGated, `{"task": "`+pathGated+`", "timeout": 1, "paths": ["`+strings.Join(gatedInputs(), `", "`)+`"]}`)
	if got, _ := extraChecksProblems(t, "gated", gated, extraSpec{targets: fixtureTargets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nil}); len(got) != 0 {
		t.Errorf("a path-gated entry with every input is judged unsound: %v", got)
	}
	// Every file, "**", is the same as no paths, on any entry.
	for _, target := range []string{someTarget, pathGated} {
		everything := all(target, `{"task": "`+target+`", "timeout": 1, "paths": ["**"]}`)
		if got, _ := extraChecksProblems(t, "everything", everything, extraSpec{targets: fixtureTargets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nil}); len(got) != 0 {
			t.Errorf("paths of every file on %s are judged unsound: %v", target, got)
		}
	}
	// A timeout within the budget is sound.
	within := all(someTarget, `{"task": "`+someTarget+`", "timeout": 1}`)
	if got, _ := extraChecksProblems(t, "within", within, extraSpec{targets: fixtureTargets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nil}); len(got) != 0 {
		t.Errorf("a timeout within its budget is judged over: %v", got)
	}

	// The real caller. The checks only the night runs are long-runs.yml's, so test.yml does not name them.
	got, calls := extraChecksProblems(t, ".github/workflows/test.yml", read(t, ".github/workflows/test.yml"), extraSpec{targets: targets, budgets: budgets, lib: "go-lib.yml", maxMinutes: 10, except: nightlyCheckTargets(t)})
	if calls != 1 {
		t.Errorf("test.yml holds %d go-lib calls, want the one", calls)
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

// thinCallerProblems is what is wrong with the shape of the thin caller workflow doc called name: a job that is neither
// a call of birdtable/ci's go-lib.yml nor a verdict, a call or action that mayCall refuses (the go-lib call and the verdict action are at main), a job with a run
// step of its own, a go-lib call that gives no extra-checks, and a verdict that does not ask for proof: true.
func thinCallerProblems(t *testing.T, name, doc string) []string {
	t.Helper()
	const goLib, verdict = "birdtable/ci/.github/workflows/go-lib.yml@", "birdtable/ci/actions/verdict@"
	var f callerFile
	ciDocInto(t, doc, &f)
	var out []string
	if len(f.Jobs) == 0 {
		return []string{name + " holds no job"}
	}
	for job, j := range f.Jobs {
		for _, s := range j.Steps {
			if s.Run != "" {
				out = append(out, name+": job "+job+" has a run step, and a job here has none of its own")
			}
		}
		switch {
		case strings.HasPrefix(j.Uses, goLib):
			if !mayCall(j.Uses) {
				out = append(out, name+": job "+job+" calls "+j.Uses+", which is not pinned as it must be: birdtable/ci's workflows and actions at @main, every other one at a 40-hex commit")
			}
			if len(j.Steps) > 0 {
				out = append(out, name+": job "+job+" calls go-lib and has steps of its own")
			}
			if _, ok := j.With["extra-checks"]; !ok {
				out = append(out, name+": job "+job+" calls go-lib without extra-checks")
			}
		case j.Uses == "" && len(j.Steps) == 1 && strings.HasPrefix(j.Steps[0].Uses, verdict):
			s := j.Steps[0]
			if !mayCall(s.Uses) {
				out = append(out, name+": job "+job+" uses "+s.Uses+", which is not pinned as it must be: birdtable/ci's workflows and actions at @main, every other one at a 40-hex commit")
			}
			if s.With["proof"] != "true" {
				out = append(out, name+": the verdict of job "+job+" does not set proof: true")
			}
			if !strings.Contains(j.If, "always()") {
				out = append(out, name+": the verdict of job "+job+" does not run if: always(), so a red or skipped ci skips it and the required check goes green")
			}
		default:
			out = append(out, name+": job "+job+" is neither a call of birdtable/ci's go-lib.yml nor its verdict action alone")
		}
	}
	return out
}

// TestTestYmlIsTheThinGoLibCaller holds test.yml to its shape: every job is the go-lib call or the verdict action,
// the call and the action at main, none with a run step, and the verdict asks for proof. The plants are each fault. Risk: a
// step of its own growing back in the caller, so a check runs that birdtable/ci does not own or judge, or a floating
// pin changing what runs under the one required check, or a verdict that lets a tree go unproved.
func TestTestYmlIsTheThinGoLibCaller(t *testing.T) {
	const path = ".github/workflows/test.yml"
	if got := thinCallerProblems(t, path, read(t, path)); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	var f callerFile
	workflowInto(t, path, &f)
	if _, ok := f.Jobs["ci"]; !ok {
		t.Errorf("%s has no ci job, the go-lib call", path)
	}
	if _, ok := f.Jobs["verdict"]; !ok {
		t.Errorf("%s has no verdict job", path)
	}

	pin := strings.Repeat("ab12", 10)
	lib := "  ci:\n    uses: birdtable/ci/.github/workflows/go-lib.yml@main\n    with:\n      extra-checks: '[]'\n"
	ver := "  verdict:\n    if: ${{ always() }}\n    needs: [ci]\n    steps:\n      - uses: birdtable/ci/actions/verdict@main\n        with:\n          proof: true\n"
	sound := "jobs:\n" + lib + ver
	if got := thinCallerProblems(t, "sound", sound); len(got) != 0 {
		t.Errorf("a sound thin caller is judged unsound: %v", got)
	}
	for name, tc := range map[string]struct {
		doc  string
		want string
	}{
		"a floating go-lib":        {"jobs:\n  ci:\n    uses: birdtable/ci/.github/workflows/go-lib.yml@v1\n    with:\n      extra-checks: '[]'\n" + ver, "not pinned"},
		"a verdict at a commit":    {"jobs:\n" + lib + strings.Replace(ver, "@main", "@"+pin, 1), "not pinned"},
		"a floating verdict":       {"jobs:\n" + lib + "  verdict:\n    steps:\n      - uses: birdtable/ci/actions/verdict@v1\n        with:\n          proof: true\n", "not pinned"},
		"a run step":               {"jobs:\n" + lib + ver + "  extra:\n    runs-on: ubuntu-latest\n    steps:\n      - run: go test ./...\n", "has a run step"},
		"a run beside verdict":     {"jobs:\n" + lib + ver + "      - run: echo hi\n", "has a run step"},
		"another job's action":     {"jobs:\n" + lib + ver + "  other:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + pin + "\n", "neither a call"},
		"a verdict not always run": {"jobs:\n" + lib + strings.Replace(ver, "    if: ${{ always() }}\n", "", 1), "does not run if: always()"},
		"a verdict without proof":  {"jobs:\n" + lib + "  verdict:\n    steps:\n      - uses: birdtable/ci/actions/verdict@main\n", "does not set proof: true"},
		"a call with no checks":    {"jobs:\n  ci:\n    uses: birdtable/ci/.github/workflows/go-lib.yml@main\n" + ver, "without extra-checks"},
		"no job":                   {"name: x\n", "holds no job"},
	} {
		if got := strings.Join(thinCallerProblems(t, "plant", tc.doc), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}

// callSkippedProblems is what is wrong with the verdict's call-skipped, skipped, against the ci job's if, ciIf: the if
// must be the private-repository guard around the events that run the call, with one synchronize term and one term for
// the label that changes nothing, and call-skipped must be the negation of those events without those two terms, word
// for word. The verdict is told of such a label by other-label, not by call-skipped. So the verdict is told the call skipped where
// it does not run (a builder's pull request without ci:full, a draft drain), and the action turns that red on a pull
// request; a ready drain pushed to without ci:full, whose call the synchronize term skips, is red by its needs.
func callSkippedProblems(ciIf, skipped string) []string {
	unwrap := func(s string) string {
		s = strings.TrimSpace(s)
		if strings.HasPrefix(s, "${{") && strings.HasSuffix(s, "}}") {
			s = strings.TrimSpace(s[3 : len(s)-2])
		}
		return s
	}
	const guard = "!github.event.repository.private && ("
	const sync = " && github.event.action != 'synchronize'"
	const label = ` && !(github.event.action == 'labeled' && !contains(fromJSON('["ci:full","ci:os","ci:race-all"]'), github.event.label.name))`
	ciIf, skipped = unwrap(ciIf), unwrap(skipped)
	if !strings.HasPrefix(ciIf, guard) || !strings.HasSuffix(ciIf, ")") {
		return []string{"the ci job's if, " + strconv.Quote(ciIf) + ", is not " + strconv.Quote(guard+"<events>)")}
	}
	events := ciIf[len(guard) : len(ciIf)-1]
	if n := strings.Count(events, sync); n != 1 {
		return []string{"the ci job's if holds the synchronize term " + strconv.Itoa(n) + " times, want once: " + strconv.Quote(events)}
	}
	if n := strings.Count(events, label); n != 1 {
		return []string{"the ci job's if holds the other-label term " + strconv.Itoa(n) + " times, want once: " + strconv.Quote(events)}
	}
	if want := "!(" + strings.Replace(strings.Replace(events, sync, "", 1), label, "", 1) + ")"; skipped != want {
		return []string{"the verdict's call-skipped, " + strconv.Quote(skipped) + ", is not the negation of the ci job's events without the synchronize and other-label terms, " + strconv.Quote(want)}
	}
	return nil
}

// TestTheVerdictsCallSkippedIsTheNegationOfTheCiJobsIf holds test.yml's verdict's call-skipped to the ci job's
// if: the negation of the events that run the call, without the terms that skip a ready drain's synchronize and a
// label that changes nothing. Since
// birdtable/ci c02d902 a skipped call on a pull request is red whatever call-skipped says, so the input no longer
// decides green or red: the verdict reads it on a pull request to name the cause in its red. The plants: call-skipped
// true, call-skipped keeping the synchronize term, the ci:full term gone from the if alone, the private guard gone,
// the synchronize term gone, and the other-label term gone. Risk: a call-skipped that drifts from the if, so that the verdict's red names the
// wrong cause, or says nothing where the call was meant to skip.
func TestTheVerdictsCallSkippedIsTheNegationOfTheCiJobsIf(t *testing.T) {
	const path = ".github/workflows/test.yml"
	var f callerFile
	workflowInto(t, path, &f)
	ciIf := f.Jobs["ci"].If
	skipped, found := "", false
	for _, s := range f.Jobs["verdict"].Steps {
		if strings.HasPrefix(s.Uses, "birdtable/ci/actions/verdict@") {
			skipped, found = s.With["call-skipped"], true
		}
	}
	if !found {
		t.Fatalf("%s's verdict job has no step of birdtable/ci's verdict action", path)
	}
	if got := callSkippedProblems(ciIf, skipped); len(got) != 0 {
		t.Error(strings.Join(got, "\n"))
	}
	const sync = " && github.event.action != 'synchronize'"
	const full = "contains(github.event.pull_request.labels.*.name, 'ci:full') || "
	const label = ` && !(github.event.action == 'labeled' && !contains(fromJSON('["ci:full","ci:os","ci:race-all"]'), github.event.label.name))`
	events := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(ciIf, "${{"), "}}")), "!github.event.repository.private && ("), ")")
	for name, tc := range map[string]struct{ ciIf, skipped, want string }{
		"call-skipped true":                   {ciIf, "${{ true }}", "is not the negation"},
		"call-skipped keeps synchronize":      {ciIf, "${{ !(" + events + ") }}", "is not the negation"},
		"the if without ci:full":              {strings.Replace(ciIf, full, "", 1), skipped, "is not the negation"},
		"the if without the private guard":    {"${{ " + events + " }}", skipped, "is not"},
		"the if without the synchronize term": {strings.Replace(ciIf, sync, "", 1), skipped, "synchronize term 0 times"},
		"the if without the other-label term": {strings.Replace(ciIf, label, "", 1), skipped, "other-label term 0 times"},
	} {
		if tc.ciIf == ciIf && tc.skipped == skipped {
			t.Fatalf("%s: the plant changes nothing", name)
		}
		if got := strings.Join(callSkippedProblems(tc.ciIf, tc.skipped), "\n"); !strings.Contains(got, tc.want) {
			t.Errorf("%s: the check says %q, want it to name %q", name, got, tc.want)
		}
	}
}

// goLibTimeoutProblem is what is wrong with the test-timeout a go-lib call gives, a Go duration, against the limit of the
// budget row job-go-lib-unit, in seconds: none given, one that is no whole number of minutes, or one that is not the row.
func goLibTimeoutProblem(given string, rowSeconds int) string {
	m := regexp.MustCompile(`^([0-9]+)m$`).FindStringSubmatch(given)
	if m == nil {
		return "test-timeout " + strconv.Quote(given) + " is not a whole number of minutes such as 20m"
	}
	n, _ := strconv.Atoi(m[1])
	if n*60 != rowSeconds {
		return "test-timeout " + given + " is " + strconv.Itoa(n*60) + " seconds, and the row job-go-lib-unit of gate/budgets.yaml says " + strconv.Itoa(rowSeconds)
	}
	return ""
}

// TestTheGoLibTestTimeoutIsItsBudgetRow holds the test-timeout of test.yml's go-lib call, the time each unit job
// of the shared workflow runs its tests under, to the row job-go-lib-unit of gate/budgets.yaml: the unit jobs were the
// ci-test-* targets, each held to a row, and this input is where their timeouts went. Planted failure: the input
// deleted, changed to 60m, or given as a bare number. Risk: a hung test holding a runner for an hour, or a row that no job obeys.
func TestTheGoLibTestTimeoutIsItsBudgetRow(t *testing.T) {
	var f callerFile
	workflowInto(t, ".github/workflows/test.yml", &f)
	given := f.Jobs["ci"].With["test-timeout"]
	m := regexp.MustCompile(`(?m)^  - id: job-go-lib-unit\n    kind: job\n.*\n    unit: seconds\n    limit: ([0-9]+)$`).FindStringSubmatch(read(t, "gate/budgets.yaml"))
	if m == nil {
		t.Fatal("gate/budgets.yaml has no row job-go-lib-unit of kind: job, in seconds")
	}
	row, _ := strconv.Atoi(m[1])
	if p := goLibTimeoutProblem(given, row); p != "" {
		t.Error(p)
	}
	for name, planted := range map[string]string{"deleted": "", "changed to 60m": "60m", "a bare number": "20"} {
		if goLibTimeoutProblem(planted, row) == "" {
			t.Errorf("a test-timeout %s is judged sound", name)
		}
	}
}

// nightlyCheckTargets is the Taskfile targets long-runs.yml's go-nightly call names in extra-checks: the checks only the night runs.
func nightlyCheckTargets(t *testing.T) map[string]bool {
	t.Helper()
	var f struct {
		Jobs map[string]struct {
			Uses string                     `json:"uses"`
			With map[string]json.RawMessage `json:"with"`
		} `json:"jobs"`
	}
	ciDocInto(t, read(t, ".github/workflows/long-runs.yml"), &f)
	out := map[string]bool{}
	for _, j := range f.Jobs {
		if !strings.Contains(j.Uses, "/go-nightly.yml@") {
			continue
		}
		raw := j.With["extra-checks"]
		if len(raw) == 0 {
			continue
		}
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		var entries []extraCheck
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("long-runs.yml: extra-checks is not a list of {task, timeout}: %v", err)
		}
		for _, e := range entries {
			out[e.Task] = true
		}
	}
	return out
}

// TestTheNightlyExtraChecksAreTheTaskfilesCITargetsWithinTheirBudgets holds the go-nightly call of long-runs.yml to the
// Taskfile as test.yml's go-lib call is held: every entry a ci-* target with a row in gate/budgets.yaml, a timeout a whole
// number of minutes from 1 to 60, the night's budget (go-lib's pull request has 10), and its seconds within its row. The night
// need not run every ci-* target: test.yml runs the rest. Planted failure: a timeout of 61, one over its row, and a target
// that is no ci-* one. Risk: a night's check that runs past its row, or a target that is gone, and nothing says so.
func TestTheNightlyExtraChecksAreTheTaskfilesCITargetsWithinTheirBudgets(t *testing.T) {
	targets, budgets := ciTargetsAndBudgets(t)
	const base = "jobs:\n  nightly:\n    uses: o/ci/.github/workflows/go-nightly.yml@x\n    with:\n      extra-checks: |\n        "
	var someTarget string
	for _, target := range slices.Sorted(maps.Keys(targets)) {
		if strings.HasPrefix(target, "ci-") && budgets[target] > 0 && budgets[target] < 3600 && !mayCarryPaths(target) {
			someTarget = target
			break
		}
	}
	if someTarget == "" {
		t.Fatal("no ci target has a budget under an hour: the plant of a timeout over its budget has none to plant on")
	}
	check := func(entry string) []string {
		got, _ := extraChecksProblems(t, "plant", base+"["+entry+"]\n", extraSpec{targets: targets, budgets: budgets, lib: "go-nightly.yml", maxMinutes: 60, except: targets})
		return got
	}
	if got := check(`{"task": "` + someTarget + `", "timeout": 1}`); len(got) != 0 {
		t.Errorf("a nightly entry within its row is judged red: %v", got)
	}
	for name, tc := range map[string]struct{ entry, want string }{
		"a timeout over an hour": {`{"task": "` + someTarget + `", "timeout": 61}`, "outside 1 to 60"},
		"a timeout over its row": {`{"task": "` + someTarget + `", "timeout": 60}`, "over its budget"},
		"a target that is no ci": {`{"task": "build"}`, "not a ci-* target"},
		"a target that is gone":  {`{"task": "ci-nowhere"}`, "no target of the Taskfile"},
		"a Go duration":          {`{"task": "` + someTarget + `", "timeout": "5m"}`, "not a whole number of minutes"},
	} {
		if got := check(tc.entry); !strings.Contains(strings.Join(got, "\n"), tc.want) {
			t.Errorf("with %s, the nightly entry is not red for %q: %v", name, tc.want, got)
		}
	}
	got, calls := extraChecksProblems(t, ".github/workflows/long-runs.yml", read(t, ".github/workflows/long-runs.yml"), extraSpec{targets: targets, budgets: budgets, lib: "go-nightly.yml", maxMinutes: 60, except: targets})
	if calls != 1 {
		t.Errorf("long-runs.yml holds %d go-nightly calls, want the one", calls)
	}
	for _, p := range got {
		t.Error(p)
	}
}

// cgoProblems: in the workflow file, the one job that calls birdtable/ci's callee (go-lib.yml or
// go-nightly.yml) sets cgo: true, so every job of it that sets up Go builds and tests with
// CGO_ENABLED=1, the store's DuckDB engine among the code, the Windows leg too.
func cgoProblems(file, callee, text string) []string {
	var w struct {
		Jobs map[string]struct {
			Uses string  `json:"uses"`
			With ciTexts `json:"with"`
		} `json:"jobs"`
	}
	if err := decodeWorkflow(text, &w); err != nil {
		return []string{file + ": " + err.Error()}
	}
	var out []string
	calls := 0
	for name, j := range w.Jobs {
		if !strings.HasPrefix(j.Uses, "birdtable/ci/.github/workflows/"+callee+"@") {
			continue
		}
		calls++
		if j.With["cgo"] != "true" {
			out = append(out, file+": job "+name+" calls "+callee+" without cgo: true")
		}
	}
	if calls != 1 {
		out = append(out, file+": "+strconv.Itoa(calls)+" calls of "+callee+", want one")
	}
	slices.Sort(out)
	return out
}

// TestTheGoCallersBuildWithCgo: test.yml's go-lib call and long-runs.yml's go-nightly call each set
// cgo: true. Risk: a caller that drops it tests a build that is not the one that ships, and the
// Windows leg goes back to cgo off with nothing red.
func TestTheGoCallersBuildWithCgo(t *testing.T) {
	t.Parallel()
	const line = "      cgo: true\n"
	for _, c := range []struct{ file, callee string }{{testWorkflowFile, "go-lib.yml"}, {longRunsFile, "go-nightly.yml"}} {
		text := read(t, c.file)
		if p := cgoProblems(c.file, c.callee, text); len(p) > 0 {
			t.Errorf("%s", strings.Join(p, "\n"))
		}
		if strings.Count(text, line) != 1 {
			t.Fatalf("the plant finds %d of %q in %s, want one", strings.Count(text, line), line, c.file)
		}
		for name, planted := range map[string]string{
			"cgo removed": strings.Replace(text, line, "", 1),
			"cgo false":   strings.Replace(text, line, "      cgo: false\n", 1),
		} {
			if got := strings.Join(cgoProblems(c.file, c.callee, planted), "\n"); !strings.Contains(got, "without cgo: true") {
				t.Errorf("%s, %s: want a problem saying it calls %s without cgo: true, got:\n%s", c.file, name, c.callee, got)
			}
		}
	}
}
