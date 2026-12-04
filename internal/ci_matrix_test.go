package internal

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// ciStep and ciJob are the parts of a job of .github/workflows/test.yml that decide what runs.
type ciStep struct {
	Name string            `json:"name"`
	ID   string            `json:"id"`
	If   string            `json:"if"`
	Env  map[string]string `json:"env"`
	Run  string            `json:"run"`
}

type ciJob struct {
	If       string   `json:"if"`
	Needs    []string `json:"needs"`
	Strategy struct {
		Matrix struct {
			OS string `json:"os"`
		} `json:"matrix"`
	} `json:"strategy"`
	Steps []ciStep `json:"steps"`
}

// testWorkflow is .github/workflows/test.yml's jobs.
type testWorkflow struct {
	Jobs map[string]ciJob `json:"jobs"`
}

func readTestWorkflow(t *testing.T) testWorkflow {
	t.Helper()
	var w testWorkflow
	workflowInto(t, ".github/workflows/test.yml", &w)
	for _, name := range []string{"test", "static", "landing", "verdict"} {
		if _, ok := w.Jobs[name]; !ok {
			t.Fatalf("test.yml has no %s job", name)
		}
	}
	return w
}

// workflowInto decodes the workflow at path into v. It reads the workflow
// through internal/ordered, as GitHub reads one (ParseTextKeys): ordered is the
// one package that imports the YAML library. The value then goes through its
// JSON into v's json fields.
func workflowInto(t *testing.T, path string, v any) {
	t.Helper()
	doc, err := ordered.ParseTextKeys([]byte(read(t, path)))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

// stepOf is the step of job named name.
func stepOf(t *testing.T, job ciJob, name string) ciStep {
	t.Helper()
	for _, s := range job.Steps {
		if s.Name == name {
			return s
		}
	}
	t.Fatalf("no step %q", name)
	return ciStep{}
}

// ciEvent is what a run's conditions read: the event, a pull request's head branch and its labels,
// and the leg a step runs on.
type ciEvent struct {
	name    string
	event   string
	headRef string
	labels  []string
}

// ciExpr evaluates a GitHub expression, with or without its ${{ }}, against e on the leg os, as
// GitHub does: && and || give one of their operands, && before ||, and false, ” and null are
// false. It reads the shapes the workflow uses and fails the test on any other, so a condition
// cannot grow a clause this test does not read. A step's own state reads as a run that has gone
// well so far: cancelled() is false and steps.*.outcome is success.
func ciExpr(t *testing.T, expr string, e ciEvent, os string) any {
	t.Helper()
	if in, ok := strings.CutPrefix(expr, "${{ "); ok {
		expr, ok = strings.CutSuffix(in, " }}")
		if !ok {
			t.Fatalf("an expression with no end: %q", expr)
		}
	}
	toks := regexp.MustCompile(`\s*('[^']*'|&&|\|\||==|!=|[!(),]|[A-Za-z_][A-Za-z0-9_.*-]*)`).FindAllStringSubmatch(expr, -1)
	var joined strings.Builder
	var list []string
	for _, m := range toks {
		joined.WriteString(m[0])
		list = append(list, m[1])
	}
	if strings.TrimSpace(joined.String()) != strings.TrimSpace(expr) {
		t.Fatalf("an expression this test cannot read: %q", expr)
	}
	p := &ciParser{t: t, toks: list, e: e, os: os}
	v := p.or()
	if p.i != len(list) {
		t.Fatalf("an expression with more after its end: %q", expr)
	}
	return v
}

type ciParser struct {
	t    *testing.T
	toks []string
	i    int
	e    ciEvent
	os   string
}

func truthy(v any) bool {
	switch v := v.(type) {
	case bool:
		return v
	case string:
		return v != ""
	case []string:
		return true
	}
	return false
}

func (p *ciParser) peek() string {
	if p.i < len(p.toks) {
		return p.toks[p.i]
	}
	return ""
}

func (p *ciParser) take(want string) {
	p.t.Helper()
	if p.peek() != want {
		p.t.Fatalf("expression: %q where %q was wanted", p.peek(), want)
	}
	p.i++
}

func (p *ciParser) or() any {
	v := p.and()
	for p.peek() == "||" {
		p.i++
		r := p.and()
		if !truthy(v) {
			v = r
		}
	}
	return v
}

func (p *ciParser) and() any {
	v := p.cmp()
	for p.peek() == "&&" {
		p.i++
		r := p.cmp()
		if truthy(v) {
			v = r
		}
	}
	return v
}

func (p *ciParser) cmp() any {
	v := p.unary()
	if op := p.peek(); op == "==" || op == "!=" {
		p.i++
		r := p.unary()
		a, ok := v.(string)
		b, ok2 := r.(string)
		if !ok || !ok2 {
			p.t.Fatalf("expression: %s between %v and %v, not two strings", op, v, r)
		}
		return (a == b) == (op == "==")
	}
	return v
}

func (p *ciParser) unary() any {
	if p.peek() == "!" {
		p.i++
		return !truthy(p.unary())
	}
	return p.primary()
}

func (p *ciParser) primary() any {
	p.t.Helper()
	tok := p.peek()
	p.i++
	switch {
	case tok == "(":
		v := p.or()
		p.take(")")
		return v
	case strings.HasPrefix(tok, "'"):
		return strings.Trim(tok, "'")
	case tok == "fromJSON":
		p.take("(")
		s, ok := p.or().(string)
		p.take(")")
		var v []string
		if !ok || json.Unmarshal([]byte(s), &v) != nil {
			p.t.Fatalf("fromJSON of %q, not a list of strings", s)
		}
		return v
	case tok == "startsWith" || tok == "contains":
		p.take("(")
		a := p.or()
		p.take(",")
		b, ok := p.or().(string)
		p.take(")")
		if !ok {
			p.t.Fatalf("%s with a second argument that is not a string", tok)
		}
		if list, isList := a.([]string); isList && tok == "contains" {
			return slices.Contains(list, b)
		}
		s, isString := a.(string)
		if !isString {
			p.t.Fatalf("%s over %v", tok, a)
		}
		if tok == "startsWith" {
			return strings.HasPrefix(s, b)
		}
		return strings.Contains(s, b)
	case tok == "cancelled":
		p.take("(")
		p.take(")")
		return false
	case tok == "github.event_name":
		return p.e.event
	case tok == "github.head_ref":
		if p.e.event != "pull_request" {
			return ""
		}
		return p.e.headRef
	case tok == "github.event.pull_request.labels.*.name":
		if p.e.event != "pull_request" {
			return []string{}
		}
		return slices.Clone(p.e.labels)
	case tok == "matrix.os":
		return p.os
	case regexp.MustCompile(`^steps\.[a-z-]+\.outcome$`).MatchString(tok):
		return "success"
	}
	p.t.Fatalf("expression: a term this test does not read: %q", tok)
	return nil
}

// The kinds of run test.yml tells apart.
func ciMain() ciEvent  { return ciEvent{"push to main", "push", "", nil} }
func ciTag() ciEvent   { return ciEvent{"tag", "push", "", nil} }
func ciDrain() ciEvent { return ciEvent{"drain pull request", "pull_request", "drain-3dec-3", nil} }
func ciLabelled() ciEvent {
	return ciEvent{"builder labelled full-matrix", "pull_request", "windows-forward", []string{"gate", "full-matrix"}}
}
func ciBuilder() ciEvent {
	return ciEvent{"builder", "pull_request", "195-link-journey", []string{"gate"}}
}
func ciInside() ciEvent {
	return ciEvent{"builder with drain- inside its name", "pull_request", "fix-drain-3dec-3", nil}
}

// TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds: a push to main, a tag and a builder's pull
// request labelled full-matrix get the four legs (FULL); a drain-* pull request gets the ubuntu leg
// and landing (DRAIN); any other pull request, a builder's, one with drain- inside its name and not
// at its start among them, gets the ubuntu leg and the static job, two ubuntu jobs. Landing runs on
// a FULL or DRAIN pull request, the static job on a builder's alone. The verdict's FULL and DRAIN
// are the matrix's and landing's, it waits on all three jobs, and it names the legs and jobs a
// kind leaves out. Planted failures: landing's condition with its drain- term taken out gives a
// drain head no landing; the static job's with its drain- term taken out runs it on a drain head
// beside landing. Risk: a drain or main that lands proved on less than it should, or a builder's
// pull request that holds hosted pools for legs its drain runs again, or that merges a red only
// landing would have caught.
func TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	all := []string{"ubuntu-latest", "windows-latest", "macos-latest", "macos-26-intel"}
	light := []string{"ubuntu-latest"}
	verdict := w.Jobs["verdict"]
	if len(verdict.Steps) != 1 {
		t.Fatalf("the verdict has %d steps, want 1", len(verdict.Steps))
	}
	vs := verdict.Steps[0]
	for _, need := range []string{"test", "static", "landing"} {
		if !slices.Contains(verdict.Needs, need) {
			t.Errorf("the verdict does not wait on %s", need)
		}
	}
	for _, s := range []string{`"$FULL" != true`, `"$DRAIN" = true`, "not run: builder branch", `kind="drain head"`, "not run: landing holds its members"} {
		if !strings.Contains(vs.Run, s) {
			t.Errorf("the verdict's script does not read %q", s)
		}
	}
	for _, tc := range []struct {
		e               ciEvent
		legs            []string
		landing, static bool
	}{
		{ciMain(), all, false, false},
		{ciTag(), all, false, false},
		{ciLabelled(), all, true, false},
		{ciDrain(), light, true, false},
		{ciBuilder(), light, false, true},
		{ciInside(), light, false, true},
	} {
		legs, ok := ciExpr(t, w.Jobs["test"].Strategy.Matrix.OS, tc.e, "").([]string)
		if !ok || !slices.Equal(legs, tc.legs) {
			t.Errorf("%s: legs %q, want %q", tc.e.name, legs, tc.legs)
		}
		if got := truthy(ciExpr(t, w.Jobs["landing"].If, tc.e, "")); got != tc.landing {
			t.Errorf("%s: landing %v, want %v", tc.e.name, got, tc.landing)
		}
		if got := truthy(ciExpr(t, w.Jobs["static"].If, tc.e, "")); got != tc.static {
			t.Errorf("%s: static %v, want %v", tc.e.name, got, tc.static)
		}
		if got := truthy(ciExpr(t, vs.Env["FULL"], tc.e, "")); got != slices.Equal(tc.legs, all) {
			t.Errorf("%s: the verdict's FULL is %v and the matrix's legs %q", tc.e.name, got, tc.legs)
		}
		if got := truthy(ciExpr(t, vs.Env["DRAIN"], tc.e, "")); got != (tc.e.name == ciDrain().name) {
			t.Errorf("%s: the verdict's DRAIN is %v", tc.e.name, got)
		}
	}
	plant := func(what, cond, cut string, e ciEvent, want bool) {
		planted := strings.Replace(cond, cut, "", 1)
		if planted == cond {
			t.Fatalf("%s: no %q to take out of %q", what, cut, cond)
		}
		if truthy(ciExpr(t, planted, e, "")) != want {
			t.Errorf("%s: with %q taken out, a %s is judged as before: the test reads nothing", what, cut, e.name)
		}
	}
	plant("landing", w.Jobs["landing"].If, " || startsWith(github.head_ref, 'drain-')", ciDrain(), false)
	plant("static", w.Jobs["static"].If, " && !startsWith(github.head_ref, 'drain-')", ciDrain(), true)
}

