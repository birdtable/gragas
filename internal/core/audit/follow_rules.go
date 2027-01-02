package audit

import (
	"path"
	"slices"
	"strconv"
	"strings"
)

// testRun is a command that runs tests.
type testRun struct {
	// runner is go, turbo, nx or a JavaScript runner.
	runner string
	args   []string
	step   GateStep
}

// testRunOf reads a step as a test run, through the programs that start one of
// a package.
func testRunOf(s GateStep) (testRun, bool) {
	return runnerOf(s, unwrappedRunner(s.Words))
}

// unwrappedRunner takes off npx and the like.
func unwrappedRunner(words []string) []string {
	for len(words) > 1 {
		head := path.Base(words[0])
		switch {
		case head == "npx" || head == "bunx":
			words = words[1:]
		case (head == "npm" || head == "pnpm" || head == "yarn") && (words[1] == "exec" || words[1] == "dlx"):
			words = words[2:]
		default:
			return words
		}
		for len(words) > 0 && strings.HasPrefix(words[0], "-") {
			words = words[1:]
		}
		words = unversioned(words)
	}
	return words
}

// unversioned takes the version off the program a runner is given, before any
// name is compared. What is no plain version of a package stays as written.
func unversioned(words []string) []string {
	if len(words) == 0 || !plainProgram.MatchString(words[0]) || archive.MatchString(words[0]) {
		return words
	}
	i := strings.LastIndex(words[0], "@")
	if i <= 0 {
		return words
	}
	return append([]string{words[0][:i]}, words[1:]...)
}

func runnerOf(s GateStep, words []string) (testRun, bool) {
	if len(words) == 0 {
		return testRun{}, false
	}
	head, args := path.Base(words[0]), words[1:]
	run := testRun{runner: head, args: args, step: s}
	switch head {
	case "go":
		sub := afterChdir(args)
		// gotestsum started by go itself
		if len(sub) > 1 && (sub[0] == "run" || sub[0] == "tool") && isGotestsum(sub[1]) {
			run.args = sub[2:]
			return run, true
		}
		if len(sub) == 0 || sub[0] != "test" || slices.Contains(sub, "-c") {
			return testRun{}, false
		}
		run.args = sub[1:]
	case "gotestsum":
		run.runner = "go"
	case "jest", "vitest", "ava", "mocha":
		if len(args) > 0 && (args[0] == "install" || args[0] == "add") {
			return testRun{}, false
		}
	case "playwright":
		if len(args) == 0 || args[0] != "test" {
			return testRun{}, false
		}
		run.args = args[1:]
	case "turbo", "nx":
		if !namesTestTask(args) {
			return testRun{}, false
		}
	default:
		return testRun{}, false
	}
	return run, true
}

func testTask(names string) bool {
	return slices.ContainsFunc(strings.Split(names, ","), func(n string) bool {
		if i := strings.LastIndexAny(n, ":#"); i >= 0 {
			n = n[i+1:]
		}
		return n == "test" || n == "e2e" || strings.HasPrefix(n, "test-")
	})
}

// namesTestTask says a call of turbo or nx names a task of tests: by --target,
// or as a word that is not the project after a build or a lint.
func namesTestTask(args []string) bool {
	if v, ok := flag(args, "--target", "--targets", "-t"); ok {
		return testTask(v)
	}
	for i, a := range args {
		valued := i > 0 && slices.Contains([]string{"--filter", "--projects", "-p", "--exclude"}, args[i-1])
		switch {
		case valued || strings.HasPrefix(a, "-") || a == "run" || a == "run-many" || a == "affected":
		case a == "build" || a == "lint":
			return false
		case testTask(a):
			return true
		}
	}
	return false
}

// flag is the value of the first of the names among args, "" for a name that
// stands alone, and whether one is there.
func flag(args []string, names ...string) (value string, found bool) {
	for i, a := range args {
		if a == "--args" || a == "-args" {
			break
		}
		name, value, joined := strings.Cut(a, "=")
		if !slices.Contains(names, name) {
			continue
		}
		if !joined && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			value = args[i+1]
		}
		return value, true
	}
	return "", false
}

// variableOf is the value a step's variable has, and whether it is set.
func variableOf(s GateStep, name string) (string, bool) {
	for _, set := range slices.Backward(s.Vars) {
		if n, v, ok := strings.Cut(set, "="); ok && n == name {
			return v, true
		}
	}
	return "", false
}

func switchedOn(s GateStep, name string) bool {
	v, ok := variableOf(s, name)
	return ok && v != "" && v != "0" && v != "false"
}

// readings are the run as its variables surely are, and once for each value the
// variable its runner asks may have too. What is red under one is red.
func (r testRun) readings() []testRun {
	name := map[string]string{"go": "GOFLAGS", "turbo": "TURBO_FORCE", "nx": "NX_SKIP_NX_CACHE"}[r.runner]
	out := []testRun{r}
	for _, a := range r.step.May {
		if name != "" && named(name)(a) {
			may := r
			may.step.Vars = []string{a}
			out = append(out, may)
		}
	}
	return out
}

