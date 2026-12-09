package internal

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/ordered"
)

// ciStep and ciJob are the parts of a job of .github/workflows/test.yml that decide what runs.
type ciStep struct {
	Name string  `json:"name"`
	ID   string  `json:"id"`
	If   string  `json:"if"`
	Env  ciTexts `json:"env"`
	Run  string  `json:"run"`
	Uses string  `json:"uses"`
	With ciTexts `json:"with"`
}

type ciJob struct {
	If       string   `json:"if"`
	Needs    []string `json:"needs"`
	RunsOn   string   `json:"runs-on"`
	Strategy struct {
		Matrix struct {
			OS      ciList              `json:"os"`
			Shard   ciList              `json:"shard"`
			Group   ciList              `json:"group"`
			Exclude []map[string]string `json:"exclude"`
		} `json:"matrix"`
	} `json:"strategy"`
	Steps []ciStep `json:"steps"`
}

// ciList is a matrix axis that is a list of names, or a fromJSON expression that the run's event
// decides, as the test job's shard axis and the static job's group axis are: a builder's pull
// request that is not labelled merge-ready gets the one name all, every other run its jobs.
type ciList struct {
	Expr  string
	Items []string
}

func (l *ciList) UnmarshalJSON(b []byte) error {
	if err := json.Unmarshal(b, &l.Items); err == nil {
		return nil
	}
	return json.Unmarshal(b, &l.Expr)
}

// of is the axis's names for a run of kind e.
func (l ciList) of(t *testing.T, e ciEvent) []string {
	t.Helper()
	if l.Expr == "" {
		return l.Items
	}
	names, ok := ciExpr(t, l.Expr, e, "").([]string)
	if !ok {
		t.Fatalf("the axis %q is not a list of names", l.Expr)
	}
	return names
}

// every is each name the axis gives any kind of run, a push to main's first and a builder's after.
func (l ciList) every(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, e := range []ciEvent{ciMain(), ciBuilder(), ciReady()} {
		for _, name := range l.of(t, e) {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out
}

// testWorkflow is .github/workflows/test.yml's jobs.
type testWorkflow struct {
	Jobs map[string]ciJob `json:"jobs"`
}

func readTestWorkflow(t *testing.T) testWorkflow {
	t.Helper()
	var w testWorkflow
	workflowInto(t, ".github/workflows/test.yml", &w)
	for _, name := range []string{"test", "cache", "static", "landing", "verdict"} {
		if _, ok := w.Jobs[name]; !ok {
			t.Fatalf("test.yml has no %s job", name)
		}
	}
	return w
}

// ciTexts is a step's env or with: each value as its text, as GitHub hands
// it to the step, so fetch-depth: 0 is "0" and cache: false is "false". A
// value that is neither text nor a number, a boolean or null fails the
// decode.
type ciTexts map[string]string

func (c *ciTexts) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*c = make(ciTexts, len(raw))
	for k, v := range raw {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			(*c)[k] = s
			continue
		}
		var scalar any
		if err := json.Unmarshal(v, &scalar); err != nil {
			return err
		}
		switch scalar.(type) {
		case float64, bool:
			(*c)[k] = string(v)
		case nil:
			(*c)[k] = ""
		default:
			return fmt.Errorf("%s: %s is not a scalar", k, v)
		}
	}
	return nil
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
// whether decide found the tree proved, and the leg a step runs on.
type ciEvent struct {
	name    string
	event   string
	headRef string
	labels  []string
	ref     string // github.ref: refs/heads/<branch> on a push, refs/pull/<n>/merge on a pull request
	title   string // the pull request's title; a push has none
	proved  bool
}

// ciExpr evaluates a GitHub expression, with or without its ${{ }}, against e on the leg os, as
// GitHub does: && and || give one of their operands, && before ||, and false, ” and null are
// false. It reads the shapes the workflow uses and fails the test on any other, so a condition
// cannot grow a clause this test does not read. A step's own state reads as a run that has gone
// well so far: cancelled() is false, steps.*.outcome is success and a step's output is empty, as a
// cache that missed leaves it.
func ciExpr(t *testing.T, expr string, e ciEvent, os string) any {
	t.Helper()
	return ciShardExprIn(t, expr, e, os, "base", nil)
}

// ciExprIn is ciExpr inside a composite action, its inputs given.
func ciExprIn(t *testing.T, expr string, e ciEvent, os string, inputs map[string]string) any {
	t.Helper()
	return ciShardExprIn(t, expr, e, os, "base", inputs)
}

// ciShardExpr is ciExpr on the job of the leg os's shard, the matrix's other axis. An empty expression is a job
// or step with no if:, which GitHub runs as success(): true here, since every check reads a run whose steps pass,
// so a condition deleted reads as "runs everywhere" and the check names it, not the parser.
func ciShardExpr(t *testing.T, expr string, e ciEvent, os, shard string) any {
	t.Helper()
	return ciShardExprIn(t, expr, e, os, shard, nil)
}

// ciShardExprIn is ciExpr on the leg os's shard, inside a composite action when inputs are given.
func ciShardExprIn(t *testing.T, expr string, e ciEvent, os, shard string, inputs map[string]string) any {
	t.Helper()
	if strings.TrimSpace(expr) == "" {
		return true
	}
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
	p := &ciParser{t: t, toks: list, e: e, os: os, shard: shard, inputs: inputs}
	v := p.or()
	if p.i != len(list) {
		t.Fatalf("an expression with more after its end: %q", expr)
	}
	return v
}

type ciParser struct {
	t      *testing.T
	toks   []string
	i      int
	e      ciEvent
	os     string
	shard  string
	inputs map[string]string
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
	}
	return p.term(tok)
}

// term is the value of a context term: the event's, the leg's, decide's output, an input or a step's state.
func (p *ciParser) term(tok string) any {
	p.t.Helper()
	switch {
	case tok == "github.event_name":
		return p.e.event
	case tok == "github.head_ref":
		if p.e.event != "pull_request" {
			return ""
		}
		return p.e.headRef
	case tok == "github.ref":
		return p.e.ref
	case tok == "github.event.pull_request.title":
		if p.e.event != "pull_request" {
			return ""
		}
		return p.e.title
	case tok == "github.event.pull_request.labels.*.name":
		if p.e.event != "pull_request" {
			return []string{}
		}
		return slices.Clone(p.e.labels)
	case tok == "matrix.os":
		return p.os
	case tok == "matrix.shard":
		return p.shard
	case tok == "needs.decide.outputs.proved":
		// decide asks on a push alone, and says true or false; off a push its output is empty.
		switch {
		case p.e.event != "push":
			return ""
		case p.e.proved:
			return "true"
		}
		return "false"
	case strings.HasPrefix(tok, "inputs."):
		v, ok := p.inputs[strings.TrimPrefix(tok, "inputs.")]
		if !ok {
			p.t.Fatalf("expression: %s, an input this test was not given", tok)
		}
		return v
	case tok == "runner.os":
		return map[string]string{"ubuntu-latest": "Linux", "windows-latest": "Windows", "macos-latest": "macOS"}[p.os]
	case regexp.MustCompile(`^steps\.[a-z-]+\.outputs\.[a-z-]+$`).MatchString(tok):
		return ""
	case regexp.MustCompile(`^steps\.[a-z-]+\.outcome$`).MatchString(tok):
		return "success"
	}
	p.t.Fatalf("expression: a term this test does not read: %q", tok)
	return nil
}

// The kinds of run test.yml tells apart.
func ciMain() ciEvent { return ciEvent{"push to main", "push", "", nil, "refs/heads/main", "", false} }
func ciDrain() ciEvent {
	return ciEvent{"drain pull request", "pull_request", "drain-3dec-3", nil, "refs/pull/150/merge", "drain 3 Dec 3", false}
}
func ciLabelled() ciEvent {
	return ciEvent{"builder labelled full-matrix", "pull_request", "windows-forward", []string{"gate", "full-matrix"}, "refs/pull/151/merge", "host: forward slashes on Windows", false}
}