// ciMountProblems is what is wrong with the mount namespace's step, run, against go test's own
// step, plain: one go test a package, each in an unshare of its own, over the packages whose
// tests call trusttest.Bind, red when none is found and when any fails; and that go test takes
// go test's flags: -json, SHORT and -count=1 as go test has them, and no -race, which the race
// step alone runs.
func ciMountProblems(plain, run string) []string {
	var out []string
	var tests []string
	for l := range strings.SplitSeq(run, "\n") {
		if strings.Contains(l, "go test ") {
			tests = append(tests, strings.TrimSpace(l))
		}
	}
	if len(tests) != 1 {
		return append(out, fmt.Sprintf("the mount step runs go test %d times in its text, not once in its loop:\n%s", len(tests), run))
	}
	line := tests[0]
	for _, f := range []string{"-json", `${SHORT:+"$SHORT"}`, "-count=1", "-race"} {
		if strings.Contains(line, f+" ") != strings.Contains(plain, f+" ") {
			out = append(out, fmt.Sprintf("the mount step's go test and go test's own differ on %s:\n%s\n%s", f, line, plain))
		}
	}
	for _, w := range []struct{ text, why string }{
		{`git grep -l -F 'trusttest.Bind(' -- '*_test.go'`, "finds the packages by the tests that call trusttest.Bind"},
		{`for dir in "${pkgs[@]}"; do`, "runs each package by itself"},
		{"unshare --user --map-current-user --keep-caps --mount \\\n", "puts each package in a namespace of its own"},
		{`"./$dir" >> "$out" || status=1`, "runs one package a go test and marks one that fails"},
		{"if [ \"${#pkgs[@]}\" -eq 0 ]; then", "checks that some package is found"},
		{"  exit 1\n", "is red when none is found"},
		{`exit "$status"`, "is red when any package failed"},
	} {
		if !strings.Contains(run, w.text) {
			out = append(out, fmt.Sprintf("the mount step no longer %s (%q):\n%s", w.why, w.text, run))
		}
	}
	if strings.Contains(line, " -p ") {
		out = append(out, "the mount step's go test sets -p, which a package a namespace makes moot:\n"+line)
	}
	return out
}