// mayUpdate is updates under any value a variable may have.
func mayUpdate(s GateStep) bool {
	if updates(s) {
		return true
	}
	return slices.ContainsFunc(s.May, func(a string) bool {
		one := GateStep{Vars: []string{a}}
		return switchedOn(one, "UPDATE_GOLDEN") || switchedOn(one, "UPDATE_GOLDENS") || switchedOn(one, "UPDATE_SNAPSHOTS")
	})
}

func (r testRun) mayCache() bool { return slices.ContainsFunc(r.readings(), testRun.cached) }

// leftOut is the flag by which a run leaves tests out under any reading.
func (r testRun) leftOut() string {
	for _, o := range r.readings() {
		if by := o.selects(); by != "" {
			return by
		}
	}
	return ""
}

// goFlag is the names a flag of go test goes by.
func goFlag(name string) []string { return []string{"-" + name, "--" + name, "-test." + name} }

// updateFlags are the options by which a runner writes its golden files again.
func updateFlags(runner string) []string {
	switch runner {
	case "go":
		var out []string
		for _, n := range []string{"update", "update-golden", "update_golden", "updategolden", "update-goldens", "update_goldens", "updategoldens"} {
			out = append(out, "-"+n, "--"+n)
		}
		return out
	case "mocha":
		// mocha's -u names its interface
		return []string{"--update"}
	}
	return []string{"-u", "--update", "--updateSnapshot", "--update-snapshots"}
}

// updates says a command writes golden files again.
func updates(s GateStep) bool {
	if switchedOn(s, "UPDATE_GOLDEN") || switchedOn(s, "UPDATE_GOLDENS") || switchedOn(s, "UPDATE_SNAPSHOTS") {
		return true
	}
	run, ok := testRunOf(s)
	if !ok {
		return false
	}
	// an option of the test binary stands after -args as well
	args := slices.DeleteFunc(slices.Clone(run.args), func(a string) bool { return a == "-args" || a == "--args" })
	value, there := flag(args, updateFlags(run.runner)...)
	return there && value != "false" && value != "none"
}

// measures says a run of go test is one of fuzzing, benchmarks or listing.
func (r testRun) measures() bool {
	_, ok := flag(r.args, slices.Concat(goFlag("fuzz"), goFlag("bench"), goFlag("list"))...)
	return r.runner == "go" && ok
}

// cached says a test run may take an answer from a cache.
func (r testRun) cached() bool {
	switch r.runner {
	case "go":
		if r.measures() {
			return false
		}
		if v, ok := flag(r.args, goFlag("count")...); ok {
			return !counted(v)
		}
		flags, _ := variableOf(r.step, "GOFLAGS")
		v, ok := flag(strings.Fields(flags), goFlag("count")...)
		return !ok || !counted(v)
	case "turbo":
		v, ok := flag(r.args, "--force")
		return (!ok || v == "false") && !switchedOn(r.step, "TURBO_FORCE")
	case "nx":
		v, ok := flag(r.args, "--skip-nx-cache", "--skipNxCache")
		return (!ok || v == "false") && !switchedOn(r.step, "NX_SKIP_NX_CACHE")
	}
	return false
}

func counted(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n > 0
}

// hidesFlags says a test run holds a variable where a flag may stand.
func hidesFlags(s GateStep) bool {
	run, ok := testRunOf(s)
	if !ok {
		return false
	}
	flags, _ := variableOf(s, "GOFLAGS")
	hidden := func(a string) bool { return named("GOFLAGS")(a) && strings.Contains(a, unknownWord) }
	return run.runner == "go" && (strings.Contains(flags, unknownWord) || slices.ContainsFunc(s.May, hidden)) ||
		slices.ContainsFunc(run.args, func(a string) bool { return strings.HasPrefix(a, unknownWord) })
}

// selects is the flag by which a run leaves tests out, "" for a whole run.
func (r testRun) selects() string {
	names := []string{"--changed", "--onlyChanged", "--only-changed", "--changedSince", "--findRelatedTests"}
	switch r.runner {
	case "go":
		if r.measures() {
			return ""
		}
		names = slices.Concat(goFlag("run"), goFlag("skip"))
	case "jest":
		names = append(names, "-o")
	case "nx":
		if len(r.args) > 0 && strings.HasPrefix(r.args[0], "affected") {
			return "affected"
		}
	}
	args := r.args
	if r.runner == "go" {
		set, _ := variableOf(r.step, "GOFLAGS")
		args = slices.Concat(strings.Fields(set), args)
	}
	for _, n := range names {
		if _, ok := flag(args, n); ok {
			return n
		}
	}
	return ""
}

// place is where a run stands: its runner, its gate and its folder.
func (r testRun) place() [4]string {
	return [4]string{r.runner, r.step.File, r.step.Hook, r.step.Away}
}