// ciProvedMain is a push to main whose tree decide found a drain's green run proved.
func ciProvedMain() ciEvent {
	return ciEvent{"push to main of a tree a drain proved", "push", "", nil, "refs/heads/main", "", true}
}
func ciBuilder() ciEvent {
	return ciEvent{"builder", "pull_request", "195-link-journey", []string{"gate"}, "refs/pull/152/merge", "journeys: the link journey", false}
}

// ciReady is a builder's pull request labelled merge-ready: its head has a verdict, so its run is
// the seven ubuntu jobs and the static job's five, and not the one job each of any other builder's.
func ciReady() ciEvent {
	return ciEvent{"builder labelled merge-ready", "pull_request", "195-link-journey", []string{"gate", "merge-ready"}, "refs/pull/155/merge", "journeys: the link journey", false}
}
func ciInside() ciEvent {
	return ciEvent{"builder with drain- inside its name", "pull_request", "fix-drain-3dec-3", nil, "refs/pull/153/merge", "fix the drain's merge", false}
}

// ciRedPush is a red run: a push to a red/** branch, the ubuntu leg alone.
func ciRedPush() ciEvent {
	return ciEvent{"push to a red branch", "push", "", nil, "refs/heads/red/golden-update", "", false}
}

// ciRedTitled and ciRedDrain are pull requests titled "red:", a builder's and a drain's. A title can
// be edited after the run, so neither is a red run: each runs as its kind does.
func ciRedTitled() ciEvent {
	return ciEvent{"builder titled red:", "pull_request", "red/ci-measure", []string{"gate"}, "refs/pull/178/merge", "red: do not merge", false}
}
func ciRedDrain() ciEvent {
	return ciEvent{"drain titled red:", "pull_request", "drain-3dec-4", nil, "refs/pull/154/merge", "red: drain 3 Dec 4", false}
}

// TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds: a push to main and a builder's pull
// request labelled full-matrix get the four legs (FULL) in the matrix, which the test job's own
// condition never runs on a tree a drain proved (TestAPushOfATreeADrainProvedRunsNoTestLeg);
// a drain-* pull request gets the ubuntu leg
// and landing (DRAIN); any other pull request, a builder's, one with drain- inside its name and not
// at its start among them, gets the ubuntu leg and the static job, two ubuntu jobs. Landing runs on
// a FULL or DRAIN pull request, the static job on a builder's alone. A red run, a push to red/**,
// is the ubuntu leg alone: no static job, landing or race run; a pull request titled "red:", a
// builder's or a drain's, runs as its kind does, since its title can change after the run. The
// verdict's FULL, DRAIN and RED are the matrix's, landing's and the red condition, it waits on all
// three jobs, and it names the legs and jobs a kind leaves out. Planted failures: landing's
// condition with its drain- term taken out gives a drain head no landing; the static job's with its
// drain- term taken out runs it on a drain head beside landing; the verdict's RED read from the pull
// request's head in place of the push's ref misses a red branch's push; the matrix without its red term gives a red push every leg; a
// title term added to RED, the static job, landing or FULL trims a pull request titled "red:".
// Risk: a title, edited after the run, that leaves a head green with no landing or static run. Risk: a drain or main that lands proved on less than it should, or a builder's
// pull request that holds hosted pools for legs its drain runs again, or that merges a red only
// landing would have caught.
func TestTheTestWorkflowRunsTheJobsEachKindOfRunNeeds(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	// Linux alone, for every kind of run: the matrix's os axis is one name, and the full
	// kinds differ from a builder's by their shards, not their systems.
	light := []string{"ubuntu-latest"}
	all := light
	verdict := w.Jobs["verdict"]
	// The verdict's first step judges the run; the two after it record the tree a drain's green run
	// proved, under DRAIN alone.
	if len(verdict.Steps) != 3 {
		t.Fatalf("the verdict has %d steps, want 3", len(verdict.Steps))
	}
	vs := verdict.Steps[0]
	for _, need := range []string{"decide", "test", "static", "landing"} {
		if !slices.Contains(verdict.Needs, need) {
			t.Errorf("the verdict does not wait on %s", need)
		}
	}
	for _, s := range []string{`"$FULL" != true`, `"$DRAIN" = true`, "not run: builder branch", `kind="drain head"`, "not run: landing holds its members",
		`"$PROVED" = true`, "not run: tree proved by run",
		`"$RED" = true`, "not run: red branch", `kind="red branch"`,
		`[[ $name == "test (ubuntu-latest, "* ]] && [ -n "$runner" ]`} {
		if !strings.Contains(vs.Run, s) {
			t.Errorf("the verdict's script does not read %q", s)
		}
	}
	for i, s := range verdict.Steps[1:] {
		if s.If != vs.Env["DRAIN"] {
			t.Errorf("the verdict's record step %d's condition is\n%s\nwant DRAIN's\n%s", i+1, s.If, vs.Env["DRAIN"])
		}
	}
	full := map[string]bool{ciMain().name: true, ciProvedMain().name: true, ciLabelled().name: true}
	for _, tc := range []struct {
		e               ciEvent
		legs            []string
		landing, static bool
		one             bool // a builder's pull request not labelled merge-ready: one test job and one static job
	}{
		{ciMain(), all, false, false, false},
		{ciProvedMain(), all, false, false, false},
		{ciLabelled(), all, true, false, false},
		{ciDrain(), light, true, false, false},
		{ciBuilder(), light, false, true, true},
		{ciReady(), light, false, true, false},
		{ciInside(), light, false, true, true},
		{ciRedPush(), light, false, false, false},
		{ciRedTitled(), light, false, true, true},
		{ciRedDrain(), light, true, false, false},
	} {
		ciAxesOf(t, w, tc.e, tc.one)
		legs := w.Jobs["test"].Strategy.Matrix.OS.of(t, tc.e)
		if !slices.Equal(legs, tc.legs) {
			t.Errorf("%s: legs %q, want %q", tc.e.name, legs, tc.legs)
		}
		if got := truthy(ciExpr(t, w.Jobs["landing"].If, tc.e, "")); got != tc.landing {
			t.Errorf("%s: landing %v, want %v", tc.e.name, got, tc.landing)
		}
		if got := truthy(ciExpr(t, w.Jobs["static"].If, tc.e, "")); got != tc.static {
			t.Errorf("%s: static %v, want %v", tc.e.name, got, tc.static)
		}
		if got := truthy(ciExpr(t, vs.Env["FULL"], tc.e, "")); got != full[tc.e.name] {
			t.Errorf("%s: the verdict's FULL is %v, want %v", tc.e.name, got, full[tc.e.name])
		}
		if got := truthy(ciExpr(t, vs.Env["DRAIN"], tc.e, "")); got != strings.HasPrefix(tc.e.headRef, "drain-") {
			t.Errorf("%s: the verdict's DRAIN is %v", tc.e.name, got)
		}
		if got, red := truthy(ciExpr(t, vs.Env["RED"], tc.e, "")), tc.e.name == ciRedPush().name; got != red {
			t.Errorf("%s: the verdict's RED is %v, want %v", tc.e.name, got, red)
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
	ciAxisPlants(t, w)
	plant("landing", w.Jobs["landing"].If, " || startsWith(github.head_ref, 'drain-')", ciDrain(), false)
	plant("static", w.Jobs["static"].If, " && !startsWith(github.head_ref, 'drain-')", ciDrain(), true)
	// A title term added anywhere would let a pull request's title, editable after its run, trim it.
	titled := " || startsWith(github.event.pull_request.title, 'red:')"
	for what, c := range map[string]struct {
		cond string
		e    ciEvent
	}{
		"the verdict's RED":  {strings.Replace(vs.Env["RED"], ciRed, ciRed+titled, 1), ciRedTitled()},
		"the static job's":   {strings.Replace(w.Jobs["static"].If, " }}", " && !startsWith(github.event.pull_request.title, 'red:') }}", 1), ciRedTitled()},
		"landing's":          {strings.Replace(w.Jobs["landing"].If, " }}", " && !startsWith(github.event.pull_request.title, 'red:') }}", 1), ciRedDrain()},
		"the verdict's FULL": {strings.Replace(vs.Env["FULL"], " && !"+ciRed, " && !("+ciRed+titled+")", 1), ciLabelled()},
	} {
		want := map[string]bool{"the verdict's RED": true, "the verdict's FULL": false}[what]
		if c.e.name == ciLabelled().name {
			c.e.title = "red: do not merge"
		}
		if truthy(ciExpr(t, c.cond, c.e, "")) != want {
			t.Errorf("plant %s with a title term: a %s is judged as before, so the test reads nothing", what, c.e.name)
		}
	}
	// RED that reads the pull request's head in place of the push's ref misses a red branch's push.
	if headRED := strings.Replace(vs.Env["RED"], ciRed, "startsWith(github.head_ref, 'red/')", 1); headRED == vs.Env["RED"] {
		t.Fatalf("the verdict's RED: no %q to replace in %q", ciRed, vs.Env["RED"])
	} else if truthy(ciExpr(t, headRED, ciRedPush(), "")) {
		t.Errorf("the verdict's RED read from the pull request's head still judges a red branch's push red: the test reads nothing")
	}
	if len(all) != 1 {
		t.Errorf("the full kinds run %q", all)
	}
}

// TestTheTestWorkflowRunsLinuxAlone holds that the test job's os axis is ubuntu-latest and no
// other name, the matrix excludes nothing, no step or job of the workflow names a system's hosted
// runner other than Linux's in runs-on, and the verdict is red on a test leg of any other system.
// A planted Windows or macOS name in the axis, or an exclude list, is read as red.
// Risk: a pull request or a push to main that holds a Windows or macOS pool again, which the
// nightly's os job and a tag's install job already cover.
func TestTheTestWorkflowRunsLinuxAlone(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	want := []string{"ubuntu-latest"}
	for _, e := range []ciEvent{ciMain(), ciProvedMain(), ciLabelled(), ciDrain(), ciBuilder(), ciReady(), ciRedPush()} {
		if got := w.Jobs["test"].Strategy.Matrix.OS.of(t, e); !slices.Equal(got, want) {
			t.Errorf("%s: the test job's os axis is %q, want %q", e.name, got, want)
		}
	}
	if ex := w.Jobs["test"].Strategy.Matrix.Exclude; len(ex) != 0 {
		t.Errorf("the test job's matrix excludes %v: with Linux alone it has nothing to exclude", ex)
	}
	vs := w.Jobs["verdict"].Steps[0]
	if want := "every job ran and passed, on Linux"; vs.Name != want {
		t.Errorf("the verdict's step is named %q, want %q", vs.Name, want)
	}
	for _, s := range []string{"a test leg ran on a system this workflow does not run", `[[ $name != "test (ubuntu-latest, "* ]]`} {
		if !strings.Contains(vs.Run, s) {
			t.Errorf("the verdict's script does not read %q", s)
		}
	}
	for _, gone := range []string{"macOS on at least one pool", "mac_ran", "mac_passed", "macos-26-intel"} {
		if strings.Contains(vs.Name+vs.Run, gone) {
			t.Errorf("the verdict still reads %q", gone)
		}
	}
	for _, system := range []string{"windows-latest", "macos-latest", "macos-26-intel"} {
		if slices.Contains(w.Jobs["test"].Strategy.Matrix.OS.Items, system) || strings.Contains(w.Jobs["test"].RunsOn, system) {
			t.Errorf("the test job runs on %s", system)
		}
	}
	// Planted: the axis with a Windows leg added is not Linux alone.
	planted := append(slices.Clone(w.Jobs["test"].Strategy.Matrix.OS.Items), "windows-latest")
	if slices.Equal(planted, want) {
		t.Errorf("an os axis with windows-latest added still reads as Linux alone: the test reads nothing")
	}
}

// ciRed is the condition of a red run, written as test.yml writes it in each place it reads it.
const ciRed = "startsWith(github.ref, 'refs/heads/red/')"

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
// pull request, whose drain runs it, and a push to red/**, and the counts judge both runs and
// require the race run wherever it is due.
// A pull request's runs, a builder's and a drain's, pass -short; main's push does not.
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
	for _, s := range []string{`go run ./cmd/gragas-dev test-shard "$SHARD"`, "go test -json ", `${SHORT:+"$SHORT"}`, "-shuffle=on -count=1", `"${args[@]}"`} {
		if !strings.Contains(plain.Run, s) {
			t.Errorf("go test does not run %q:\n%s", s, plain.Run)
		}
	}
	ciShards(t, job, plain, race, mounts, counts)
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
		if got := truthy(ciShardExpr(t, race.If, ciMain(), os, "race")); got != (os == "ubuntu-latest") {
			t.Errorf("the race step on %s: %v", os, got)
		}
	}
	for _, tc := range []struct {
		e    ciEvent
		race bool
	}{{ciMain(), true}, {ciDrain(), true}, {ciLabelled(), true}, {ciBuilder(), false}, {ciInside(), false}, {ciRedPush(), false}, {ciRedTitled(), false}, {ciRedDrain(), true}} {
		if got := truthy(ciShardExpr(t, race.If, tc.e, "ubuntu-latest", "race")); got != tc.race {
			t.Errorf("%s: the race step on ubuntu %v, want %v", tc.e.name, got, tc.race)
		}
		if got := truthy(ciExpr(t, counts.Env["RACE"], tc.e, "ubuntu-latest")); got != tc.race {
			t.Errorf("%s: the counts' RACE is %v, want %v", tc.e.name, got, tc.race)
		}
	}
	if truthy(ciShardExpr(t, strings.Replace(race.If, " || startsWith(github.head_ref, 'drain-')", "", 1), ciDrain(), "ubuntu-latest", "race")) {
		t.Errorf("with its drain- term taken out, the race step still runs on a drain head: the test reads nothing")
	}
	if !strings.Contains(counts.Run, `"$RACE" != true`) {
		t.Errorf("the counts do not tell a run with no race run due from one whose race run is missing")
	}
	for _, tc := range []struct {
		e     ciEvent
		short string
	}{{ciMain(), ""}, {ciDrain(), "-short"}, {ciLabelled(), "-short"}, {ciBuilder(), "-short"}} {
		for _, s := range []ciStep{plain, race} {
			if got := ciExpr(t, s.Env["SHORT"], tc.e, "ubuntu-latest"); got != tc.short {
				t.Errorf("%s: %s's SHORT is %q, want %q", tc.e.name, s.Name, got, tc.short)
			}
		}
	}
	if truthy(ciShardExpr(t, strings.Replace(race.If, "matrix.os == 'ubuntu-latest' && ", "", 1), ciMain(), "windows-latest", "race")) != true {
		t.Errorf("with its leg term taken out, the race step still stays off Windows: the test reads nothing")
	}
	if planted := strings.Replace(plain.Env["SHORT"], "github.event_name == 'pull_request' && ", "", 1); ciExpr(t, planted, ciMain(), "") != "-short" {
		t.Errorf("with its event term taken out, SHORT still gives main no -short: the test reads nothing")
	}
	pick, members := stepOf(t, w.Jobs["static"], "pick the members").Run, stepOf(t, w.Jobs["static"], "members").Run
	if !strings.Contains(pick, "go run ./cmd/gragas-dev static-members") {
		t.Errorf("the static job does not pick its members with gragas-dev static-members:\n%s", pick)
	}
	if !strings.Contains(members, `go run ./cmd/gragas-dev landing members -call-limit `+ciCallLimit+` "${members[@]}"`) {
		t.Errorf("the static job does not run its members through landing members:\n%s", members)
	}
	ciStaticBrowsers(t, w)
}