// TestTheTestJobRunsEveryPackageWithoutRaceAndTheRaceListOnUbuntu: every leg runs go test over
// every package without -race, shuffled and never from the cache; the ubuntu leg alone then runs
// go test -race over the packages gragas-dev race-packages names, on every run but a builder's
// pull request, whose drain runs it, and the counts judge both runs and require the race run
// wherever it is due.
// A pull request's runs, a builder's and a drain's, pass -short; main's push and a tag do not.
// The static job runs the members gragas-dev static-members names through landing members.
// Planted failures: the race step's condition with its leg term taken out runs -race on Windows,
// and with its drain- term taken out leaves a drain head's ubuntu leg unraced;
// SHORT as a bare '-short' passes it on main; the mount step's loop with -race, without SHORT,
// over the packages in one namespace, or not red when none is found or one fails, is judged
// unsound. Risk: -race doubling every leg again, a leg that
// proves nothing under -race, or main's baseline run on the reduced forms.
func TestTheTestJobRunsEveryPackageWithoutRaceAndTheRaceListOnUbuntu(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	job := w.Jobs["test"]
	plain, race, counts := stepOf(t, job, "go test"), stepOf(t, job, "go test -race"), stepOf(t, job, "test counts")
	// The mount namespace's rerun stands in for go test's skips, so each package's run in it runs
	// as go test does.
	mounts := stepOf(t, job, "go test in a mount namespace")
	if mounts.Env["SHORT"] != plain.Env["SHORT"] {
		t.Errorf("the mount namespace's SHORT is %q, go test's %q", mounts.Env["SHORT"], plain.Env["SHORT"])
	}
	for _, p := range ciMountProblems(plain.Run, mounts.Run) {
		t.Error(p)
	}
	loop := `go test -json ${SHORT:+"$SHORT"} -count=1 -timeout 10m -run 'DiskIs' "./$dir"`
	for _, c := range []struct{ what, from, to string }{
		{"-race in the loop", loop, strings.Replace(loop, "-count=1", "-race -count=1", 1)},
		{"no SHORT in the loop", loop, strings.Replace(loop, ` ${SHORT:+"$SHORT"}`, "", 1)},
		{"the packages in one namespace", `"./$dir"`, `-p 1 "${pkgs[@]}"`},
		{"no red when none is found", "  exit 1\n", "  :\n"},
		{"no red when one fails", ` || status=1`, ""},
	} {
		planted := strings.Replace(mounts.Run, c.from, c.to, 1)
		if planted == mounts.Run {
			t.Fatalf("plant %s: no %q in the mount step", c.what, c.from)
		}
		if len(ciMountProblems(plain.Run, planted)) == 0 {
			t.Errorf("plant %s: the mount step is judged sound", c.what)
		}
	}
	for _, s := range []string{"go test -json ", `${SHORT:+"$SHORT"}`, "-shuffle=on -count=1", " ./... "} {
		if !strings.Contains(plain.Run, s) {
			t.Errorf("go test does not run %q:\n%s", s, plain.Run)
		}
	}
	if strings.Contains(plain.Run, "-race") || strings.Contains(plain.Run, "$race") {
		t.Errorf("go test on every leg runs -race:\n%s", plain.Run)
	}
	for _, s := range []string{"go run ./cmd/gragas-dev race-packages", "go test -json -race ", `${SHORT:+"$SHORT"}`, "-shuffle=on -count=1", `"${pkgs[@]}"`, "go-test-race.json"} {
		if !strings.Contains(race.Run, s) {
			t.Errorf("go test -race does not run %q:\n%s", s, race.Run)
		}
	}
	for _, s := range []string{"go-test-race.json", "$RACE_OUTCOME"} {
		if !strings.Contains(counts.Run, s) {
			t.Errorf("the counts do not read %q", s)
		}
	}
	if counts.Env["RACE_OUTCOME"] != "${{ steps.race.outcome }}" || race.ID != "race" {
		t.Errorf("the counts' RACE_OUTCOME is %q and the race step's id %q", counts.Env["RACE_OUTCOME"], race.ID)
	}
	for _, os := range []string{"ubuntu-latest", "windows-latest", "macos-latest", "macos-26-intel"} {
		if got := truthy(ciExpr(t, race.If, ciMain(), os)); got != (os == "ubuntu-latest") {
			t.Errorf("the race step on %s: %v", os, got)
		}
	}
	for _, tc := range []struct {
		e    ciEvent
		race bool
	}{{ciMain(), true}, {ciTag(), true}, {ciDrain(), true}, {ciLabelled(), true}, {ciBuilder(), false}, {ciInside(), false}} {
		if got := truthy(ciExpr(t, race.If, tc.e, "ubuntu-latest")); got != tc.race {
			t.Errorf("%s: the race step on ubuntu %v, want %v", tc.e.name, got, tc.race)
		}
		if got := truthy(ciExpr(t, counts.Env["RACE"], tc.e, "ubuntu-latest")); got != tc.race {
			t.Errorf("%s: the counts' RACE is %v, want %v", tc.e.name, got, tc.race)
		}
	}
	if truthy(ciExpr(t, strings.Replace(race.If, " || startsWith(github.head_ref, 'drain-')", "", 1), ciDrain(), "ubuntu-latest")) {
		t.Errorf("with its drain- term taken out, the race step still runs on a drain head: the test reads nothing")
	}
	if !strings.Contains(counts.Run, `"$RACE" != true`) {
		t.Errorf("the counts do not tell a run with no race run due from one whose race run is missing")
	}
	for _, tc := range []struct {
		e     ciEvent
		short string
	}{{ciMain(), ""}, {ciTag(), ""}, {ciDrain(), "-short"}, {ciLabelled(), "-short"}, {ciBuilder(), "-short"}} {
		for _, s := range []ciStep{plain, race} {
			if got := ciExpr(t, s.Env["SHORT"], tc.e, "ubuntu-latest"); got != tc.short {
				t.Errorf("%s: %s's SHORT is %q, want %q", tc.e.name, s.Name, got, tc.short)
			}
		}
	}
	if truthy(ciExpr(t, strings.Replace(race.If, "matrix.os == 'ubuntu-latest' && ", "", 1), ciMain(), "windows-latest")) != true {
		t.Errorf("with its leg term taken out, the race step still stays off Windows: the test reads nothing")
	}
	if planted := strings.Replace(plain.Env["SHORT"], "github.event_name == 'pull_request' && ", "", 1); ciExpr(t, planted, ciMain(), "") != "-short" {
		t.Errorf("with its event term taken out, SHORT still gives main no -short: the test reads nothing")
	}
	pick, members := stepOf(t, w.Jobs["static"], "pick the members").Run, stepOf(t, w.Jobs["static"], "members").Run
	if !strings.Contains(pick, "go run ./cmd/gragas-dev static-members") {
		t.Errorf("the static job does not pick its members with gragas-dev static-members:\n%s", pick)
	}
	if !strings.Contains(members, `go run ./cmd/gragas-dev landing members "${members[@]}"`) {
		t.Errorf("the static job does not run its members through landing members:\n%s", members)
	}
	ciStaticBrowsers(t, w)
}

