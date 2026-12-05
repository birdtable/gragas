package internal

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// landingRun is the one run of test.yml's landing job: task landing-group with the group's members, which reach it by
// env, never as an expression in the script. landing-group refuses any member LANDING_FULL does not hold, and runs
// every member of the group whatever the one before it ended, red naming each red member, each plugin call held to
// CI's call limit (internal/call_limit_ci_test.go).
const landingRun = `./.tools/bin/task --output=prefixed landing-group LANDING_BASE="$BASE" MEMBERS="$MEMBERS" CALL_LIMIT=` + ciCallLimit

// landingGroupChecks are what landing-group's own text must hold: its first two commands, the LANDING_FULL check of
// each word of MEMBERS and the check that SKIP_UNCHANGED and STAGED_ONLY are 0, each refusing with exit 1; each word
// handed to landing members quoted, so the shell reads none of it; and the base handed to landing begin quoted.
func landingGroupChecks() []string {
	return []string{
		`    cmds:
      - cmd: '[ "{{$ok := true}}{{range splitList " " .MEMBERS}}{{if not (has (index (splitList ":" .) 0) (splitList " " $.LANDING_FULL))}}{{$ok = false}}{{end}}{{end}}{{$ok}}" = true ] || { echo "landing-group: a word of MEMBERS names no member of LANDING_FULL: {{.LANDING_FULL}}" >&2; exit 1; }'
        timeout: 1m
      - cmd: '[ "{{.SKIP_UNCHANGED}}" = 0 ] && [ "{{.STAGED_ONLY}}" = 0 ] || { echo "landing-group: a landing runs its members whole, so SKIP_UNCHANGED and STAGED_ONLY stay 0" >&2; exit 1; }'
        timeout: 1m
      - task: gate-build
`,
		`'{{.GATE}} landing members` + callLimitClause + `{{range splitList " " .MEMBERS}} {{shellQuote .}}{{end}}'`,
		`{{.GATE}} landing begin --base {{.LANDING_BASE | default "main" | shellQuote}}`,
	}
}

// landingGroupsAtMost is the most jobs the landing may take: each pays the whole setup, and a drain's run keeps
// within the hosted runners a public repository gets at once. Six since explorer-test's halves took a group each.
const landingGroupsAtMost = 6

// landingLeftOut are the members of full that CI's landing leaves out: the test job of the same run proves them, its
// ubuntu-latest leg running every package, the journeys' goldens among them, afresh, in shards (testProvesProblems).
// self-check is left out for another reason: it stays in the release tier and the nightly until it is green on main.
func landingLeftOut() []string {
	return []string{"test", "journeys-smoke", "journeys-goldens", "self-check"}
}

// landingVetHalves are the members LANDING_FULL holds in place of full's vet, each with the list of systems it vets:
// all five systems vetted side by side on one runner were the landing's longest group, so each half leads a group of
// its own. vetHalvesStandForVet holds that together they vet what vet does.
func landingVetHalves() []struct{ task, list string } {
	return []struct{ task, list string }{{"vet-linux", "VET_LINUX"}, {"vet-other", "VET_OTHER"}}
}

// vetHalvesStandForVet is what is wrong, in the Taskfile's text, with landingVetHalves standing for vet: vet and each
// half are deps alone that call vet-system once for each system of their own list, CROSS for vet, and the halves'
// lists are CROSS, each system in one half.
func vetHalvesStandForVet(t *testing.T, taskfile string) []string {
	t.Helper()
	var out []string
	list := func(name string) []string {
		m := regexp.MustCompile(`(?m)^  ` + name + `: \[([^\]]*)\]$`).FindStringSubmatch(taskfile)
		if m == nil {
			out = append(out, "the Taskfile sets no "+name+" list")
			return nil
		}
		return strings.Fields(strings.ReplaceAll(m[1], ",", " "))
	}
	calls := func(task, ref string) {
		s := sectionOf(t, taskfile, task)
		if !depsAlone(s) || !slices.Equal(callsIn(s), []string{"vet-system"}) || !strings.Contains(s, "for: {matrix: {PLATFORM: {ref: ."+ref+"}}}") {
			out = append(out, fmt.Sprintf("%s does not call vet-system alone, once for each system of %s, as deps:\n%s", task, ref, s))
		}
	}
	calls("vet", "CROSS")
	var halves [][]string
	for _, h := range landingVetHalves() {
		calls(h.task, h.list)
		halves = append(halves, list(h.list))
	}
	if why := vetHalvesProblem(list("CROSS"), halves[0], halves[1]); why != "" {
		out = append(out, why+": LANDING_FULL's vet would leave a system out, or vet one twice")
	}
	return out
}