// wholes are the places where a run that counts leaves nothing out. It is asked
// once of each run: asking every pair grows by the square of the runs.
func wholes(runs []testRun, leftOut func(testRun) string) map[[4]string]bool {
	out := map[[4]string]bool{}
	for _, o := range runs {
		if o.step.Counts && !o.measures() && leftOut(o) == "" && (o.runner != "go" || slices.Contains(o.args, "./...")) {
			out[o.place()] = true
		}
	}
	return out
}

// NoTestRun is why a key is not judged where the gates run no test that is
// seen.
const NoTestRun = "no test run is seen in a gate: run the tests from a push hook in the repository or from a workflow step"

// testRuns are the test runs among the steps, and of them those no commit hook
// starts.
func testRuns(f Followed) (all, pushed []testRun) {
	for _, s := range f.Steps {
		if run, ok := testRunOf(s); ok {
			all = append(all, run)
			if !commitHook(s.Hook) {
				pushed = append(pushed, run)
			}
		}
	}
	return all, pushed
}

// reachedAt is what is missing at the step, with the calls that lead there.
func reachedAt(s GateStep, missing string) string {
	if len(s.Chain) > 1 {
		missing += " (reached by " + strings.Join(s.Chain[1:], ", ") + ")"
	}
	return missing
}

// CheckTestSteps asks of the steps the gates reach that a test run takes no
// cached answer, that none leaves tests out, and that none writes golden files.
// Each is asked where a rule binds its key. A finding stands whatever else was
// not followed; a pass needs every step followed and a test run seen.
func CheckTestSteps(rules RepoRules, f Followed) (out []Finding, rows []NotChecked) {
	all, pushed := testRuns(f)
	var cached, selected, golden []Finding
	whole := wholes(pushed, testRun.leftOut)
	// somewhere are the gates that have a whole run at all, and unknown those
	// with one in a folder that is not known.
	somewhere, unknown, unpaired := map[[3]string]bool{}, map[[3]string]bool{}, ""
	for p := range whole {
		gate := [3]string{p[0], p[1], p[2]}
		somewhere[gate] = true
		unknown[gate] = unknown[gate] || !knownFolder(p[3])
	}
	for _, r := range pushed {
		if r.mayCache() {
			cached = append(cached, found(rules, KeyCached, r.step.File, r.step.Line, reachedAt(r.step, "this test run may take its answer from a cache")))
		}
		by, p := r.leftOut(), r.place()
		gate := [3]string{p[0], p[1], p[2]}
		switch {
		case by == "" || whole[p] && knownFolder(p[3]):
		case unknown[gate] || somewhere[gate] && !knownFolder(p[3]):
			unpaired = r.step.File + ": whether the run of all the tests is from the same folder as this one is not known"
		default:
			selected = append(selected, found(rules, KeySelected, r.step.File, r.step.Line, reachedAt(r.step,
				"this test run leaves tests out ("+by+"), and no run of all of them is reached from the same gate")))
		}
	}
	for _, s := range f.Steps {
		if mayUpdate(s) {
			golden = append(golden, found(rules, KeyGolden, s.File, s.Line, reachedAt(s, "a gate writes golden files again, so a change to them passes")))
		}
	}
	for _, j := range []struct {
		key   string
		runs  []testRun
		found []Finding
	}{{KeyCached, pushed, cached}, {KeySelected, pushed, selected}, {KeyGolden, all, golden}} {
		switch {
		case !rules.Has(j.key):
		case len(j.found) > 0:
			out = append(out, j.found...)
		case j.key == KeySelected && unpaired != "":
			rows = append(rows, Unjudged(j.key, unpaired))
		case len(LostFor(j.key, f.Lost)) > 0:
			rows = append(rows, Unjudged(j.key, lostWhy(LostFor(j.key, f.Lost))))
		case !slices.ContainsFunc(j.runs, func(r testRun) bool { return r.step.Counts }):
			rows = append(rows, Unjudged(j.key, NoTestRun))
		}
	}
	return sorted(out), rows
}

// LostFor are the steps not followed of the gates key reads: the push hook's for
// the scripts, all but the commit hooks' for the test runs, and all for golden
// files.
func LostFor(key string, lost []GateLost) []GateLost {
	return slices.DeleteFunc(slices.Clone(lost), func(l GateLost) bool {
		switch key {
		case KeyOwnScripts:
			return l.Hook != "pre-push" && !l.AnyHook
		case KeyCached, KeySelected:
			return commitHook(l.Hook) && !l.AnyHook
		}
		return false
	})
}

// lostWhy is the first step not followed, and how many more there are.
func lostWhy(lost []GateLost) string {
	why := lost[0].File + ": " + lost[0].Why
	if n := len(lost) - 1; n > 0 {
		why += " (and " + strconv.Itoa(n) + " more)"
	}
	return why
}

// NotJudgedSince is the finding of a rule the merge base judged and this tree
// does not, for why.
func NotJudgedSince(rules RepoRules, key, why string) Finding {
	return found(rules, key, "", 0, "the merge base judged this rule and it is not judged here: "+why)
}