// ciStaticBrowsers: a static job that runs explorer-test, which starts the pinned browsers,
// installs their system libraries first, as landing does, and one that does not, does not.
// Planted failure: a pick step that looks for another name never installs them for explorer-test.
func ciStaticBrowsers(t *testing.T, w testWorkflow) {
	t.Helper()
	static := w.Jobs["static"]
	deps := stepOf(t, static, "browser system libraries")
	if want := stepOf(t, w.Jobs["landing"], "browser system libraries").Run; deps.Run != want {
		t.Errorf("the static job's browser libraries are %q, landing's %q", deps.Run, want)
	}
	if deps.If != "steps.pick.outputs.explorer == 'true'" {
		t.Errorf("the static job's browser libraries run on %q, not on the pick step's explorer", deps.If)
	}
	at := func(name string) int {
		return slices.IndexFunc(static.Steps, func(s ciStep) bool { return s.Name == name })
	}
	if at("pick the members") >= at("browser system libraries") || at("browser system libraries") >= at("members") {
		t.Errorf("the static job does not pick, then install the browser libraries, then run the members")
	}
	pick := stepOf(t, static, "pick the members")
	if pick.ID != "pick" {
		t.Errorf("the pick step's id is %q, not the pick the browser libraries read", pick.ID)
	}
	taskfile := read(t, "Taskfile.yml")
	for _, p := range ciPickProblems(pick.Run, taskfile) {
		t.Error(p)
	}
	planted := strings.Replace(pick.Run, "'^explorer-test:'", "'^explorer-tests:'", 1)
	if planted == pick.Run {
		t.Fatalf("plant: the pick step looks for no '^explorer-test:'")
	}
	if len(ciPickProblems(planted, taskfile)) == 0 {
		t.Errorf("plant: a pick step that looks for another name is judged sound")
	}
}