// landingExplorerHalves are the members LANDING_FULL holds in place of full's explorer-test, each with the shard of
// the explorer's own vitest run it runs: that run, its browser files one at a time, made one landing job of over five
// minutes on some drains, so each half leads a group of its own. explorerHalvesStandForExplorerTest holds that together
// they run what explorer-test does.
func landingExplorerHalves() []struct{ task, shard string } {
	return []struct{ task, shard string }{{"explorer-test-a", "1/2"}, {"explorer-test-b", "2/2"}}
}

// explorerShardRun is the end of explorer-test's run line: SHARD, when set, reaches vitest's shard flag, which pnpm
// puts after the last command of the explorer's test script, the explorer's own vitest run.
const explorerShardRun = `-- run test{{if .SHARD}} --shard={{.SHARD}}{{end}}'`

// explorerShardOff is the Taskfile's global SHARD, empty: a global var outranks the environment, so an exported SHARD
// (the test job sets one on its own steps) cannot shard explorer-test in full, task landing or the release, while the
// halves' call vars still outrank it.
const explorerShardOff = "\n  SHARD: \"\"\n"

// explorerHalvesStandForExplorerTest is what is wrong, in the Taskfile's text, with landingExplorerHalves standing for
// explorer-test: the Taskfile declares explorerShardOff, once, so only a caller shards explorer-test; explorer-test's
// run line ends in explorerShardRun, its one shard flag; each half is deps alone that
// calls explorer-test once, with SKIP_UNCHANGED handed on and its own shard; and the halves' shards are 1/n to n/n of
// n halves, each once, so the two runs hold every file of the vitest run between them.
func explorerHalvesStandForExplorerTest(t *testing.T, taskfile string) []string {
	t.Helper()
	var out []string
	declared := regexp.MustCompile(`(?m)^ *SHARD:`).FindAllString(taskfile, -1)
	if strings.Count(taskfile, explorerShardOff) != 1 || len(declared) != 1 {
		out = append(out, "the Taskfile does not declare SHARD \"\" once, globally: "+
			"the environment could shard explorer-test in every tier")
	}
	if s := sectionOf(t, taskfile, "explorer-test"); strings.Count(s, explorerShardRun) != 1 || strings.Count(s, "--shard") != 1 {
		out = append(out, fmt.Sprintf("explorer-test's run does not end in %s, its one shard flag:\n%s", explorerShardRun, s))
	}
	halves := landingExplorerHalves()
	for i, h := range halves {
		if want := fmt.Sprintf("%d/%d", i+1, len(halves)); h.shard != want {
			out = append(out, fmt.Sprintf("%s runs shard %s, want %s: the halves' shards would leave a file out, or run one twice", h.task, h.shard, want))
		}
		s := sectionOf(t, taskfile, h.task)
		call := "    deps:\n      - task: explorer-test\n        vars: {SKIP_UNCHANGED: \"{{.SKIP_UNCHANGED}}\", SHARD: \"" + h.shard + "\"}\n"
		if !depsAlone(s) || !slices.Equal(callsIn(s), []string{"explorer-test"}) || !strings.Contains(s, call) {
			out = append(out, fmt.Sprintf("%s does not call explorer-test alone, with SHARD %s, as deps:\n%s", h.task, h.shard, s))
		}
	}
	return out
}

// testShardedRun is the go test step of test.yml's test job, whole: the shard's own packages and -run or -skip from
// gragas-dev test-shard, never from the test cache, no -update. Every test of the tree runs in exactly one shard of
// the ubuntu leg: TestEveryTestOfTheTreeRunsInExactlyOneShard and ciShards hold that.
const testShardedRun = "list=$(go run ./cmd/gragas-dev test-shard \"$SHARD\")\n" +
	"# No mapfile: this step runs on macOS, whose bash is 3.2 and has none (internal/long_runs_test.go).\n" +
	"args=()\nwhile IFS= read -r arg; do args+=(\"$arg\"); done <<< \"$list\"\n" +
	`go test -json ${SHORT:+"$SHORT"} -shuffle=on -count=1 -timeout 15m "${args[@]}" > "$RUNNER_TEMP/go-test.json"`