// TestTheStaticGroupsRunEveryMemberExactlyOnce runs the static job's members step as the runner
// does, once for each group of the matrix, over the members gragas-dev static-members can name and
// a new one, with go run of landing members swapped for a printf, and holds that the five groups
// keep every member between them, each once, that each vet half is its own group's, explorer-test
// its own, the other explorer- ones the explorer group's and a new member the rest's, and that a group the change leaves no member in
// ends green and runs none. Planted failure: the rest group's filter taken out runs the vet
// member twice. Risk: a member no group runs, so the static job is green on a check it never made.
// The step reads its members with no mapfile, so this runs under macOS's bash 3.2 as well.
func TestTheStaticGroupsRunEveryMemberExactlyOnce(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	static := w.Jobs["static"]
	groups := static.Strategy.Matrix.Group.of(t, ciMain())
	if want := []string{"vet-linux", "vet-other", "explorer", "explorer-test", "rest"}; !slices.Equal(groups, want) {
		t.Fatalf("the static job's groups are %q, want %q", groups, want)
	}
	if why := ciBashRunsScripts(t); why != "" {
		t.Log(why + ": the static groups are held by the ubuntu leg")
		return
	}
	run := stepOf(t, static, "members").Run
	const call = `go run ./cmd/gragas-dev landing members -call-limit ` + ciCallLimit
	if !strings.Contains(run, call) {
		t.Fatalf("the members step does not run %q:\n%s", call, run)
	}
	ran := func(script, group, members string) (string, error) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "static-members"), []byte(members), 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-s")
		cmd.Stdin = strings.NewReader(script)
		cmd.Env = append(configtest.Inherited(), "RUNNER_TEMP="+dir, "GROUP="+group)
		out, err := cmd.Output()
		return string(out), err
	}
	script := strings.Replace(run, call, "printf '%s\\n'", 1)
	all := []string{"vet-linux:15m", "vet-other:15m", "lint:20m", "generated-files:15m", "explorer-format:5m", "explorer-typecheck:10m", "explorer-lint:10m", "explorer-test:20m", "vuln:10m", "licences:10m", "a-new-member:1m"}
	where := map[string][]string{}
	for _, g := range groups {
		out, err := ran(script, g, strings.Join(all, "\n")+"\n")
		if err != nil {
			t.Fatalf("group %s: %v", g, err)
		}
		for m := range strings.FieldsSeq(out) {
			where[m] = append(where[m], g)
		}
	}
	for _, m := range all {
		want := "rest"
		switch {
		case strings.HasPrefix(m, "vet-linux:"):
			want = "vet-linux"
		case strings.HasPrefix(m, "vet-other:"):
			want = "vet-other"
		case strings.HasPrefix(m, "explorer-test:"):
			want = "explorer-test"
		case strings.HasPrefix(m, "explorer-"):
			want = "explorer"
		}
		if !slices.Equal(where[m], []string{want}) {
			t.Errorf("member %s runs in the groups %q, want %q alone", m, where[m], want)
		}
	}
	for _, g := range append(slices.Clone(groups), "all") {
		if out, err := ran(script, g, "x-other:1m\n"); err != nil {
			t.Errorf("group %s with no member of its own: %v (%q)", g, err, out)
		}
	}
	// A builder's pull request runs the one group, all: every member, once, and nothing else.
	out, err := ran(script, "all", strings.Join(all, "\n")+"\n")
	if err != nil {
		t.Fatalf("group all: %v", err)
	}
	if got := strings.Fields(out); !slices.Equal(got, all) {
		t.Errorf("group all runs the members %q, want every one of %q once", got, all)
	}
	if cut := strings.Replace(script, "all) picked=$(cat \"$RUNNER_TEMP/static-members\") ;;\n", "", 1); cut == script {
		t.Errorf("plant: no all case in the members step")
	} else if out, err := ran(cut, "all", strings.Join(all, "\n")+"\n"); err == nil && slices.Equal(strings.Fields(out), all) {
		t.Errorf("plant: the members step with its all case taken out still runs every member in group all (%q): the test reads nothing", out)
	}
	planted := strings.Replace(script, `grep -v -E '^(vet-|explorer-)'`, `grep -v -E '^(explorer-)'`, 1)
	if planted == script {
		t.Fatalf("plant: no rest filter in the members step")
	}
	if out, err := ran(planted, "rest", strings.Join(all, "\n")+"\n"); err != nil || !strings.Contains(out, "vet-linux:15m") {
		t.Errorf("plant: the rest group with its filter taken out does not run the vet member (%q, %v): the test reads nothing", out, err)
	}
}