// ciPickProblems is what is wrong with the static job's pick step, run: it keeps the members
// static-members names in one file, and says explorer=true when explorer-test, a task of the
// Taskfile, is among them and explorer=false when it is not.
func ciPickProblems(run, taskfile string) []string {
	var out []string
	for _, s := range []string{
		`go run ./cmd/gragas-dev static-members > "$RUNNER_TEMP/static-members"`,
		`echo "explorer=true" >> "$GITHUB_OUTPUT"`,
		"else\n",
		`echo "explorer=false" >> "$GITHUB_OUTPUT"`,
	} {
		if !strings.Contains(run, s) {
			out = append(out, fmt.Sprintf("the pick step does not run %q:\n%s", s, run))
		}
	}
	m := regexp.MustCompile(`grep -q '\^([a-z-]+):' "\$RUNNER_TEMP/static-members"; then`).FindStringSubmatch(run)
	switch {
	case m == nil:
		out = append(out, "the pick step does not look for one member in the members it kept:\n"+run)
	case m[1] != "explorer-test":
		out = append(out, fmt.Sprintf("the pick step looks for %q, not explorer-test, the member that starts the browsers", m[1]))
	case !strings.Contains(taskfile, "\n  explorer-test:\n"):
		out = append(out, "explorer-test is no task of Taskfile.yml")
	}
	return out
}