// testVacuous is VACUOUS_CHECK in that step's env: here on the ubuntu leg, where the root internal's check that no
// package's tests pass emptied runs, elsewhere on the others (gragas#2655).
const testVacuous = `${{ matrix.os == 'ubuntu-latest' && 'here' || 'elsewhere' }}`

// testShort is SHORT in that step's env: a drain's -short. The step's env holds it and SHARD, and nothing else that
// could narrow the run.
const testShort = `${{ github.event_name == 'pull_request' && '-short' || '' }}`

// testProvesProblems is what is wrong with CI's landing leaving test and the journeys to the test job (gragas#2655),
// over the kinds of run es: wherever landing runs, the job test runs and has the leg test (ubuntu-latest), and that
// leg's step go test has no condition, is testShardedRun, and has SHORT, as testShort, and SHARD, which reads the
// matrix's shard on every ubuntu-latest job, for its whole env; neither the workflow's env nor the job's sets GOFLAGS,
// which would reach go test unseen. The job's matrix is os, shard and exclude alone, so no include or other axis adds
// a job this does not read; that the shards hold every test of the tree once is TestEveryTestOfTheTreeRunsInExactlyOneShard's.
// journeys holds the text of internal/journeys' Go files by name: a drain's go test passes -short, so none of them
// may read testing.Short. workflow is test.yml's text.
func testProvesProblems(t *testing.T, workflow string, journeys map[string]string, es []ciEvent) []string {
	t.Helper()
	var w testWorkflow
	ciDocInto(t, workflow, &w)
	var raw struct {
		Env  ciTexts `json:"env"`
		Jobs struct {
			Test struct {
				Env      ciTexts `json:"env"`
				Strategy struct {
					Matrix map[string]json.RawMessage `json:"matrix"`
				} `json:"strategy"`
			} `json:"test"`
		} `json:"jobs"`
	}
	ciDocInto(t, workflow, &raw)
	var out []string
	if axes := slices.Sorted(maps.Keys(raw.Jobs.Test.Strategy.Matrix)); !slices.Equal(axes, []string{"exclude", "os", "shard"}) {
		out = append(out, fmt.Sprintf("the test job's matrix has %v, want exclude, os and shard alone, so that no include or axis adds a job the shards do not read", axes))
	}
	step := stepOf(t, w.Jobs["test"], "go test")
	if step.If != "" {
		out = append(out, fmt.Sprintf("test (ubuntu-latest): go test has the condition %q, so a drain may skip what landing leaves to it", step.If))
	}
	if run := strings.TrimSpace(step.Run); run != testShardedRun {
		out = append(out, fmt.Sprintf("test (ubuntu-latest): go test runs %q, want its shard's packages afresh:\n%s", run, testShardedRun))
	}
	if got := slices.Sorted(maps.Keys(step.Env)); !slices.Equal(got, []string{"SHARD", "SHORT", "VACUOUS_CHECK"}) || step.Env["SHORT"] != testShort || step.Env["VACUOUS_CHECK"] != testVacuous {
		out = append(out, fmt.Sprintf("test (ubuntu-latest): go test has the env %q, want SHARD, SHORT (%q) and VACUOUS_CHECK (%q) alone", step.Env, testShort, testVacuous))
	}
	for _, sh := range w.Jobs["test"].Strategy.Matrix.Shard {
		if got := ciShardExpr(t, step.Env["SHARD"], ciMain(), "ubuntu-latest", sh); got != sh {
			out = append(out, fmt.Sprintf("test (ubuntu-latest, %s): go test's SHARD is %v, want %s", sh, got, sh))
		}
	}
	for _, sh := range w.Jobs["test"].Strategy.Matrix.Shard {
		if got := ciShardExpr(t, step.Env["VACUOUS_CHECK"], ciMain(), "ubuntu-latest", sh); got != "here" {
			out = append(out, fmt.Sprintf("test (ubuntu-latest, %s): go test's VACUOUS_CHECK is %v, want here on every ubuntu job", sh, got))
		}
	}
	for where, env := range map[string]ciTexts{"the workflow": raw.Env, "the test job": raw.Jobs.Test.Env} {
		if flags, ok := env["GOFLAGS"]; ok {
			out = append(out, fmt.Sprintf("test (ubuntu-latest): %s sets GOFLAGS=%q, which can narrow go test", where, flags))
		}
	}
	for _, e := range es {
		if !truthy(ciExpr(t, w.Jobs["landing"].If, e, "")) {
			continue
		}
		if !truthy(ciExpr(t, w.Jobs["test"].If, e, "")) {
			out = append(out, e.name+": landing runs and the test job does not")
		}
		if legs, _ := ciExpr(t, w.Jobs["test"].Strategy.Matrix.OS, e, "").([]string); !slices.Contains(legs, "ubuntu-latest") {
			out = append(out, fmt.Sprintf("%s: landing runs and the test job's legs %q have no test (ubuntu-latest)", e.name, legs))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(journeys)) {
		if strings.Contains(journeys[name], "testing.Short") {
			out = append(out, name+" reads testing.Short: a drain's go test passes -short, and CI's landing does not run the goldens whole")
		}
	}
	return out
}

// TestTheTestJobProvesWhatLandingLeavesIt holds test.yml to testProvesProblems over every kind of run. Planted
// failures: a third axis; a include; the shard's packages in place of its list; one folder; SHARD that is not the
// matrix's shard on ubuntu; a run from the test cache; go test under a condition; a -run in SHORT; GOFLAGS on the step, the job and the
// workflow; a drain's legs without ubuntu-latest; and a journey that reads testing.Short. Risk: a drain lands on
// goldens, or a package's tests, that no job of its run ran.
func TestTheTestJobProvesWhatLandingLeavesIt(t *testing.T) {
	t.Parallel()
	workflow := read(t, ".github/workflows/test.yml")
	files, err := filepath.Glob(filepath.Join(root, "internal", "journeys", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no Go file of internal/journeys: %v", err)
	}
	journeys := map[string]string{}
	for _, f := range files {
		name := "internal/journeys/" + filepath.Base(f)
		journeys[name] = read(t, name)
	}
	es := []ciEvent{ciMain(), ciProvedMain(), ciLabelled(), ciDrain(), ciBuilder(), ciInside(), ciRedPush()}
	for _, p := range testProvesProblems(t, workflow, journeys, es) {
		t.Error(p)
	}
	const args = ` -timeout 15m "${args[@]}" > "$RUNNER_TEMP/go-test.json"`
	instead := func(packages string) string { return strings.Replace(args, `"${args[@]}"`, packages, 1) }
	const stepEnv = "        continue-on-error: true\n        env:\n          SHORT: " + testShort + "\n"
	const jobKey = "    # No GOFLAGS or GOPROXY"
	for _, p := range []struct{ name, from, to string }{
		{"a third axis", "      matrix:\n        # macOS runs", "      matrix:\n        flavor: [1, 2]\n        # macOS runs"},
		{"an include", "      matrix:\n        # macOS runs", "      matrix:\n        include:\n          - os: ubuntu-latest\n        # macOS runs"},
		{"every package but the journeys", args, instead("$(go list ./... | grep -v /internal/journeys)")},
		{"one folder", args, instead("./internal")},
		{"a go test step that reads its arguments with mapfile", "args=()\n          while IFS= read -r arg; do args+=(\"$arg\"); done <<< \"$list\"\n", "mapfile -t args <<< \"$list\"\n"},
		{"a VACUOUS_CHECK that is not here on ubuntu", "VACUOUS_CHECK: ${{ matrix.os == 'ubuntu-latest' &&", "VACUOUS_CHECK: ${{ matrix.os == 'windows-latest' &&"},
		{"a VACUOUS_CHECK of another text", "'here' || 'elsewhere' }}", "'here' || 'there' }}"},
		{"a SHARD that is not the matrix's on ubuntu", "          SHARD: ${{ ", "          SHARD: ${{ 'all' || "},
		{"from the test cache", "-shuffle=on -count=1 -timeout 15m \"${args[@]}\"", "-shuffle=on -timeout 15m \"${args[@]}\""},
		{"go test under a condition", "      - name: go test\n        id: test\n", "      - name: go test\n        if: matrix.os != 'ubuntu-latest'\n        id: test\n"},
		{"a -run in SHORT", stepEnv, strings.Replace(stepEnv, testShort, "-run=TestX", 1)},
		{"GOFLAGS on the step", stepEnv, stepEnv + "          GOFLAGS: -run=TestX\n"},
		{"GOFLAGS on the test job", jobKey, "    env:\n      GOFLAGS: -run=TestX\n" + jobKey},
		{"GOFLAGS on the workflow", "\njobs:\n", "\nenv:\n  GOFLAGS: -run=TestX\njobs:\n"},
		{"a drain with no ubuntu leg", `|| '["ubuntu-latest"]') }}`, `|| '["windows-latest"]') }}`},
	} {
		planted := strings.Replace(workflow, p.from, p.to, 1)
		if planted == workflow {
			t.Errorf("%s: the plant changed nothing; test.yml's text moved under it", p.name)
			continue
		}
		if len(testProvesProblems(t, planted, journeys, es)) == 0 {
			t.Errorf("%s: planted, and the check found nothing", p.name)
		}
	}
	short := maps.Clone(journeys)
	short["internal/journeys/planted_test.go"] = "if testing.Short() {"
	if len(testProvesProblems(t, workflow, short, es)) == 0 {
		t.Error("a journey that reads testing.Short: planted, and the check found nothing")
	}
}

// landingWant is what LANDING_FULL must hold: full's members but landingLeftOut, with vet as its landingVetHalves and
// explorer-test as its landingExplorerHalves. full's members are the deps of push-checks, full-checks and full-members,
// read from taskfile, the Taskfile's text, so a member full gains is one the landing gains.
func landingWant(t *testing.T, taskfile string) []string {
	t.Helper()
	var want []string
	for _, name := range slices.Concat(callsIn(sectionOf(t, taskfile, "push-checks")), callsIn(sectionOf(t, taskfile, "full-checks")), callsIn(sectionOf(t, taskfile, "full-members"))) {
		switch {
		case name == "push-checks" || name == "full-checks" || slices.Contains(landingLeftOut(), name):
		case name == "vet":
			for _, h := range landingVetHalves() {
				want = append(want, h.task)
			}
		case name == "explorer-test":
			for _, h := range landingExplorerHalves() {
				want = append(want, h.task)
			}
		default:
			want = append(want, name)
		}
	}
	return want
}

// landingFullProblems holds test.yml's landing groups to the Taskfile's LANDING_FULL, and LANDING_FULL to
// landingWant, with vetHalvesStandForVet and explorerHalvesStandForExplorerTest holding the halves to what they stand
// for, so a member full gains is one the landing
// gains or this is red. The matrix is a list of groups alone, each a name and its members as task:timeout words, so
// no axis multiplies a job and no exclude drops one; at most landingGroupsAtMost of them, each named once; and the
// groups' union is LANDING_FULL, no member in two groups and none in none. Each member of LANDING_FULL is a task
// landing members can start from a command line, none internal, as go-task refuses one. Fail-fast is off, so one red
// group cancels none of the others; the job runs landingRun with the members from the matrix; and landing-group holds
// landingGroupChecks. taskfile and workflow are the two files' texts.
func landingFullProblems(t *testing.T, taskfile, workflow string) []string {
	t.Helper()
	var tf struct {
		Vars map[string]json.RawMessage `json:"vars"`
	}
	ciDocInto(t, taskfile, &tf)
	var wf struct {
		Jobs struct {
			Landing struct {
				Strategy struct {
					FailFast *bool                      `json:"fail-fast"`
					Matrix   map[string]json.RawMessage `json:"matrix"`
				} `json:"strategy"`
				Steps []ciStep `json:"steps"`
			} `json:"landing"`
		} `json:"jobs"`
	}
	ciDocInto(t, workflow, &wf)
	var out []string
	var full string
	if err := json.Unmarshal(tf.Vars["LANDING_FULL"], &full); err != nil {
		out = append(out, "the Taskfile has no LANDING_FULL list of names")
	}
	list := strings.Fields(full)
	job := wf.Jobs.Landing
	var groups []map[string]string
	include, ok := job.Strategy.Matrix["include"]
	switch {
	case !ok || len(job.Strategy.Matrix) != 1:
		out = append(out, fmt.Sprintf("landing's matrix has %d keys, want include alone: an axis multiplies the groups' jobs, and an exclude drops one", len(job.Strategy.Matrix)))
	default:
		if err := json.Unmarshal(include, &groups); err != nil {
			out = append(out, "landing's matrix include is not a list of groups: "+err.Error())
		}
	}
	if len(groups) > landingGroupsAtMost {
		out = append(out, fmt.Sprintf("landing has %d groups, want at most %d: each job pays the whole setup", len(groups), landingGroupsAtMost))
	}
	var names, grouped []string
	for i, g := range groups {
		if len(g) != 2 || g["group"] == "" || g["members"] == "" {
			out = append(out, fmt.Sprintf("landing's group %d is %v, want a group name and its members alone", i, g))
		}
		names = append(names, g["group"])
		for word := range strings.FieldsSeq(g["members"]) {
			name, limit, _ := strings.Cut(word, ":")
			if d, err := time.ParseDuration(limit); err != nil || d <= 0 {
				out = append(out, fmt.Sprintf("landing's group %s holds %q, want task:timeout, as landing members reads it", g["group"], word))
			}
			grouped = append(grouped, name)
		}
	}
	if job.Strategy.FailFast == nil || *job.Strategy.FailFast {
		out = append(out, "landing's fail-fast is not false: one red group would cancel the others, and the run would name one red")
	}
	want := landingWant(t, taskfile)
	out = append(out, vetHalvesStandForVet(t, taskfile)...)
	out = append(out, explorerHalvesStandForExplorerTest(t, taskfile)...)
	for what, names := range map[string][]string{"landing's groups": grouped, "LANDING_FULL": list, "landing's group names": names} {
		sorted := slices.Sorted(slices.Values(names))
		if len(slices.Compact(slices.Clone(sorted))) != len(sorted) {
			out = append(out, what+" hold a name twice: a member in two groups runs twice")
		}
	}
	if !sameMembers(grouped, list) {
		out = append(out, fmt.Sprintf("landing's groups hold %v, not LANDING_FULL %v", grouped, list))
	}
	if !sameMembers(list, want) {
		out = append(out, fmt.Sprintf("LANDING_FULL %v is not full's members but %v: %v", list, landingLeftOut(), want))
	}
	var runs []string
	for _, s := range job.Steps {
		if strings.Contains(s.Run, "landing") {
			runs = append(runs, s.Run)
			if s.Env["MEMBERS"] != "${{ matrix.members }}" {
				out = append(out, fmt.Sprintf("landing's run step gives MEMBERS %q, want ${{ matrix.members }}", s.Env["MEMBERS"]))
			}
		}
	}
	if len(runs) != 1 || strings.TrimSpace(runs[0]) != landingRun {
		out = append(out, fmt.Sprintf("landing runs %q, want the one run\n%s", runs, landingRun))
	}
	out = append(out, unstartableMembers(taskfile, list)...)
	group := sectionOf(t, taskfile, "landing-group")
	for _, s := range landingGroupChecks() {
		if !strings.Contains(group, s) {
			out = append(out, fmt.Sprintf("task landing-group does not hold %s", s))
		}
	}
	return out
}

// sameMembers says a and b hold the same names, in any order.
func sameMembers(a, b []string) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

// Landing leaves out test, and so the journeys, because the test job proves them: LANDING_FULL holds no test.
// TestTheLandingRunsLandingFullInAtMostSixGroups holds CI's landing to at most six ubuntu jobs whose groups hold each
// member of LANDING_FULL once, and LANDING_FULL to full but test, journeys-smoke and journeys-goldens, with vet and
// explorer-test each as its two halves. Planted: a member gone from its group, one the list does not hold, one in two
// groups, a seventh group, an axis, fail-fast on, the members spliced into the script, a member with no timeout, test
// on both lists, landing-goldens back on both, vet gone from both, a vet half gone from both, vet whole on both in
// place of its halves or beside them, a vet half that vets a system fewer or one twice, over the other half's list,
// through another task or with a command of its own, vet over fewer systems than CROSS, explorer-test whole on both in
// place of its halves or beside them, an explorer half gone from both, an explorer half with the other's shard or with
// a command of its own, explorer-test ignoring SHARD, no global SHARD or one that shards, a member full gains that
// neither holds, a member internal, as commit-checks was, landing-group with no LANDING_FULL check, landing-group
// handing the members or the base to the shell unquoted, its LANDING_FULL check refusing nothing, its whole-run check
// made to pass, and a build before its checks. Risk: a drain lands with a member of full that no landing ran, or one
// red on every landing, a matrix entry that starts a task of its own choosing, or a tier that runs part of the
// explorer's vitest files because the environment set SHARD.
func TestTheLandingRunsLandingFullInAtMostSixGroups(t *testing.T) {
	t.Parallel()
	taskfile, workflow := read(t, "Taskfile.yml"), read(t, ".github/workflows/test.yml")
	for _, p := range landingFullProblems(t, taskfile, workflow) {
		t.Error(p)
	}
	const (
		axis     = "      fail-fast: false\n      matrix:\n        include:\n"
		vet      = "            members: vet-linux:20m vuln:15m\n"
		vetOther = "            members: vet-other:20m build:20m subset-build:20m wide-packages:20m\n"
		lint     = "            members: lint:30m explorer-typecheck:10m explorer-lint:10m\n"
		explorer = "          - group: explorer-a\n            members: explorer-test-a:30m\n          - group: explorer-b\n            members: explorer-test-b:30m\n"
		halves   = " explorer-test-a explorer-test-b\n"
		tail     = "\n    subset-build\n"
	)
	group, whole, other := sectionOf(t, taskfile, "landing-group"), sectionOf(t, taskfile, "vet"), sectionOf(t, taskfile, "vet-other")
	explorerB := sectionOf(t, taskfile, "explorer-test-b")
	plants := []struct {
		name               string
		taskfile, workflow string
	}{
		{"a member gone from its group", taskfile, strings.Replace(workflow, vet, "            members: vet-linux:20m\n", 1)},
		{"a member the list does not hold", taskfile, strings.Replace(workflow, vetOther, strings.TrimSuffix(vetOther, "\n")+" leak:5m\n", 1)},
		{"a member in two groups", taskfile, strings.Replace(workflow, lint, strings.TrimSuffix(lint, "\n")+" vet-linux:20m\n", 1)},
		{"a seventh group", taskfile, strings.Replace(workflow, vet, "            members: vet-linux:20m\n          - group: vuln\n            members: vuln:15m\n", 1)},
		{"an axis", taskfile, strings.Replace(workflow, axis, "      fail-fast: false\n      matrix:\n        os: [ubuntu-latest, ubuntu-24.04]\n        include:\n", 1)},
		{"fail-fast on", taskfile, strings.Replace(workflow, axis, "      fail-fast: true\n      matrix:\n        include:\n", 1)},
		{"the members spliced into the script", taskfile, strings.Replace(workflow, `MEMBERS="$MEMBERS"`, `MEMBERS="${{ matrix.members }}"`, 1)},
		{"a member with no timeout", taskfile, strings.Replace(workflow, vet, "            members: vet-linux vuln:15m\n", 1)},
		{"test on both lists", strings.Replace(taskfile, tail, "\n    subset-build test\n", 1), strings.Replace(workflow, vetOther, strings.TrimSuffix(vetOther, "\n")+" test:30m\n", 1)},
		{"landing-goldens back on both", strings.Replace(taskfile, tail, "\n    subset-build landing-goldens\n", 1), strings.Replace(workflow, vetOther, strings.TrimSuffix(vetOther, "\n")+" landing-goldens:15m\n", 1)},
		{"vet gone from both", strings.Replace(taskfile, " secrets vet-linux vet-other gate-lists ", " secrets gate-lists ", 1), strings.Replace(strings.Replace(workflow, vet, "            members: vuln:15m\n", 1), vetOther, strings.Replace(vetOther, "vet-other:20m ", "", 1), 1)},
		{"a vet half gone from both", strings.Replace(taskfile, " vet-linux vet-other ", " vet-linux ", 1), strings.Replace(workflow, vetOther, strings.Replace(vetOther, "vet-other:20m ", "", 1), 1)},
		{"vet whole on both in place of its halves", strings.Replace(taskfile, " vet-linux vet-other ", " vet ", 1), strings.Replace(strings.Replace(workflow, vet, "            members: vet:20m vuln:15m\n", 1), vetOther, strings.Replace(vetOther, "vet-other:20m ", "", 1), 1)},
		{"vet whole on both beside its halves", strings.Replace(taskfile, " vet-linux vet-other ", " vet vet-linux vet-other ", 1), strings.Replace(workflow, vet, "            members: vet:20m vet-linux:20m vuln:15m\n", 1)},
		{"a vet half that vets a system fewer", strings.Replace(taskfile, "  VET_OTHER: [darwin/arm64, windows/amd64]\n", "  VET_OTHER: [darwin/arm64]\n", 1), workflow},
		{"a vet half that vets a system twice", strings.Replace(taskfile, "  VET_LINUX: [linux/amd64, linux/arm64, freebsd/amd64]\n", "  VET_LINUX: [linux/amd64, linux/arm64, freebsd/amd64, darwin/arm64]\n", 1), workflow},
		{"a vet half over another list", strings.Replace(taskfile, other, strings.Replace(other, "{ref: .VET_OTHER}", "{ref: .VET_LINUX}", 1), 1), workflow},
		{"a vet half that runs another task", strings.Replace(taskfile, other, strings.Replace(other, "      - task: vet-system\n", "      - task: vuln-system\n", 1), 1), workflow},
		{"a vet half that also runs a command", strings.Replace(taskfile, other, other+"    cmds:\n      - cmd: \"true\"\n", 1), workflow},
		{"vet over fewer systems than CROSS", strings.Replace(taskfile, whole, strings.Replace(whole, "{ref: .CROSS}", "{ref: .VET_LINUX}", 1), 1), workflow},
		{"explorer-test whole on both in place of its halves", strings.Replace(taskfile, halves, " explorer-test\n", 1), strings.Replace(workflow, explorer, "          - group: explorer\n            members: explorer-test:30m\n", 1)},
		{"explorer-test whole on both beside its halves", strings.Replace(taskfile, halves, " explorer-test"+halves, 1), strings.Replace(workflow, "members: explorer-test-a:30m\n", "members: explorer-test:30m explorer-test-a:30m\n", 1)},
		{"an explorer half gone from both", strings.Replace(taskfile, halves, " explorer-test-a\n", 1), strings.Replace(workflow, explorer, "          - group: explorer-a\n            members: explorer-test-a:30m\n", 1)},
		{"an explorer half with the other's shard", strings.Replace(taskfile, explorerB, strings.Replace(explorerB, `SHARD: "2/2"`, `SHARD: "1/2"`, 1), 1), workflow},
		{"an explorer half that also runs a command", strings.Replace(taskfile, explorerB, explorerB+"    cmds:\n      - cmd: \"true\"\n", 1), workflow},
		{"explorer-test ignoring SHARD", strings.Replace(taskfile, explorerShardRun, "-- run test'", 1), workflow},
		{"no global SHARD", strings.Replace(taskfile, explorerShardOff, "\n", 1), workflow},
		{"a global SHARD that shards", strings.Replace(taskfile, explorerShardOff, "\n  SHARD: \"1/4\"\n", 1), workflow},
		{"a member full gains that neither holds", strings.Replace(taskfile, "  full-checks:\n    internal: true\n    deps:\n", "  full-checks:\n    internal: true\n    deps:\n      - task: names\n", 1), workflow},
		{"a member internal, as commit-checks was", strings.Replace(taskfile, "\n  commit-checks:\n", "\n  commit-checks:\n    internal: true\n", 1), workflow},
		{"landing-group with no LANDING_FULL check", strings.Replace(taskfile, `(splitList " " $.LANDING_FULL)`, `(splitList " " $.CROSS)`, 1), workflow},
		{"landing-group handing the shell its members", strings.Replace(taskfile, `{{range splitList " " .MEMBERS}} {{shellQuote .}}{{end}}'`, ` {{.MEMBERS}}'`, 1), workflow},
		{"landing-group handing the shell its base", strings.Replace(taskfile, group, strings.Replace(group, `default "main" | shellQuote}}`, `default "main"}}`, 1), 1), workflow},
		{"landing-group's LANDING_FULL check refusing nothing", strings.Replace(taskfile, group, strings.Replace(group, `{{.LANDING_FULL}}" >&2; exit 1; }'`, `{{.LANDING_FULL}}" >&2; }'`, 1), 1), workflow},
		{"landing-group's whole-run check gone", strings.Replace(taskfile, group, strings.Replace(group, "      - cmd: '[ \"{{.SKIP_UNCHANGED}}\" = 0 ]", "      - cmd: '[ \"{{.SKIP_UNCHANGED}}\" = 0 ] || [ 1 ]", 1), 1), workflow},
		{"landing-group building before its checks", strings.Replace(taskfile, group, strings.Replace(group, "    cmds:\n", "    cmds:\n      - task: gate-build\n        timeout: 5m\n", 1), 1), workflow},
	}
	for _, p := range plants {
		if p.taskfile == taskfile && p.workflow == workflow {
			t.Errorf("%s: the plant changed nothing; the files' text moved under it", p.name)
			continue
		}
		if len(landingFullProblems(t, p.taskfile, p.workflow)) == 0 {
			t.Errorf("%s: planted, and the check found nothing", p.name)
		}
	}
}