// ciStaticBrowsers: a static job that runs explorer-test, which starts the pinned browsers,
// installs their system libraries first, as landing does, and one that does not, does not. Both
// run the explorer's tests in Chromium alone and install Chromium's libraries alone.
// Planted failure: a pick step that looks for another name never installs them for explorer-test.
func ciStaticBrowsers(t *testing.T, w testWorkflow) {
	t.Helper()
	static := w.Jobs["static"]
	deps := stepOf(t, static, "browser system libraries")
	if want := stepOf(t, w.Jobs["landing"], "browser system libraries").Run; deps.Run != want {
		t.Errorf("the static job's browser libraries are %q, landing's %q", deps.Run, want)
	}
	if got, want := stepOf(t, static, "members").Env["GRAGAS_BROWSER_ENGINES"], stepOf(t, w.Jobs["landing"], "task landing-group, the group's members").Env["GRAGAS_BROWSER_ENGINES"]; got != want || want != "chromium" {
		t.Errorf("the static job's members run the explorer's tests in GRAGAS_BROWSER_ENGINES=%q, landing in %q: both must be chromium, the one engine whose libraries they install", got, want)
	}
	if strings.Contains(deps.Run, "webkit") {
		t.Errorf("the static job installs WebKit's libraries, which neither it nor landing runs:\n%s", deps.Run)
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
// main and a push to a red branch never cancel. public-text.yml has a group, one to a ref. Planted failure: the
// condition with its drain- term taken out, test.yml's before this test, cancels a drain head's
// run, and the test says so. Risk: a drain's proof cancelled by its own next push, main's baseline
// cut short, or stale public-text runs that hold the runner pool.
func TestOnlyABuildersPullRequestCancelsItsSupersededRun(t *testing.T) {
	t.Parallel()
	drain := ciDrain()
	for _, path := range []string{".github/workflows/test.yml", ".github/workflows/public-text.yml"} {
		group, cancel := concurrencyOf(t, path)
		if group == "" {
			t.Errorf("%s has no concurrency group", path)
		}
		for _, tc := range []struct {
			e      ciEvent
			cancel bool
		}{
			{ciMain(), false},
			{ciRedPush(), false},
			{drain, false},
			{ciBuilder(), true},
			{ciInside(), true},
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

// TestAPushToMainSharesItsRefsGroupAndNeverCancels: test.yml, the one workflow that runs on every push
// to main, groups a push by its ref and never cancels one in progress, so GitHub keeps the run in
// progress and only the newest one waiting, and the last commit on main always gets its own run.
// Planted failure: the group back on github.run_id, a group for each run, which queues a full run for
// every push. Risk: superseded main runs piling up, or a main run cancelled and a tag left without the
// green run of its commit.
func TestAPushToMainSharesItsRefsGroupAndNeverCancels(t *testing.T) {
	t.Parallel()
	group, cancel := concurrencyOf(t, ".github/workflows/test.yml")
	if group != "test-${{ github.ref }}" {
		t.Errorf("test.yml's group is %q, want one to a ref, test-${{ github.ref }}", group)
	}
	if strings.Contains(group, "run_id") {
		t.Errorf("test.yml's group %q names the run, so every push is a group of its own", group)
	}
	for _, e := range []ciEvent{ciMain(), ciRedPush()} {
		if cancelOf(t, cancel, e) {
			t.Errorf("test.yml cancels a run in progress on %s, want never", e.name)
		}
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
	for k, v := range map[string]any{"name": "go-test-${{ matrix.os }}-${{ matrix.shard }}-${{ github.sha }}", "path": "${{ runner.temp }}/go-test*.json", "if-no-files-found": "error"} {
		if upload.With[k] != v {
			out = append(out, fmt.Sprintf("the upload's %s is %v, want %v", k, upload.With[k], v))
		}
	}
	if got := fmt.Sprint(upload.With["retention-days"]); got != "7" {
		out = append(out, "the events are kept "+got+" days, want 7")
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
		{"kept 14 days", func(s *timesStep) {
			if s.Name == "keep the test events" {
				s.With = map[string]any{"name": s.With["name"], "path": s.With["path"], "if-no-files-found": "error", "retention-days": 14}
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

// ciAction is the part of a composite action's action.yml that decides what runs.
type ciAction struct {
	Runs struct {
		Using string   `json:"using"`
		Steps []ciStep `json:"steps"`
	} `json:"runs"`
}

// ciRunsBesideASkippedTest says whether job runs on a run whose test job was skipped: GitHub skips
// a job that needs a skipped one unless its condition reads a status function that lets it run.
func ciRunsBesideASkippedTest(job ciJob) bool {
	return !slices.Contains(job.Needs, "test") || regexp.MustCompile(`\b(always|failure|cancelled)\(`).MatchString(job.If)
}

// TestTheToolsAreCachedFromMainAloneAndRestoredOnLinuxAlone: every job of test.yml gets its tools
// from .github/actions/tools, which runs task tools. The action restores, on Linux alone, the release programs
// hatch holds to their pins and Go's module cache at its exact key, verifies the modules before
// anything builds, and never restores Go's build cache or a go tool. The cache job alone saves, on
// ubuntu, on main's push alone, cold, from main's tree; it needs no other job, so a main push whose
// test legs are skipped still writes the caches. Planted failures, each red here: Go's build cache
// in a restore, an older key restored, the modules verified after the build, a restore under
// restore 'false', the cache job with its main term taken out, made to need the test job, or with
// its restore 'false' taken out. Risk: a pull request or a stale key feeding a build an object or
// a module no check holds, or a cache job saving what it restored instead of what main built.
func TestTheToolsAreCachedFromMainAloneAndRestoredOnLinuxAlone(t *testing.T) {
	t.Parallel()
	w := readTestWorkflow(t)
	cache, ok := w.Jobs["cache"]
	if !ok {
		t.Fatal("test.yml has no cache job")
	}
	var a ciAction
	workflowInto(t, ".github/actions/tools/action.yml", &a)
	if a.Runs.Using != "composite" {
		t.Fatalf("the tools action runs %q, not composite", a.Runs.Using)
	}
	release := strings.Fields(varLine(read(t, "Taskfile.yml"), "RELEASE_TOOLS"))
	t.Run("each job's tools", func(t *testing.T) {
		t.Parallel()
		ciToolsSteps(t, w)
	})
	t.Run("the cache job", func(t *testing.T) {
		t.Parallel()
		ciCacheJob(t, cache, a.Runs.Steps, release)
	})
	t.Run("the verdict", func(t *testing.T) {
		t.Parallel()
		ciVerdictBesideTheCache(t, w)
	})
	t.Run("the tools action", func(t *testing.T) {
		t.Parallel()
		ciToolsAction(t, a.Runs.Steps, release)
	})
}

// ciToolsSteps: every job but the verdict, decide, the baseline and buildcache gets its tools from
// the action, passing it no input but restore and build-cache, runs task tools nowhere else, and only
// the cache job saves a cache, with actions/cache/save, at the key the action gave. build-cache is
// buildcache's found, word for word, in a job that needs buildcache; the cache job, which restores
// nothing, passes none. decide and the baseline take no tools (ciDecideTakesNoTools), and buildcache
// neither checks out nor builds (ciBuildCacheJobFaults).
func ciToolsSteps(t *testing.T, w testWorkflow) {
	t.Helper()
	const action = "./.github/actions/tools"
	for name, job := range w.Jobs {
		if name == "verdict" || name == "buildcache" {
			continue
		}
		if name == "decide" || name == "baseline" {
			ciDecideTakesNoTools(t, job, action)
			continue
		}
		tools := stepOf(t, job, "tools")
		if tools.Uses != action {
			t.Errorf("%s: the tools step is %q; want %s", name, tools.Uses, action)
		}
		for in, v := range tools.With {
			switch {
			case in == "restore":
			case in == "build-cache" && name != "cache" && slices.Contains(job.Needs, "buildcache") && v == ciBuildCacheFound:
			default:
				t.Errorf("%s: the tools step passes the action %s: %q, which it does not take", name, in, v)
			}
		}
		for _, st := range job.Steps {
			if regexp.MustCompile(`task"? tools\b`).MatchString(st.Run) {
				t.Errorf("%s: step %q runs task tools itself, past the action", name, st.Name)
			}
			if !strings.HasPrefix(st.Uses, "actions/cache") {
				continue
			}
			if name != "cache" || !strings.HasPrefix(st.Uses, "actions/cache/save@") {
				t.Errorf("%s: step %q uses %s; only the cache job saves, with actions/cache/save", name, st.Name, st.Uses)
			} else if !strings.HasPrefix(st.With["key"], "${{ steps.tools.outputs.") {
				t.Errorf("step %q saves under %q, not at a key the action gave", st.Name, st.With["key"])
			}
		}
	}
}

// ciDecideTakesNoTools: decide builds gragas-dev alone and holds actions: read, so it takes nothing
// a cache could feed it: no tools action, no task tools, no actions/cache step, and setup-go with
// its cache off. Planted, each red here: a tools step, and setup-go's cache on.
func ciDecideTakesNoTools(t *testing.T, job ciJob, action string) {
	t.Helper()
	for _, p := range ciDecideToolProblems(job, action) {
		t.Error(p)
	}
	tools := job
	tools.Steps = append(slices.Clone(job.Steps), ciStep{Name: "tools", Uses: action})
	if len(ciDecideToolProblems(tools, action)) == 0 {
		t.Error("planted: decide with a tools step, and the check found nothing")
	}
	cached := job
	cached.Steps = slices.Clone(job.Steps)
	planted := false
	for i, st := range cached.Steps {
		if strings.HasPrefix(st.Uses, "actions/setup-go@") {
			cached.Steps[i].With = maps.Clone(st.With)
			cached.Steps[i].With["cache"] = "true"
			planted = true
		}
	}
	if !planted {
		t.Fatal("decide has no setup-go step to plant in")
	}
	if len(ciDecideToolProblems(cached, action)) == 0 {
		t.Error("planted: decide's setup-go with its cache on, and the check found nothing")
	}
}

// ciDecideToolProblems is what in decide's steps could feed it a cache.
func ciDecideToolProblems(job ciJob, action string) []string {
	var out []string
	for _, st := range job.Steps {
		switch {
		case st.Uses == action:
			out = append(out, fmt.Sprintf("decide: step %q takes the tools action, whose caches it must not restore", st.Name))
		case regexp.MustCompile(`task"? tools\b`).MatchString(st.Run):
			out = append(out, fmt.Sprintf("decide: step %q runs task tools", st.Name))
		case strings.HasPrefix(st.Uses, "actions/cache"):
			out = append(out, fmt.Sprintf("decide: step %q uses %s; decide restores and saves no cache", st.Name, st.Uses))
		case strings.HasPrefix(st.Uses, "actions/setup-go@") && st.With["cache"] != "false":
			out = append(out, fmt.Sprintf("decide: setup-go's cache is %q, want false", st.With["cache"]))
		}
	}
	return out
}

// ciCacheJob: the cache job runs on ubuntu, on main's push alone, beside skipped tests, restores
// nothing, and saves the release programs and Go's module cache at the paths the action restores.
// Planted: its refs/heads/main term taken out, it runs on a red branch's push; made to need the test job,
// it does not run beside skipped tests; its tools step's restore taken out, it restores.
func ciCacheJob(t *testing.T, cache ciJob, action []ciStep, release []string) {
	t.Helper()
	if cache.RunsOn != "ubuntu-latest" {
		t.Errorf("the cache job runs on %q; the caches are Linux's alone", cache.RunsOn)
	}
	for _, e := range []ciEvent{ciMain(), ciRedPush(), ciDrain(), ciLabelled(), ciBuilder()} {
		if got := truthy(ciExpr(t, cache.If, e, "ubuntu-latest")); got != (e.name == ciMain().name) {
			t.Errorf("the cache job on a %s: runs %v; want main's push alone", e.name, got)
		}
	}
	if planted := strings.Replace(cache.If, " && github.ref == 'refs/heads/main'", "", 1); planted == cache.If || !truthy(ciExpr(t, planted, ciRedPush(), "ubuntu-latest")) {
		t.Errorf("the cache job with its refs/heads/main term taken out should run on a red branch's push; the plant did not take")
	}
	// A main push whose test legs are skipped, as for a tree a drain already proved: the cache job
	// still runs, and made to need the test job it would not.
	if !ciRunsBesideASkippedTest(cache) {
		t.Errorf("the cache job needs %q: a main push that skips the tests would write no cache", cache.Needs)
	}
	planted := cache
	planted.Needs = []string{"test"}
	if ciRunsBesideASkippedTest(planted) {
		t.Errorf("the cache job made to need the test job still reads as running beside skipped tests; the plant did not take")
	}
	for _, f := range ciCacheJobFaults(t, cache, action, release) {
		t.Error(f)
	}
	cold := cache
	cold.Steps = slices.Clone(cache.Steps)
	for i, st := range cold.Steps {
		if st.Name == "tools" {
			st.With = maps.Clone(st.With)
			delete(st.With, "restore")
			cold.Steps[i] = st
		}
	}
	if len(ciCacheJobFaults(t, cold, action, release)) == 0 {
		t.Errorf("the cache job's tools step with its restore taken out reads as restoring nothing; the plant did not take")
	}
}

// ciCacheJobFaults is what makes the cache job other than cold: a restore of its own, a tools step
// whose inputs let the action restore on ubuntu, or a save of any path the action does not restore.
func ciCacheJobFaults(t *testing.T, cache ciJob, action []ciStep, release []string) []string {
	t.Helper()
	var faults []string
	tools := stepOf(t, cache, "tools")
	inputs := map[string]string{"restore": "true"}
	maps.Copy(inputs, tools.With)
	for _, st := range action {
		if strings.HasPrefix(st.Uses, "actions/cache/restore@") && truthy(ciExprIn(t, st.If, ciMain(), "ubuntu-latest", inputs)) {
			faults = append(faults, fmt.Sprintf("the cache job's tools step restores with %q, so it would save what it restored", st.Name))
		}
	}
	restored := map[string]bool{}
	for _, st := range action {
		if strings.HasPrefix(st.Uses, "actions/cache/restore@") {
			restored[st.With["path"]] = true
		}
	}
	saves := 0
	for _, st := range cache.Steps {
		switch {
		case strings.HasPrefix(st.Uses, "actions/cache/restore@") || strings.HasPrefix(st.Uses, "actions/cache@"):
			faults = append(faults, fmt.Sprintf("the cache job's step %q uses %s; it restores nothing", st.Name, st.Uses))
		case strings.HasPrefix(st.Uses, "actions/cache/save@"):
			saves++
			if !restored[st.With["path"]] {
				faults = append(faults, fmt.Sprintf("the cache job's step %q saves paths the action does not restore word for word:\n%s", st.Name, st.With["path"]))
			}
			faults = append(faults, ciCachePathFaults(st, release)...)
		}
	}
	if saves != 2 {
		faults = append(faults, fmt.Sprintf("the cache job saves %d caches; want the release programs and Go's modules", saves))
	}
	return faults
}

// ciCachePathFaults is what a cache step holds that no cache may: Go's build cache, whose objects
// run unchecked, or a file of .tools/bin that is not a release program hatch holds to its pin.
func ciCachePathFaults(st ciStep, release []string) []string {
	var faults []string
	for p := range strings.FieldsSeq(st.With["path"]) {
		name, bin := strings.CutPrefix(p, ".tools/bin/")
		switch {
		case strings.Contains(p, "go-build"):
			faults = append(faults, fmt.Sprintf("step %q caches Go's build cache, %s", st.Name, p))
		case bin && !slices.Contains(release, name):
			faults = append(faults, fmt.Sprintf("step %q caches %s, which is not a release program held to its pin", st.Name, p))
		case !bin && p != "~/go/pkg/mod":
			faults = append(faults, fmt.Sprintf("step %q caches %s, neither a release program nor Go's module cache", st.Name, p))
		}
	}
	return faults
}

// ciVerdictBesideTheCache: the verdict neither waits for the cache job nor counts it, so a failed
// save is reported and the verdict stays green.
func ciVerdictBesideTheCache(t *testing.T, w testWorkflow) {
	t.Helper()
	verdict := w.Jobs["verdict"]
	vstep := stepOf(t, verdict, "every job ran and passed, on Linux")
	if slices.Contains(verdict.Needs, "cache") {
		t.Errorf("the verdict waits for the cache job, so a cache that cannot save would hold main's verdict")
	}
	for _, e := range []ciEvent{ciMain(), ciRedPush(), ciDrain(), ciBuilder()} {
		if got := truthy(ciExpr(t, vstep.Env["MAIN"], e, "")); got != (e.name == ciMain().name) {
			t.Errorf("the verdict's MAIN on a %s: %v; want main's push alone", e.name, got)
		}
	}
	const clause = `  elif [ "$name" = cache ]; then`
	i, j := strings.Index(vstep.Run, clause), strings.Index(vstep.Run, `if [ -n "$skip" ]; then`)
	if i < 0 || j < i || !strings.Contains(vstep.Run[j:], "continue") {
		t.Errorf("the verdict's loop does not report the cache job before it counts a job:\n%s", vstep.Run)
	}
	cut := regexp.MustCompile(`(?s)\n {2}elif \[ "\$name" = cache \]; then\n.*?\n {4}fi`).ReplaceAllString(vstep.Run, "")
	if cut == vstep.Run {
		t.Errorf("the plant took nothing out of the verdict's cache clause")
	}
	if why := ciBashRunsScripts(t); why != "" {
		t.Logf("the verdict script is not run here: %s; the ubuntu leg runs it", why)
		return
	}
	mainJobs := func(ubuntu string) string {
		return strings.Join([]string{"test (ubuntu-latest, base)\t" + ubuntu + "\tr1",
			"static\tskipped\t", "landing\tskipped\t", "cache\tfailure\tr5"}, "\n")
	}
	for _, c := range []struct {
		name, script, jobs string
		green              bool
	}{
		{"a main push whose cache job failed", vstep.Run, mainJobs("success"), true},
		{"the control: a main push whose ubuntu leg failed", vstep.Run, mainJobs("failure"), false},
		{"the plant: the cache clause taken out", cut, mainJobs("success"), false},
	} {
		// The workflow's own verdict script, with gh shadowed by a function that prints the planted
		// jobs, reaches bash on its stdin: the command line is constant.
		cmd := exec.CommandContext(t.Context(), "bash", "-s")
		cmd.Stdin = strings.NewReader("gh() { printf '%s\\n' \"$JOBS\"; }\n" + c.script)
		cmd.Env = append(configtest.Inherited(), "JOBS="+c.jobs, "GITHUB_STEP_SUMMARY="+filepath.Join(t.TempDir(), "summary"),
			"EVENT=push", "FULL=true", "DRAIN=false", "MAIN=true", "PROVED=false")
		out, err := cmd.CombinedOutput()
		if (err == nil) != c.green {
			t.Errorf("%s: the verdict ended %v; want green %v\n%s", c.name, err, c.green, out)
		}
	}
}

// ciToolsAction: the action restores the release programs and Go's module cache, on Linux alone
// and unless restore is 'false', saves none, and runs task tools only when full; and
// ciToolsActionFaults finds each of the four plants made of it.
func ciToolsAction(t *testing.T, steps []ciStep, release []string) {
	t.Helper()
	for _, f := range ciToolsActionFaults(t, steps, release) {
		t.Error(f)
	}
	keys := stepOf(t, ciJob{Steps: steps}, "cache keys")
	for _, want := range []string{"hashFiles('tools.yaml')", "hashFiles('**/go.sum')"} {
		if !slices.Contains(slices.Collect(maps.Values(keys.Env)), "${{ "+want+" }}") {
			t.Errorf("the cache keys do not read %s", want)
		}
	}
	if !strings.Contains(keys.Run, "$(go env GOVERSION)") {
		t.Errorf("the Go cache key does not name the Go version")
	}
	if run := stepOf(t, ciJob{Steps: steps}, "tools").Run; !strings.Contains(run, "/task tools\n") {
		t.Errorf("the action's tools step does not run task tools:\n%s", run)
	}
	plant := func(name string, change func([]ciStep) []ciStep) {
		planted := change(slices.Clone(steps))
		if len(ciToolsActionFaults(t, planted, release)) == 0 {
			t.Errorf("the plant %s: no fault found", name)
		}
	}
	goCache := slices.IndexFunc(steps, func(st ciStep) bool { return st.With["path"] == "~/go/pkg/mod" })
	if goCache < 0 {
		t.Fatal("the action restores no Go module cache at ~/go/pkg/mod")
	}
	plant("Go's build cache restored", func(s []ciStep) []ciStep {
		s[goCache].With = maps.Clone(s[goCache].With)
		s[goCache].With["path"] += "\n~/.cache/go-build"
		return s
	})
	plant("an older key restored", func(s []ciStep) []ciStep {
		s[goCache].With = maps.Clone(s[goCache].With)
		s[goCache].With["restore-keys"] = "gomod-${{ runner.os }}-"
		return s
	})
	plant("the modules verified after the build", func(s []ciStep) []ciStep {
		v := slices.IndexFunc(s, func(st ciStep) bool { return st.Name == "verify the modules" })
		if v < 0 {
			return s
		}
		st := s[v]
		s = slices.Delete(s, v, v+1)
		return append(s, st)
	})
	plant("a restore that ignores restore 'false'", func(s []ciStep) []ciStep {
		s[goCache].If = "runner.os == 'Linux'"
		return s
	})
}

// ciToolsActionFaults is what makes the action restore anything it cannot hold: a restore off
// Linux or under restore 'false', a save, an older key, a path ciCachePathFaults refuses, or a
// build before go mod verify has held the restored modules in both modules.
func ciToolsActionFaults(t *testing.T, steps []ciStep, release []string) []string {
	t.Helper()
	var faults []string
	restores := 0
	verified := false
	for _, st := range steps {
		if strings.Contains(st.Run, "go build") || strings.Contains(st.Run, "task") {
			if !verified {
				faults = append(faults, fmt.Sprintf("the action's step %q builds before go mod verify has held the restored modules", st.Name))
			}
		}
		if strings.Contains(st.Run, "go mod verify") && strings.Contains(st.Run, "go -C tools mod verify") {
			verified = true
		}
		if !strings.HasPrefix(st.Uses, "actions/cache") {
			continue
		}
		restores++
		if !strings.HasPrefix(st.Uses, "actions/cache/restore@") {
			faults = append(faults, fmt.Sprintf("the action's step %q uses %s; it only restores", st.Name, st.Uses))
		}
		if _, ok := st.With["restore-keys"]; ok {
			faults = append(faults, fmt.Sprintf("the action's step %q restores an older key, %q", st.Name, st.With["restore-keys"]))
		}
		faults = append(faults, ciCachePathFaults(st, release)...)
		for _, os := range []string{"ubuntu-latest", "windows-latest", "macos-latest"} {
			for _, restore := range []string{"true", "false"} {
				in := map[string]string{"restore": restore}
				want := os == "ubuntu-latest" && restore == "true"
				if got := truthy(ciExprIn(t, st.If, ciBuilder(), os, in)); got != want {
					faults = append(faults, fmt.Sprintf("the action's step %q on %s with restore %s: restores %v; want %v", st.Name, os, restore, got, want))
				}
			}
		}
	}
	if restores != 2 {
		faults = append(faults, fmt.Sprintf("the action restores %d caches; want the release programs and Go's modules", restores))
	}
	return faults
}

// ciBashRunsScripts says why no bash here runs the verdict's script as the runner does, or "" when
// one does: the bash first on PATH must run a script and hand it the environment it was given.
// A Windows runner's PATH may name WSL's bash first, which does neither. Where none does, the
// verdict's script is held by the ubuntu leg and the log says so, since a skip needs an allow-list
// entry (tests.admission.5).
func ciBashRunsScripts(t *testing.T) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "bash", "-c", `printf %s "$CI_PROBE"`)
	cmd.Env = append(configtest.Inherited(), "CI_PROBE=ok")
	out, err := cmd.Output()
	switch {
	case err != nil:
		return fmt.Sprintf("bash did not run a script: %v", err)
	case string(out) != "ok":
		return fmt.Sprintf("bash did not see the environment it was given: it printed %q", out)
	}
	return ""
}

// ciLegShards holds what the workflow's SHARD expression names on each split leg to the shards
// gragas-dev proves cover every package exactly once (cmd/gragas-dev/testshard.go): the seven of
// shardParts on ubuntu and rest and crash, windowsParts, on Windows. ubuntu and windows are the
// matrix shards each leg runs, its excludes taken out. Risk: a leg whose jobs run a shard the
// tool does not check, so a package no job runs, or two.
func ciLegShards(t *testing.T, expr string, ubuntu []string) {
	t.Helper()
	named := func(os string, shards []string) []string {
		var out []string
		for _, sh := range shards {
			out = append(out, fmt.Sprint(ciShardExpr(t, expr, ciMain(), os, sh)))
		}
		return out
	}
	if got, want := named("ubuntu-latest", ubuntu), []string{"base", "crash", "journeys", "journeys-b", "internal-a", "internal-b", "race"}; !slices.Equal(got, want) {
		t.Errorf("ubuntu's jobs run the shards %q, want %q: a package no job runs, or two", got, want)
	}
}

// ciAxesOf holds the test job's shard axis and the static job's group axis for a run of kind e: the
// seven shards and five groups, or, with one, a builder's pull request not yet merge-ready, the two
// shards, light-a and light-b, and the one group, all: at most four jobs with cross-tools. Risk: a
// builder that fills the account's job limit, or a run that lost its jobs.
func ciAxesOf(t *testing.T, w testWorkflow, e ciEvent, one bool) {
	t.Helper()
	wantShards := []string{"base", "crash", "journeys", "journeys-b", "internal-a", "internal-b", "race"}
	wantGroups := []string{"vet-linux", "vet-other", "explorer", "explorer-test", "rest"}
	if one {
		wantShards, wantGroups = []string{"light-a", "light-b"}, []string{"all"}
	}
	if got := w.Jobs["test"].Strategy.Matrix.Shard.of(t, e); !slices.Equal(got, wantShards) {
		t.Errorf("%s: the test job's shards %q, want %q", e.name, got, wantShards)
	}
	if got := w.Jobs["static"].Strategy.Matrix.Group.of(t, e); !slices.Equal(got, wantGroups) {
		t.Errorf("%s: the static job's groups %q, want %q", e.name, got, wantGroups)
	}
}

// ciAxisPlants: each term of the light axes is held. Planted failure: an axis with a term taken out
// cuts that kind of run to one job.
func ciAxisPlants(t *testing.T, w testWorkflow) {
	t.Helper()
	// LIGHT is written in both axes, and each of its terms keeps its kind of run at the jobs it needs: a
	// drain, a full-matrix pull request and a merge-ready head would each be cut to one job without its term.
	for _, p := range []struct {
		cut string
		e   ciEvent
	}{
		{" && !contains(github.event.pull_request.labels.*.name, 'full-matrix')", ciLabelled()},
		{" && !contains(github.event.pull_request.labels.*.name, 'merge-ready')", ciReady()},
		{" && !startsWith(github.head_ref, 'drain-')", ciDrain()},
		{"github.event_name == 'pull_request' && ", ciMain()},
	} {
		for what, axis := range map[string]ciList{"shard": w.Jobs["test"].Strategy.Matrix.Shard, "group": w.Jobs["static"].Strategy.Matrix.Group} {
			planted := strings.Replace(axis.Expr, p.cut, "", 1)
			if planted == axis.Expr {
				t.Fatalf("the %s axis has no %q to take out: %q", what, p.cut, axis.Expr)
			}
			light := []string{"all"}
			if what == "shard" {
				light = []string{"light-a", "light-b"}
			}
			if got := (ciList{Expr: planted}).of(t, p.e); !slices.Equal(got, light) {
				t.Errorf("with %q taken out of the %s axis, a %s still gets %q: the test reads nothing", p.cut, what, p.e.name, got)
			}
		}
	}
}

// ciRaceAndVet: vet runs on base alone, or on light-a, the first job of a builder's pull request, and the
// race run on race alone. Risk: a vet that never runs on a builder, a race run on a job of a shard
// it is not.
func ciRaceAndVet(t *testing.T, job ciJob, race ciStep, shards []string) {
	t.Helper()
	if got := job.Strategy.Matrix.Shard.of(t, ciBuilder()); !slices.Equal(got, []string{"light-a", "light-b"}) {
		t.Errorf("a builder's pull request runs the shards %q, want light-a and light-b alone", got)
	}
	for _, sh := range append(slices.Clone(shards), "light-a", "light-b") {
		if got := truthy(ciShardExpr(t, race.If, ciMain(), "ubuntu-latest", sh)); got != (sh == "race") {
			t.Errorf("the race step on ubuntu's %s job: %v", sh, got)
		}
		if got := truthy(ciShardExpr(t, stepOf(t, job, "go vet").If, ciMain(), "ubuntu-latest", sh)); got != (sh == "base" || sh == "light-a") {
			t.Errorf("go vet on ubuntu's %s job: %v", sh, got)
		}
	}
}

// ciShards holds the ubuntu leg's split into jobs (Linux alone; the step expressions
// keep their Windows and macOS branches, dead since the matrix names neither, and this test holds
// only the Linux half) (gate/test-shards.txt,
// cmd/gragas-dev/testshard.go): the matrix's shard axis is base, crash, journeys, journeys-b,
// internal-a, internal-b and race; Windows is base and crash, and each macOS leg base alone; each job's go test, mount
// rerun and counts read the shard as SHARD, which is the matrix's shard on ubuntu and on a crash
// job, rest on Windows' base and all, every package, on macOS; the shards SHARD names on ubuntu
// are the seven of gragas-dev's shardParts and on Windows the two of windowsParts, rest and crash,
// which that tool's tests hold to every package exactly once; vet is base's alone and the race run
// race's, and the counts of the other jobs do not ask for a race run; the go test step runs the
// vacuous check on ubuntu alone (VACUOUS_CHECK); and the verdict counts any of the
// seven jobs as the ubuntu leg. A builder's pull request's ubuntu leg, LIGHT, is the two jobs
// light-a and light-b: vet is light-a's, the mount rerun light-a's, and gragas-dev's
// lightParts hold their packages to every one once. Planted failures: an exclude taken out gives Windows a third job;
// SHARD with its crash term taken out runs rest in Windows' crash job; the vacuous flag with its
// ubuntu term taken out skips the check there too; the race step with its shard term taken out
// runs on internal-a. Risk: a shard on a leg where it means nothing, a Windows leg that runs the
// crash journeys twice or never, a Windows pair that drops a package, a check run nowhere, a race
// run four times or missing as red, or a tree a drain proved whose ubuntu jobs the verdict does
// not see.
func ciShards(t *testing.T, job ciJob, plain, race, mounts, counts ciStep) {
	t.Helper()
	m := job.Strategy.Matrix
	heavy := []string{"crash", "journeys", "journeys-b", "internal-a", "internal-b", "race"}
	shards := m.Shard.of(t, ciMain())
	if want := append([]string{"base"}, heavy...); !slices.Equal(shards, want) {
		t.Errorf("the matrix's shards are %q, want %q", shards, want)
	}
	if len(m.Exclude) != 0 {
		t.Errorf("the matrix excludes %d jobs, want none: Linux alone has nothing to exclude", len(m.Exclude))
	}
	for _, s := range []ciStep{plain, mounts, counts} {
		for _, c := range []struct{ os, shard, want string }{
			{"ubuntu-latest", "base", "base"}, {"ubuntu-latest", "crash", "crash"},
			{"ubuntu-latest", "journeys", "journeys"}, {"ubuntu-latest", "journeys-b", "journeys-b"}, {"ubuntu-latest", "internal-a", "internal-a"}, {"ubuntu-latest", "internal-b", "internal-b"}, {"ubuntu-latest", "race", "race"},
			{"ubuntu-latest", "light-a", "light-a"}, {"ubuntu-latest", "light-b", "light-b"},
		} {
			if got := ciShardExpr(t, s.Env["SHARD"], ciMain(), c.os, c.shard); got != c.want {
				t.Errorf("%s's SHARD on %s's %s job is %q, want %q", s.Name, c.os, c.shard, got, c.want)
			}
		}
	}
	ciLegShards(t, plain.Env["SHARD"], shards)
	for _, c := range []struct{ os, shard, want string }{
		{"ubuntu-latest", "light-a", "here"}, {"ubuntu-latest", "light-b", "here"}, {"ubuntu-latest", "base", "here"}, {"ubuntu-latest", "internal-a", "here"}, {"ubuntu-latest", "internal-b", "here"}, {"ubuntu-latest", "journeys-b", "here"}, {"ubuntu-latest", "race", "here"},
	} {
		if got := ciShardExpr(t, plain.Env["VACUOUS_CHECK"], ciMain(), c.os, c.shard); got != c.want {
			t.Errorf("go test's VACUOUS_CHECK on %s's %s job is %q, want %q", c.os, c.shard, got, c.want)
		}
	}
	ciRaceAndVet(t, job, race, shards)
	if truthy(ciShardExpr(t, strings.Replace(race.If, " && matrix.shard == 'race'", "", 1), ciMain(), "ubuntu-latest", "internal-a")) != true {
		t.Errorf("with its shard term taken out, the race step still stays off internal-a: the test reads nothing")
	}
	if truthy(ciShardExpr(t, "", ciMain(), "ubuntu-latest", "internal-a")) != true {
		t.Errorf("with its if: taken out, go vet still stays off internal-a: a step with no condition reads as not run")
	}
	for _, s := range []string{"matrix.shard != 'crash'", "matrix.shard != 'journeys'", "matrix.shard != 'journeys-b'", "matrix.shard != 'internal-a'", "matrix.shard != 'light-b'", "matrix.shard != 'race'"} {
		if !strings.Contains(mounts.If, s) {
			t.Errorf("the mount step's condition does not hold %q: a job that ran no package of the rerun reruns it", s)
		}
	}
	for _, s := range []string{`if [ "$SHARD" = base ] && { [ "$dir" = internal ] || [ "$dir" = internal/journeys ]; }; then continue; fi`, `if [ "$SHARD" = internal-b ] && [ "$dir" != internal ]; then continue; fi`} {
		if !strings.Contains(mounts.Run, s) {
			t.Errorf("the mount step does not rerun only its own job's packages (%q):\n%s", s, mounts.Run)
		}
	}
	for _, s := range []string{`[ "$SHARD" != race ]`, `tests ($SHARD): `} {
		if !strings.Contains(counts.Run, s) {
			t.Errorf("the counts do not read the shard (%q): a heavy job red for a race run it never has, or a count that names no job", s)
		}
	}
}