// concurrencyOf is the concurrency block of the workflow at path.
func concurrencyOf(t *testing.T, path string) (group, cancel string) {
	t.Helper()
	var w struct {
		Concurrency struct {
			Group  string `json:"group"`
			Cancel string `json:"cancel-in-progress"`
		} `json:"concurrency"`
	}
	workflowInto(t, path, &w)
	return w.Concurrency.Group, w.Concurrency.Cancel
}

// cancelOf evaluates cancel, one GitHub expression of terms joined by &&, each an event test or a
// negated head-branch prefix, against e. A term of another shape fails the test, so the condition
// cannot grow a clause this test does not read.
func cancelOf(t *testing.T, cancel string, e ciEvent) bool {
	t.Helper()
	cond, ok := strings.CutPrefix(cancel, "${{ ")
	cond, ok2 := strings.CutSuffix(cond, " }}")
	if !ok || !ok2 || cond == "" {
		t.Fatalf("cancel-in-progress is not one expression: %q", cancel)
	}
	isEvent := regexp.MustCompile(`^github\.event_name == '([^']+)'$`)
	notHead := regexp.MustCompile(`^!startsWith\(github\.head_ref, '([^']+)'\)$`)
	on := true
	for term := range strings.SplitSeq(cond, " && ") {
		switch term = strings.TrimSpace(term); {
		case isEvent.MatchString(term):
			on = on && e.event == isEvent.FindStringSubmatch(term)[1]
		case notHead.MatchString(term):
			on = on && !strings.HasPrefix(e.headRef, notHead.FindStringSubmatch(term)[1])
		default:
			t.Fatalf("cancel-in-progress has a term this test does not read: %q", term)
		}
	}
	return on
}

// TestOnlyABuildersPullRequestCancelsItsSupersededRun: in test.yml and public-text.yml, a newer
// push to a builder's pull request cancels the run it supersedes, and a drain-* head, a push to
// main and a tag never cancel. public-text.yml has a group, one to a ref. Planted failure: the
// condition with its drain- term taken out, test.yml's before this test, cancels a drain head's
// run, and the test says so. Risk: a drain's proof cancelled by its own next push, main's baseline
// cut short, or stale public-text runs that hold the runner pool.
func TestOnlyABuildersPullRequestCancelsItsSupersededRun(t *testing.T) {
	t.Parallel()
	drain := ciEvent{"drain pull request", "pull_request", "drain-3dec-3", nil}
	for _, path := range []string{".github/workflows/test.yml", ".github/workflows/public-text.yml"} {
		group, cancel := concurrencyOf(t, path)
		if group == "" {
			t.Errorf("%s has no concurrency group", path)
		}
		for _, tc := range []struct {
			e      ciEvent
			cancel bool
		}{
			{ciEvent{"push to main", "push", "", nil}, false},
			{ciEvent{"tag", "push", "", nil}, false},
			{drain, false},
			{ciEvent{"builder", "pull_request", "195-link-journey", []string{"gate"}}, true},
			{ciEvent{"builder with drain- inside its name", "pull_request", "fix-drain-3dec-3", nil}, true},
		} {
			if got := cancelOf(t, cancel, tc.e); got != tc.cancel {
				t.Errorf("%s: %s cancels %v, want %v", path, tc.e.name, got, tc.cancel)
			}
		}
		planted := strings.Replace(cancel, " && !startsWith(github.head_ref, 'drain-')", "", 1)
		if planted == cancel {
			t.Fatalf("%s: cancel-in-progress has no drain- term to plant its absence: %q", path, cancel)
		}
		if !cancelOf(t, planted, drain) {
			t.Errorf("%s: with the drain- term taken out, a drain head is still not cancelled: the test reads nothing", path)
		}
	}
	if group, _ := concurrencyOf(t, ".github/workflows/public-text.yml"); group != "public-text-${{ github.ref }}" {
		t.Errorf("public-text.yml's group is %q, want one to a ref", group)
	}
}

// timesStep is a step of the test job with what the slowest-tests steps are judged on.
type timesStep struct {
	Name string         `json:"name"`
	If   string         `json:"if"`
	Uses string         `json:"uses"`
	With map[string]any `json:"with"`
	Run  string         `json:"run"`
}

// testTimesProblems is a line for each way the test job's steps fail to print the leg's slowest
// tests and keep its events: after the counts, whatever the tests ended (only not when they were
// skipped or the run cancelled), gragas-dev test-times over the plain run and the mount
// namespace's into the job summary, and never the race run's times, which are -race's; then the
// events uploaded as the leg's own artifact.
func testTimesProblems(steps []timesStep) []string {
	var out []string
	at := func(name string) (int, timesStep) {
		for i, s := range steps {
			if s.Name == name {
				return i, s
			}
		}
		out = append(out, "no step "+name)
		return -1, timesStep{}
	}
	counts, _ := at("test counts")
	slow, times := at("slowest tests")
	keep, upload := at("keep the test events")
	if counts < 0 || slow < 0 || keep < 0 {
		return out
	}
	if slow <= counts || keep <= counts {
		out = append(out, "the slowest tests and the upload do not come after the counts")
	}
	const due = "${{ !cancelled() && steps.test.outcome != 'skipped' }}"
	for _, s := range []timesStep{times, upload} {
		if s.If != due {
			out = append(out, fmt.Sprintf("%s runs if %q, want %q", s.Name, s.If, due))
		}
	}
	for _, s := range []string{"go run ./cmd/gragas-dev test-times --summary \"$RUNNER_TEMP/test-times.md\"", "cat \"$RUNNER_TEMP/test-times.md\" >> \"$GITHUB_STEP_SUMMARY\"", "$RUNNER_TEMP/go-test.json", "$RUNNER_TEMP/go-test-mounts.json"} {
		if !strings.Contains(times.Run, s) {
			out = append(out, fmt.Sprintf("the slowest tests do not run %q", s))
		}
	}
	if strings.Contains(times.Run, "race") {
		out = append(out, "the slowest tests read the race run's times")
	}
	if !strings.HasPrefix(upload.Uses, "actions/upload-artifact@") {
		out = append(out, "the events are kept by "+upload.Uses+", not actions/upload-artifact")
	}
	for k, v := range map[string]any{"name": "go-test-${{ matrix.os }}", "path": "${{ runner.temp }}/go-test*.json", "if-no-files-found": "error"} {
		if upload.With[k] != v {
			out = append(out, fmt.Sprintf("the upload's %s is %v, want %v", k, upload.With[k], v))
		}
	}
	return out
}

// TestEachTestLegPrintsItsSlowestTestsAndKeepsItsEvents holds testTimesProblems over test.yml's test
// job. Planted failures: the step fed the race run's events, its summary taken out, its condition
// left to the default (so a red test run prints nothing), and the artifact named the same on every
// leg, so the legs' uploads collide. Risk: a drain whose summary shows no slow test, or a red leg
// whose times are lost with it.
func TestEachTestLegPrintsItsSlowestTestsAndKeepsItsEvents(t *testing.T) {
	t.Parallel()
	var w struct {
		Jobs map[string]struct {
			Steps []timesStep `json:"steps"`
		} `json:"jobs"`
	}
	workflowInto(t, ".github/workflows/test.yml", &w)
	steps := w.Jobs["test"].Steps
	for _, p := range testTimesProblems(steps) {
		t.Error(p)
	}
	for _, c := range []struct {
		what  string
		plant func(s *timesStep)
	}{
		{"the race run's events", func(s *timesStep) {
			if s.Name == "slowest tests" {
				s.Run = strings.ReplaceAll(s.Run, "go-test-mounts.json", "go-test-race.json")
			}
		}},
		{"no summary", func(s *timesStep) {
			if s.Name == "slowest tests" {
				s.Run = strings.Replace(s.Run, `cat "$RUNNER_TEMP/test-times.md" >> "$GITHUB_STEP_SUMMARY"`, "", 1)
			}
		}},
		{"the default condition", func(s *timesStep) {
			if s.Name == "slowest tests" {
				s.If = ""
			}
		}},
		{"one name on every leg", func(s *timesStep) {
			if s.Name == "keep the test events" {
				s.With = map[string]any{"name": "go-test", "path": s.With["path"], "if-no-files-found": "error"}
			}
		}},
	} {
		planted := slices.Clone(steps)
		for i := range planted {
			c.plant(&planted[i])
		}
		if len(testTimesProblems(planted)) == 0 {
			t.Errorf("plant %s: the steps are judged sound", c.what)
		}
	}
}
