package internal

import (
	"encoding/json"
	"maps"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

const longRunsFile = ".github/workflows/long-runs.yml"

// longRuns is the part of long-runs.yml the nightly's promises rest on.
type longRuns struct {
	On struct {
		Schedule []struct {
			Cron string `json:"cron"`
		} `json:"schedule"`
		Dispatch struct {
			Inputs map[string]struct {
				Type    string `json:"type"`
				Default any    `json:"default"`
			} `json:"inputs"`
		} `json:"workflow_dispatch"`
	} `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		Name        string            `json:"name"`
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		With        ciTexts           `json:"with"`
		Needs       []string          `json:"needs"`
		Permissions map[string]string `json:"permissions"`
	} `json:"jobs"`
}

// releaseRowSystems is where the nightly runs each release row, by task: seven parts of the tier on Linux, Windows
// and the Apple-silicon macOS pool (never the Intel pool), and the scan of the whole history and the crash injection on Linux alone. An entry with no systems
// runs on ubuntu-latest alone, so a row that loses its systems silently drops its part from Windows and macOS.
func releaseRowSystems() map[string][]string {
	three := []string{"ubuntu-latest", "windows-latest", "macos-latest"}
	return map[string][]string{"ci-release-tests": three, "ci-release-gragas": three, "ci-release-gragas2": three, "ci-release-root": three, "ci-release-heavy": three, "ci-release-commands": three, "ci-release-checks": three, "ci-release-secrets": nil, "ci-release-crash": nil}
}

// releasePartNames are the parts of the release tier: release-<name>-part in the Taskfile, ci-release-<name> in the night.
func releasePartNames() []string {
	return []string{"tests", "gragas", "gragas2", "root", "heavy", "commands", "checks", "secrets", "crash"}
}

// nightlyEntries are the extra-checks entries of the nightly call of a long-runs.yml.
func nightlyEntries(t *testing.T, doc string) []extraCheck {
	t.Helper()
	var f struct {
		Jobs map[string]struct {
			With map[string]json.RawMessage `json:"with"`
		} `json:"jobs"`
	}
	ciDocInto(t, doc, &f)
	raw := f.Jobs["nightly"].With["extra-checks"]
	var text string
	if json.Unmarshal(raw, &text) == nil {
		raw = json.RawMessage(text)
	}
	var entries []extraCheck
	if err := json.Unmarshal(raw, &entries); err != nil {
		t.Fatalf("the nightly's extra-checks is not a list of entries: %v", err)
	}
	return entries
}

// releaseRowProblems is what is wrong with the nightly's release rows: a row missing or given twice, and a row that does not run on
// exactly the systems of releaseRowSystems, so the release tier runs nowhere, on Linux alone, or on the Intel pool.
func releaseRowProblems(entries []extraCheck) []string {
	var out []string
	want := releaseRowSystems()
	for _, task := range slices.Sorted(maps.Keys(want)) {
		var found []extraCheck
		for _, e := range entries {
			if e.Task == task {
				found = append(found, e)
			}
		}
		if len(found) != 1 {
			out = append(out, "it has "+strconv.Itoa(len(found))+" extra checks "+task+", not one, so the release tier or its dry run runs nowhere or twice")
			continue
		}
		got := slices.Clone(found[0].Systems)
		slices.Sort(got)
		w := slices.Clone(want[task])
		slices.Sort(w)
		if !slices.Equal(got, w) {
			out = append(out, task+" runs on "+strings.Join(found[0].Systems, ", ")+" (none: Linux alone), not on "+strings.Join(want[task], ", ")+" (none: Linux alone)")
		}
	}
	return out
}

// releaseTfTask is a Taskfile task as far as its members go: the tasks its cmds and deps name.
type releaseTfTask struct {
	Cmds []json.RawMessage `json:"cmds"`
	Deps []json.RawMessage `json:"deps"`
	Run  string            `json:"run"`
}

// releaseLeaves are the tasks release-body, or one part of the tier, runs: the lists named in lists are expanded into their members.
func releaseLeaves(tasks map[string]releaseTfTask, name string, lists map[string]bool) map[string]int {
	out := map[string]int{}
	var walk func(n string)
	walk = func(n string) {
		for _, raw := range append(slices.Clone(tasks[n].Cmds), tasks[n].Deps...) {
			var ref struct {
				Task string `json:"task"`
			}
			if json.Unmarshal(raw, &ref) != nil || ref.Task == "" {
				continue
			}
			if lists[ref.Task] {
				walk(ref.Task)
			} else {
				out[ref.Task]++
			}
		}
	}
	walk(name)
	return out
}

// releaseShares are the tasks that run test-uncached's packages in the parts: all but cmd/gragas, internal/core/api,
// internal/host/git and ./internal; half of cmd/gragas and internal/core/api; the other half and internal/host/git; and
// ./internal.
func releaseShares() []string {
	return []string{"test-uncached-apart", "test-uncached-gragas", "test-uncached-gragas2", "test-uncached-root"}
}

// apartTimeout is the task timeout of test-uncached-apart, the one share with a time of its own: ci-release-tests
// gives it test limits above test-uncached's time.
const apartTimeout = "55m"

// releaseSharesProblems is what is wrong with the shares against test-uncached: every command of theirs must be its
// command and its time, apartTimeout for test-uncached-apart, with only the packages changed, so the parts test what a
// person's release tests and under the same flags. A share of two runs them one after the other, cmd/gragas first: side by side, or beside the
// rest, internal/core/api outran its own test's two minutes under -race, and a git call of internal/host/git the
// product's 10 s. The two halves of cmd/gragas are -skip and -run of one pattern, so each test is in one of them.
func releaseSharesProblems(tasks map[string]releaseTfTask) []string {
	type line struct {
		Cmd     string `json:"cmd"`
		Timeout string `json:"timeout"`
	}
	lines := func(name string) []line {
		if len(tasks[name].Deps) != 0 {
			return nil
		}
		var out []line
		for _, raw := range tasks[name].Cmds {
			var l line
			if json.Unmarshal(raw, &l) != nil {
				return nil
			}
			out = append(out, l)
		}
		return out
	}
	const rest = "$({{.TOOLS}}/hatch{{exeExt}} tests packages {{.HEAVY}})"
	whole := lines("test-uncached")
	if len(whole) != 1 || !strings.Contains(whole[0].Cmd, rest) {
		return []string{"test-uncached is not one command over every package but the heavy ones"}
	}
	var out []string
	for name, runs := range map[string][]string{
		"test-uncached-apart":   {strings.Replace(rest, "{{.HEAVY}}", "{{.HEAVY}} {{.GRAGAS_CMD}} {{.CORE_API}} {{.GIT_PKG}} {{.ROOT_PKG}}", 1)},
		"test-uncached-gragas":  {"-skip '{{.GRAGAS_HALF}}' {{.GRAGAS_CMD}}", "{{.CORE_API}}"},
		"test-uncached-gragas2": {"-run '{{.GRAGAS_HALF}}' {{.GRAGAS_CMD}}", "{{.GIT_PKG}}"},
		"test-uncached-root":    {"{{.ROOT_PKG}}"},
	} {
		timeout := whole[0].Timeout
		if name == "test-uncached-apart" {
			timeout = apartTimeout
		}
		want := make([]line, len(runs))
		for i, packages := range runs {
			want[i] = line{Cmd: strings.Replace(whole[0].Cmd, rest, packages, 1), Timeout: timeout}
		}
		if !slices.Equal(lines(name), want) {
			out = append(out, name+" is not test-uncached's command over "+strings.Join(runs, ", then ")+", with a timeout of "+timeout)
		}
	}
	return out
}

// releasePartsProblems is what is wrong with the parts of the release tier against release-body, which a person's release runs whole:
// a task of release-body that no part runs, one a part runs that release-body does not (gate-build, which a part builds the
// gate with, aside), and a member of release-members that the parts do not run exactly once; test-uncached stands for its
// shares, each run once. Without it a member added to release-members and to no part drops out of the night, red nowhere.
func releasePartsProblems(tasks map[string]releaseTfTask) []string {
	var out []string
	lists := map[string]bool{"release-members": true, "release-tests-members": true, "release-checks-members": true, "test-heavy": true}
	body := releaseLeaves(tasks, "release-body", lists)
	// the crash injection is release-recipe's own step, after the tier: a person's release runs it, so a part must too
	if releaseLeaves(tasks, "release-recipe", nil)["crash"] > 0 {
		body["crash"]++
	}
	parts := map[string]map[string]int{}
	for _, short := range releasePartNames() {
		name := "release-" + short + "-part"
		parts[name] = releaseLeaves(tasks, name, lists)
		delete(parts[name], "gate-build")
	}
	out = append(out, releaseSharesProblems(tasks)...)
	every := true
	for _, share := range releaseShares() {
		n := 0
		for name := range parts {
			n += parts[name][share]
			delete(parts[name], share)
		}
		every = every && n > 0
		if n != 1 {
			out = append(out, share+" is run "+strconv.Itoa(n)+" times by the parts, not 1")
		}
	}
	// module-verify is full-checks' own, called ahead of it by the checks part alone: it runs once either way (run: once)
	delete(parts["release-checks-part"], "module-verify")
	for name := range parts {
		if every && name == "release-tests-part" {
			parts[name]["test-uncached"]++
		}
		for task := range parts[name] {
			if body[task] == 0 {
				out = append(out, task+" is run by "+name+" but not by release-body")
			}
		}
	}
	runs := func(task string) (n int) {
		for _, got := range parts {
			n += got[task]
		}
		return n
	}
	for task := range body {
		if runs(task) == 0 {
			out = append(out, task+" is run by release-body but by no part of the tier")
		}
	}
	for task := range releaseLeaves(tasks, "release-members", lists) {
		if n := runs(task); n != 1 {
			out = append(out, "member "+task+" of release-members is run "+strconv.Itoa(n)+" times by the parts, not 1")
		}
	}
	// a red member leaves the self-check's own line unreached: a defer ahead of the members runs it then
	deferred, alone := false, false
	for _, raw := range tasks["release-checks-part"].Cmds {
		var cmd struct {
			Defer string `json:"defer"`
			Task  string `json:"task"`
		}
		if json.Unmarshal(raw, &cmd) != nil {
			continue
		}
		deferred = deferred || cmd.Defer == "{{if .EXIT_CODE}}{{.GATE}} self-check{{end}}"
		alone = alone || cmd.Task == "module-verify"
		if cmd.Task == "release-checks-members" {
			break
		}
	}
	if !deferred {
		out = append(out, "release-checks-part does not defer the self-check ahead of its members, so a red member leaves it unrun")
	}
	if !alone {
		out = append(out, "release-checks-part does not run module-verify by itself ahead of its members")
	}
	if tasks["module-verify"].Run != "once" {
		out = append(out, "module-verify is not run: once, so it runs again beside the journeys")
	}
	slices.Sort(out)
	return out
}

// releaseCallLimitProblems is what is wrong with how the ci-release* tasks hold CI's call limit: each sets CALL_LIMIT on the task and
// hands it to gate/ci-release.sh as its third argument, and the script runs the tier with that argument, not a limit of its own.
// callLimitTaskfileProblems reads only the whole tier's call (`{{.TASK_EXE}} release`); the parts name no task it knows.
func releaseCallLimitProblems(taskfile, script string) []string {
	var out []string
	tasks := callLimitTasks(taskfile)
	for _, short := range releasePartNames() {
		name := "ci-release-" + short
		lines := tasks[name]
		if !strings.Contains(script, "  "+short+") target=release-"+short+"-part ;;\n") {
			out = append(out, "gate/ci-release.sh does not run release-"+short+"-part for "+short)
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "{{.TASK_EXE}} "+short+" CALL_LIMIT=") }) {
			out = append(out, "task "+name+" does not run its own part, "+short)
		}
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, "CALL_LIMIT: "+ciCallLimit) }) {
			out = append(out, "task "+name+" does not set CALL_LIMIT: "+ciCallLimit)
		}
		if !slices.ContainsFunc(lines, func(l string) bool {
			return strings.Contains(l, "gate/ci-release.sh") && strings.Contains(l, callLimitForward)
		}) {
			out = append(out, "task "+name+" does not hand"+callLimitForward+" to gate/ci-release.sh")
		}
	}
	if !strings.Contains(script, `NAMES_NOT_ASKED=1 "$limit"`) || strings.Contains(script, "CALL_LIMIT=4m0s") {
		out = append(out, "gate/ci-release.sh does not run the tier with the CALL_LIMIT it is given, or sets one of its own")
	}
	return out
}

// scanOnlyProblems is what is wrong with the dispatch that runs the scan alone: the input scan is not a boolean that is
// off by default; the job nightly, whose "nightly / deps" the release reads, has an if, or does not hand the input to
// go-nightly's scan-only; release-dry-run is not skipped by it; the scan reads less than the three systems; or another
// job takes the name nightly.
func scanOnlyProblems(w longRuns) []string {
	var out []string
	if in, ok := w.On.Dispatch.Inputs["scan"]; !ok || in.Type != "boolean" || in.Default != false {
		out = append(out, "the dispatch has no boolean input scan that is off by default")
	}
	night := w.Jobs["nightly"]
	if night.If != "" {
		out = append(out, "job nightly may leave the scan or the night out: its if is "+strconv.Quote(night.If))
	}
	if night.With["scan-only"] != "${{ inputs.scan }}" {
		out = append(out, "job nightly does not set scan-only to the input scan alone")
	}
	if night.Name != "" && night.Name != "nightly" {
		out = append(out, "job nightly is named "+night.Name+", not nightly")
	}
	if got := w.Jobs["release-dry-run"].If; got != "${{ !inputs.scan }}" {
		out = append(out, "job release-dry-run is not skipped by the input scan: its if is "+strconv.Quote(got))
	}
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		if name != "nightly" && w.Jobs[name].Name == "nightly" {
			out = append(out, "job "+name+" is named nightly, so the release may read it for the scan")
		}
	}
	var systems []string
	err := json.Unmarshal([]byte(night.With["vuln-goos"]), &systems)
	slices.Sort(systems)
	if err != nil || !slices.Equal(systems, []string{"darwin", "linux", "windows"}) {
		out = append(out, "job nightly does not scan linux, darwin and windows")
	}
	slices.Sort(out)
	return out
}

var nightlyCall = regexp.MustCompile(`^birdtable/ci/\.github/workflows/go-nightly\.yml@main$`)

// longRunsProblems is what is wrong with the text of a long-runs.yml: a schedule on the hour, a call that is
// not go-nightly at main or whose job is not named nightly (the name the release's vulnerability read
// takes, "nightly / deps"), a dry run not given attest, a job the report does not read, or a token with more than
// its job needs.
func longRunsProblems(w longRuns) []string {
	var out []string
	if len(w.On.Schedule) != 1 {
		out = append(out, "it has not exactly one schedule")
	} else if fields := strings.Fields(w.On.Schedule[0].Cron); len(fields) != 5 || fields[0] == "0" || fields[0] == "00" || strings.ContainsAny(fields[0], "*,/-") {
		out = append(out, "its cron minute is not one fixed minute off the hour: "+w.On.Schedule[0].Cron)
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, "the workflow's permissions are not contents: read alone")
	}
	if nightly, ok := w.Jobs["nightly"]; !ok {
		out = append(out, "it has no job named nightly, so the release's vulnerability read finds no job \"nightly / deps\"")
	} else if !nightlyCall.MatchString(nightly.Uses) {
		out = append(out, "job nightly does not call birdtable/ci's go-nightly.yml at main: "+nightly.Uses)
	}
	if got := w.Jobs["release-dry-run"].With["attest"]; got != "true" {
		out = append(out, "job release-dry-run does not give go-release attest true, as the tag's run does: it gives "+strconv.Quote(got))
	}
	report, ok := w.Jobs["report"]
	if !ok {
		out = append(out, "it has no report job, so no red reaches the standing issue")
	}
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		job := w.Jobs[name]
		want := map[string]string{"contents": "read", "actions": "read"}
		switch name {
		case "report":
			want = map[string]string{"issues": "write", "actions": "write"}
		case "release-dry-run":
			// A called workflow may not hold more than its caller, so the dry run's call holds what every call of go-release
			// does; it publishes nothing (guard's publish is false).
			want = releaseRights()
		}
		if !maps.Equal(job.Permissions, want) {
			out = append(out, "job "+name+" has permissions "+strings.Join(slices.Sorted(maps.Keys(job.Permissions)), ",")+", not the ones it needs")
		}
		if name != "report" && !slices.Contains(report.Needs, name) {
			out = append(out, "the report does not read job "+name+", so its red is never reported")
		}
	}
	if ok && !strings.Contains(report.If, "github.event_name == 'schedule'") {
		out = append(out, "job report runs off the nightly: a dispatch or a label run comments on the standing issue")
	}
	return out
}

// TestAScanDispatchRunsTheScanAndNothingElseRunsLess holds the dispatch with scan on: the job nightly runs scan-only and
// gives "nightly / deps" for all three systems, and a schedule or a plain dispatch still runs the whole night. Risk: a tag that waits for a
// whole night to be scanned, or an input that switches off the night or part of the scan.
func TestAScanDispatchRunsTheScanAndNothingElseRunsLess(t *testing.T) {
	t.Parallel()
	var w longRuns
	workflowInto(t, longRunsFile, &w)
	for _, p := range scanOnlyProblems(w) {
		t.Error(p)
	}
	text := read(t, longRunsFile)
	const goos = `vuln-goos: '["linux", "darwin", "windows"]'`
	for _, plant := range []struct{ name, from, to string }{
		{"the input on by default", "default: false", "default: true"},
		{"the night skipped on a scan dispatch", "  nightly:\n", "  nightly:\n    if: ${{ !inputs.scan }}\n"},
		{"the input not handed on", "      scan-only: ${{ inputs.scan }}\n", ""},
		{"the night always scan-only", "scan-only: ${{ inputs.scan }}", "scan-only: true"},
		{"the dry run on a scan dispatch", "  release-dry-run:\n    if: ${{ !inputs.scan }}\n", "  release-dry-run:\n"},
		{"another job named nightly", "  report:\n", "  report:\n    name: nightly\n"},
		{"the night under another name", "  nightly:\n", "  nightly:\n    name: night\n"},
		{"the scan without windows", goos, `vuln-goos: '["linux", "darwin"]'`},
	} {
		if !strings.Contains(text, plant.from) {
			t.Fatalf("plant %q changes nothing: its text is gone from %s", plant.name, longRunsFile)
		}
		var pw longRuns
		ciDocInto(t, strings.Replace(text, plant.from, plant.to, 1), &pw)
		if len(scanOnlyProblems(pw))+len(longRunsProblems(pw)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// TestTheNightlyReportsAndKeepsItself holds long-runs.yml's promises (docs/checks.md, On demand): it runs off
// the hour, its call is go-nightly at main in a job named nightly, every job's result reaches the
// report, and only the report may write issues and actions (its keeper enables the workflow each night).
// Plants: a schedule on the hour, a call at a tag, the job renamed, a job the report leaves out, a write token
// on the call, a dry run with attest gone or off, and a report that runs on a dispatch.
func TestTheNightlyReportsAndKeepsItself(t *testing.T) {
	t.Parallel()
	var w longRuns
	workflowInto(t, longRunsFile, &w)
	for _, p := range longRunsProblems(w) {
		t.Error(p)
	}
	text := read(t, longRunsFile)
	for _, p := range releaseRowProblems(nightlyEntries(t, text)) {
		t.Errorf("%s: %s", longRunsFile, p)
	}
	for _, plant := range []struct{ name, from, to string }{
		{"a release row gone", `{"task": "ci-release-tests"`, `{"task": "ci-release-tests-gone"`},
		{"the tests part without its systems", `"ci-release-tests", "systems": ["ubuntu-latest", "windows-latest", "macos-latest"], `, `"ci-release-tests", `},
		{"the checks part on the Intel pool", `"ci-release-checks", "systems": ["ubuntu-latest", "windows-latest", "macos-latest"]`, `"ci-release-checks", "systems": ["ubuntu-latest", "windows-latest", "macos-latest", "macos-26-intel"]`},
		{"the history scan on Windows too", `{"task": "ci-release-secrets", "timeout": 60}`, `{"task": "ci-release-secrets", "systems": ["ubuntu-latest", "windows-latest"], "timeout": 60}`},
		{"a row given twice", `{"task": "ci-release-secrets", "timeout": 60}`, `{"task": "ci-release-secrets", "timeout": 60}, {"task": "ci-release-secrets", "timeout": 60}`},
	} {
		planted := strings.Replace(text, plant.from, plant.to, 1)
		if planted == text {
			t.Errorf("release row plant %q changes nothing: its text is gone from %s", plant.name, longRunsFile)
			continue
		}
		if len(releaseRowProblems(nightlyEntries(t, planted))) == 0 {
			t.Errorf("release row plant %q: judged sound", plant.name)
		}
	}
	for _, plant := range []struct{ name, from, to string }{
		{"on the hour", "cron: '17 2 * * *'", "cron: '0 2 * * *'"},
		{"a call at a tag", "go-nightly.yml@main", "go-nightly.yml@v1"},
		{"the job renamed", "  nightly:\n", "  night:\n"},
		{"a job the report leaves out", "needs: [nightly, release-dry-run]", "needs: [nightly]"},
		{"a write token on the call", "      contents: read\n      actions: read\n    uses:", "      contents: write\n      actions: read\n    uses:"},
		{"the dry run without id-token", "      id-token: write\n", ""},
		{"the dry run without attestations", "      attestations: write\n", ""},
		{"the dry run with one right more", "      attestations: write\n", "      attestations: write\n      packages: write\n"},
		{"id-token on the night", "      contents: read\n      actions: read\n    uses:", "      contents: read\n      actions: read\n      id-token: write\n    uses:"},
		{"the dry run without attest", "      attest: true\n", ""},
		{"the dry run with attest off", "      attest: true\n", "      attest: false\n"},
		{"attestations on the night", "      contents: read\n      actions: read\n    uses:", "      contents: read\n      actions: read\n      attestations: write\n    uses:"},
		{"attestations on the workflow", "permissions:\n  contents: read\n\njobs:", "permissions:\n  contents: read\n  attestations: write\n\njobs:"},
		{"a report that runs on a dispatch", "if: ${{ always() && github.event_name == 'schedule' }}", "if: ${{ always() }}"},
	} {
		planted := strings.Replace(text, plant.from, plant.to, 1)
		if planted == text {
			t.Errorf("plant %q changes nothing: its text is gone from %s", plant.name, longRunsFile)
			continue
		}
		var pw longRuns
		ciDocInto(t, planted, &pw)
		if len(longRunsProblems(pw)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

var measureRun = regexp.MustCompile(`cmd: go test \./cmd/gragas -run '\^(\w+)\$' -count=1 -v `)

// measureProblems is what is wrong with the way from the night to the timing of the store: the nightly's row, on Linux
// alone (no systems), and the target's section of the Taskfile, beside the test file that holds its test: go test
// passes when -run matches nothing, and the test measures nothing without its machine.
func measureProblems(entries []extraCheck, taskfile, tests string) []string {
	var out []string
	rows := 0
	for _, e := range entries {
		if e.Task == "ci-measure" && len(e.Systems) == 0 && string(e.Timeout) == "30" {
			rows++
		}
	}
	if rows != 1 {
		out = append(out, "the nightly has no one extra check ci-measure, on Linux alone, of 30 minutes")
	}
	_, section, _ := strings.Cut(taskfile, "\n  ci-measure:\n")
	section, _, _ = strings.Cut(section, "\n\n")
	if m := measureRun.FindStringSubmatch(section); m == nil || !strings.Contains(tests, "func "+m[1]+"(t *testing.T)") {
		out = append(out, "ci-measure runs no test that cmd/gragas/scale_test.go holds, alone and with -v")
	}
	if !strings.Contains(section, "GRAGAS_MEASURE_MACHINE: github-ubuntu-latest\n") {
		out = append(out, "ci-measure names no machine, so its test times nothing")
	}
	return out
}

// TestTheMeasureRunsTheTestThatTimesTheStore holds the night's row ci-measure to a test that exists and a machine that
// is named. Risk: a lost row, a renamed test or a lost variable leaves the night green with no figure.
func TestTheMeasureRunsTheTestThatTimesTheStore(t *testing.T) {
	t.Parallel()
	workflow, taskfile, tests := read(t, longRunsFile), read(t, "Taskfile.yml"), read(t, "cmd/gragas/scale_test.go")
	for _, p := range measureProblems(nightlyEntries(t, workflow), taskfile, tests) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, from, to string }{
		{"the row gone", `{"task": "ci-measure"`, `{"task": "ci-measure-gone"`},
		{"the row on Windows", `{"task": "ci-measure", `, `{"task": "ci-measure", "systems": ["windows-latest"], `},
		{"a test that is gone", "WithinItsFloors$", "WithinTheirFloors$"},
		{"no machine", "GRAGAS_MEASURE_MACHINE:", "GRAGAS_MACHINE:"},
	} {
		wf, tf := strings.Replace(workflow, plant.from, plant.to, 1), strings.Replace(taskfile, plant.from, plant.to, 1)
		if wf == workflow && tf == taskfile {
			t.Fatalf("plant %q changes nothing: its text is gone", plant.name)
		}
		if len(measureProblems(nightlyEntries(t, wf), tf, tests)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// longRunsBashProblems is what is wrong with the shell the Taskfile's ci-* targets assume: a macOS runner's
// /bin/bash is 3.2, so no script may use a builtin it lacks, mapfile or readarray.
func longRunsBashProblems(text string) []string {
	var out []string
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		for _, word := range []string{"mapfile", "readarray"} {
			if strings.Contains(trimmed, word+" ") {
				out = append(out, "line "+strconv.Itoa(i+1)+" uses "+word+", which bash 3.2 on macOS lacks: "+trimmed)
			}
		}
	}
	return out
}

// ciTargetsText is the text of the Taskfile's ci-* targets, the caller's extra checks that run the tests: from each
// name to the next task's.
func ciTargetsText(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, name := range taskNames(t) {
		if strings.HasPrefix(name, "ci-") || strings.HasPrefix(name, "named-") {
			b.WriteString(taskSection(t, name))
		}
	}
	return b.String()
}

// TestTheCITargetsRunOnMacOSBash: the Taskfile's ci-* targets, which run the tests of test.yml's extra checks
// (and on a Mac, a person's own run of the same), use no mapfile or readarray, since a macOS shell is bash 3.2 and
// go-task's interpreter has neither. Plant: the line that runs os-code, with a mapfile read in front of it.
func TestTheCITargetsRunOnMacOSBash(t *testing.T) {
	t.Parallel()
	text := ciTargetsText(t)
	if !strings.Contains(text, "- task: os-code") {
		t.Fatal("the Taskfile holds no ci target that runs the os-code task")
	}
	for _, p := range longRunsBashProblems(text) {
		t.Error(p)
	}
	planted := strings.Replace(text, "- task: os-code", "- task: os-code\n      - cmd: mapfile -t args <<< \"$list\"", 1)
	if len(longRunsBashProblems(planted)) == 0 {
		t.Error("a ci target that uses mapfile is judged sound")
	}
}

// The lines by which the prepare script names the rulebook release's folder, GRAGAS_DEV_RELEASES (docs/checks.md), under the runner
// account's Go path: the assignment, its export, which the tools task that places the release in the same step reads, and the
// write to $GITHUB_ENV, which the steps after it read.
const (
	releasesFolderLine   = `GRAGAS_DEV_RELEASES=$(go env GOPATH)/gragas-releases`
	releasesFolderExport = "export GRAGAS_DEV_RELEASES\n"
	releasesFolderEnv    = `echo "GRAGAS_DEV_RELEASES=$GRAGAS_DEV_RELEASES" >> "$GITHUB_ENV"`
)

// preparedReleasesFolderProblems is what is wrong with the prepare script's naming of the releases folder: it
// does not write releasesFolderLine, which the Windows legs of go-nightly's os-leg and go-lib's need, since the
// shared workflows run it before any test and hold no step of the repository's own.
func preparedReleasesFolderProblems(script string) []string {
	var out []string
	if !strings.Contains(script, releasesFolderLine) {
		out = append(out, "it does not write "+releasesFolderLine)
	}
	for _, need := range []string{releasesFolderExport, releasesFolderEnv} {
		if !strings.Contains(script, need) {
			out = append(out, "it does not hold "+strings.TrimSpace(need))
		}
	}
	if i, j := strings.Index(script, releasesFolderExport), strings.Index(script, `task$exe" tools`); i >= 0 && j >= 0 && i > j {
		out = append(out, "it exports the releases folder after the tools task, which places the release there")
	}
	return append(out, ownerProblems(script)...)
}

// ownerProblems is what is wrong with how the workflow text treats the runner's disk: a step that hands it to
// another owner, icacls /setowner.
func ownerProblems(text string) []string {
	if strings.Contains(text, "/setowner") {
		return []string{"it changes an owner on the runner's disk with icacls /setowner"}
	}
	return nil
}

// TestEveryWorkflowThatPlacesTheReleaseNamesItsFolder: gate/ci-prepare.sh, which test.yml's and long-runs.yml's shared calls run before the tests on every system,
// names it, and exports it, before its tools task, for the Windows legs whose checkout's volume root another account owns; none changes an owner on the runner's disk. Plants: the prepare script without the line, the export or the write to GITHUB_ENV, or
// with the export after the tools task, and test.yml with an icacls /setowner step back. Risk: pin-place refused on the
// Windows leg, or the trust walk's refusal answered by loosening the disk it walks.
func TestEveryWorkflowThatPlacesTheReleaseNamesItsFolder(t *testing.T) {
	t.Parallel()
	prepare := read(t, "gate/ci-prepare.sh")
	for _, p := range preparedReleasesFolderProblems(prepare) {
		t.Errorf("gate/ci-prepare.sh: %s", p)
	}
	test := read(t, ".github/workflows/test.yml")
	for _, name := range []string{".github/workflows/test.yml", longRunsFile} {
		for _, p := range ownerProblems(read(t, name)) {
			t.Errorf("%s: %s", name, p)
		}
	}
	plants := []struct {
		name, text, from, to string
		problems             func(string) []string
	}{
		{"the prepare script without the line", prepare, "gragas-releases", "releases", preparedReleasesFolderProblems},
		{"the prepare script without the export", prepare, "export GRAGAS_DEV_RELEASES\n", "", preparedReleasesFolderProblems},
		{"the prepare script without the write to GITHUB_ENV", prepare, "=$GRAGAS_DEV_RELEASES\"", "=$GRAGAS_DEV_RELEASES_\"", preparedReleasesFolderProblems},
		{"the prepare script with the line after the tools task", prepare, "tools NO_EXPLORER=\"$no_explorer\"\n", "tools NO_EXPLORER=\"$no_explorer\"\n" + releasesFolderExport, func(s string) []string {
			// the real export moved below the task: drop the first copy, keep the planted one
			return preparedReleasesFolderProblems(strings.Replace(s, releasesFolderExport, "", 1))
		}},
		{"test.yml with the volume owner back", test, "  verdict:\n", "  owner:\n    runs-on: windows-latest\n    steps:\n      - run: icacls . /setowner $env:USERNAME\n  verdict:\n", ownerProblems},
	}
	for _, p := range plants {
		planted := strings.Replace(p.text, p.from, p.to, 1)
		if planted == p.text {
			t.Fatalf("plant %q changes nothing", p.name)
		}
		if len(p.problems(planted)) == 0 {
			t.Errorf("plant %q is judged sound: the test reads nothing", p.name)
		}
	}
}

// TestTheReleaseTierPartsAreTheReleaseBody holds the parts the night's rows run to the whole tier a person's release
// runs: every task of release-body is run by a part, a part runs nothing release-body does not, each member of
// release-members is run by exactly one part, and test-uncached by three that share its packages, each run once. Plants: a member
// left out of each part, a member in two, a task only a part runs, the whole scan in a second part, the self-check left out, the
// packages the tests part leaves apart run by no part or by another name, internal/core/api run by no share, by two,
// or before cmd/gragas, and ./internal run by no part, by no share or by two. Risk: a member added to release-members and to no part,
// which the night then never runs.
func TestTheReleaseTierPartsAreTheReleaseBody(t *testing.T) {
	t.Parallel()
	taskfile := read(t, "Taskfile.yml")
	parse := func(text string) map[string]releaseTfTask {
		var tf struct {
			Tasks map[string]releaseTfTask `json:"tasks"`
		}
		ciDocInto(t, text, &tf)
		return tf.Tasks
	}
	for _, p := range releasePartsProblems(parse(taskfile)) {
		t.Error(p)
	}
	// The shares are held as written, with their variables unread: ROOT_PKG is read here, so that the root job tests
	// ./internal and not another package.
	if got := varLine(taskfile, "ROOT_PKG"); got != "github.com/birdtable/gragas/internal" {
		t.Errorf("ROOT_PKG is %q, not the module's ./internal", got)
	}
	// GIT_PKG likewise: the second half's job tests the adapter that the tests part leaves out.
	if got := varLine(taskfile, "GIT_PKG"); got != "github.com/birdtable/gragas/internal/host/git" {
		t.Errorf("GIT_PKG is %q, not the module's internal/host/git", got)
	}
	const testsMembers = "  release-tests-members:\n    internal: true\n    deps:\n      - task: test-uncached-apart\n      - task: gate-tests\n      - task: pty\n"
	const checksMembers = "  release-checks-members:\n    internal: true\n    deps:\n      - task: push-checks\n        vars: {SKIP_UNCHANGED: \"0\"}\n      - task: full-checks\n        vars: {SKIP_UNCHANGED: \"0\"}\n      - task: names\n"
	const run = "      - cmd: |\n          {{.TOOLS}}/hatch{{exeExt}} tests {{.HATCH_TESTS_FLAGS}} -- -race -shuffle=on -count=1 -timeout {{.TEST_TIMEOUT}} \\\n            "
	const gragasRun, apiRun = run + "-skip '{{.GRAGAS_HALF}}' {{.GRAGAS_CMD}}\n        timeout: 30m\n", run + "{{.CORE_API}}\n        timeout: 30m\n"
	const halfRun, gitRun = run + "-run '{{.GRAGAS_HALF}}' {{.GRAGAS_CMD}}\n        timeout: 30m\n", run + "{{.GIT_PKG}}\n        timeout: 30m\n"
	const rootRun = run + "{{.ROOT_PKG}}\n        timeout: 30m\n"
	const apartPackages = "tests packages {{.HEAVY}} {{.GRAGAS_CMD}} {{.CORE_API}} {{.GIT_PKG}} {{.ROOT_PKG}}"
	for _, plant := range []struct{ name, from, to string }{
		{"internal/core/api run by no share", apiRun, ""},
		{"internal/core/api run by two shares", apartPackages, "tests packages {{.HEAVY}} {{.GRAGAS_CMD}} {{.GIT_PKG}} {{.ROOT_PKG}}"},
		{"./internal run by two shares", apartPackages, "tests packages {{.HEAVY}} {{.GRAGAS_CMD}} {{.CORE_API}} {{.GIT_PKG}}"},
		{"internal/host/git run by two shares", apartPackages, "tests packages {{.HEAVY}} {{.GRAGAS_CMD}} {{.CORE_API}} {{.ROOT_PKG}}"},
		{"internal/host/git run by no share", gitRun, ""},
		{"the second half of cmd/gragas run by no share", halfRun, ""},
		{"the second half of cmd/gragas run by no part", "      - task: test-uncached-gragas2\n", ""},
		{"a half of cmd/gragas by another pattern", "-run '{{.GRAGAS_HALF}}'", "-run '^TestAQ'"},
		{"./internal run by no part", "      - task: test-uncached-root\n", ""},
		{"./internal run by no share", rootRun, strings.Replace(rootRun, "{{.ROOT_PKG}}", "{{.CORE_API}}", 1)},
		{"internal/core/api before cmd/gragas", gragasRun + apiRun, apiRun + gragasRun},
		{"a member left out of the tests part", testsMembers, strings.Replace(testsMembers, "      - task: pty\n", "", 1)},
		{"a member left out of the checks part", checksMembers, strings.Replace(checksMembers, "      - task: names\n", "", 1)},
		{"the whole scan in the checks part too", checksMembers, checksMembers + "      - task: secrets-full\n"},
		{"the package apart run by no part", "      - task: test-uncached-gragas\n\n", "\n"},
		{"a share without -race", "-- -race -shuffle=on -count=1 -timeout {{.TEST_TIMEOUT}} \\\n            -skip", "-- -shuffle=on -count=1 -timeout {{.TEST_TIMEOUT}} \\\n            -skip"},
		{"a package left out of every share", apartPackages, apartPackages + " ./internal/core"},
		{"the tests part's share at test-uncached's time", apartPackages + ")\n        timeout: " + apartTimeout, apartPackages + ")\n        timeout: 30m"},
		{"the open lists left out of the checks part", "      - task: open-lists\n        timeout: 1m\n      # A red step", "      # A red step"},
		{"the journeys run by no part", "      - task: test-heavy-journeys\n\n  release-commands-part:", "\n  release-commands-part:"},
		{"the crash injection run by no part", "      - task: crash\n        timeout: 30m\n\n  release-heavy-part:", "\n  release-heavy-part:"},
		{"the commands run by no part", "      - task: test-heavy-commands\n\n  release-checks-part:", "\n  release-checks-part:"},
		{"a member in two parts", testsMembers, testsMembers + "      - task: names\n"},
		{"a task only the checks part runs", checksMembers, checksMembers + "      - task: lint-extra\n"},
		{"lint left out of the checks part", "      - task: release-checks-members\n        timeout: 60m\n      - task: lint\n        timeout: 10m\n", "      - task: release-checks-members\n        timeout: 60m\n"},
		{"the self-check left out of the checks part", "      - task: lint\n        timeout: 10m\n      - task: self-check\n        timeout: 10m\n\n  release-checks-members:", "      - task: lint\n        timeout: 10m\n\n  release-checks-members:"},
		{"the deferred self-check left out of the checks part", "      - defer: '{{if .EXIT_CODE}}{{.GATE}} self-check{{end}}'\n        timeout: 10m\n      # By itself:", "      # By itself:"},
		{"module-verify left beside the journeys", "      - task: module-verify\n        timeout: 5m\n      - task: release-checks-members\n", "      - task: release-checks-members\n"},
		{"module-verify run a second time beside the journeys", "    run: once\n    cmds:\n      - cmd: go mod verify\n", "    cmds:\n      - cmd: go mod verify\n"},
	} {
		planted := strings.Replace(taskfile, plant.from, plant.to, 1)
		if planted == taskfile {
			t.Errorf("plant %q changes nothing: its text is gone from Taskfile.yml", plant.name)
			continue
		}
		if len(releasePartsProblems(parse(planted))) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// targetSection is the lines of one target of the Taskfile, up to the blank line that ends it.
func targetSection(taskfile, name string) string {
	_, section, _ := strings.Cut(taskfile, "\n  "+name+":\n")
	section, _, _ = strings.Cut(section, "\n\n")
	return section + "\n"
}

// wholeScanProblems is what is wrong with the way from the night to the scan of the whole history: the nightly's Linux row
// ci-release-secrets, the script it runs, the part that script runs and secrets-full in it; and a person's release, through
// release-body to the same member.
func wholeScanProblems(t *testing.T, workflow, taskfile, script string) []string {
	t.Helper()
	var out []string
	if !slices.ContainsFunc(nightlyEntries(t, workflow), func(e extraCheck) bool { return e.Task == "ci-release-secrets" && len(e.Systems) == 0 }) {
		out = append(out, "the nightly has no extra check ci-release-secrets on Linux")
	}
	if !strings.Contains(targetSection(taskfile, "ci-release-secrets"), "sh gate/ci-release.sh {{.TASK_EXE}} secrets CALL_LIMIT=") {
		out = append(out, "ci-release-secrets does not run gate/ci-release.sh for the scan's part")
	}
	if !strings.Contains(script, "  secrets) target=release-secrets-part ;;\n") {
		out = append(out, "gate/ci-release.sh does not run release-secrets-part for the scan")
	}
	var tf struct {
		Tasks map[string]releaseTfTask `json:"tasks"`
	}
	ciDocInto(t, taskfile, &tf)
	if releaseLeaves(tf.Tasks, "release-secrets-part", nil)["secrets-full"] != 1 {
		out = append(out, "release-secrets-part does not run secrets-full, so no night scans the whole history")
	}
	if !strings.Contains(taskfile, "-- {{.TASK_EXE}} release-body --force ") {
		out = append(out, "release does not run release-body")
	}
	if releaseLeaves(tf.Tasks, "release-body", map[string]bool{"release-members": true})["secrets-full"] != 1 {
		out = append(out, "release-body does not run secrets-full, so a person's release scans no history")
	}
	return out
}

// TestTheNightScansTheWholeHistoryOnLinux holds the one run of secrets-full the night has: the history a scan reads is
// the same on every system, so its part is a Linux row alone. Plants: each step of the way from the nightly to the scan cut. Risk: the
// scan of the whole history leaves the night, and no run is red.
func TestTheNightScansTheWholeHistoryOnLinux(t *testing.T) {
	t.Parallel()
	workflow, taskfile, script := read(t, longRunsFile), read(t, "Taskfile.yml"), read(t, "gate/ci-release.sh")
	for _, p := range wholeScanProblems(t, workflow, taskfile, script) {
		t.Error(p)
	}
	cut := func(text, from, to string) string {
		if !strings.Contains(text, from) {
			t.Errorf("a plant changes nothing: %q is gone", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	for _, plant := range []struct{ name, wf, tf, sh string }{
		{"the row on macOS alone", cut(workflow, `{"task": "ci-release-secrets", `, `{"task": "ci-release-secrets", "systems": ["macos-latest"], `), taskfile, script},
		{"ci-release-secrets runs the checks part", workflow, cut(taskfile, "{{.TASK_EXE}} secrets CALL_LIMIT=", "{{.TASK_EXE}} checks CALL_LIMIT="), script},
		{"the script runs another part for the scan", workflow, taskfile, cut(script, "secrets) target=release-secrets-part ;;", "secrets) target=release-checks-part ;;")},
		{"the scan's part runs no scan", workflow, cut(taskfile, "      - task: secrets-full\n\n", "\n"), script},
		{"the scan's script run by another target", workflow, cut(taskfile, "\n  ci-release-secrets:\n", "\n  ci-release-other:\n"), script},
		{"release runs no release-body", workflow, cut(taskfile, "-- {{.TASK_EXE}} release-body --force ", "-- {{.TASK_EXE}} release-checks-part --force "), script},
		{"secrets-full left out of the members", workflow, cut(taskfile, "      - task: secrets-full\n      - task: pty\n", "      - task: pty\n"), script},
	} {
		if len(wholeScanProblems(t, plant.wf, plant.tf, plant.sh)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// tryProblems is what is wrong with the way from the night to its try in empty projects: the nightly's row, on Linux alone
// (no systems), the target that runs the script within 59 minutes of the row's 60, and the script, which refuses any
// runner but a hosted one before it fetches anything, takes the rulebook by one full commit and checks it has it, drops
// the clone's release tags above the version that commit declares, and starts its script without the Go settings and the
// tools of this repository.
func tryProblems(entries []extraCheck, taskfile, script string) []string {
	var out []string
	rows := 0
	for _, e := range entries {
		if e.Task == "ci-try-empty" && len(e.Systems) == 0 && string(e.Timeout) == "60" {
			rows++
		}
	}
	if rows != 1 {
		out = append(out, "the nightly has no one extra check ci-try-empty, on Linux alone, of 60 minutes")
	}
	if !strings.Contains(targetSection(taskfile, "ci-try-empty"), "      - cmd: sh gate/ci-try-empty.sh\n") {
		out = append(out, "ci-try-empty does not run gate/ci-try-empty.sh")
	}
	if !strings.Contains(targetSection(taskfile, "ci-try-empty"), "gate/ci-try-empty.sh\n        timeout: 59m\n") {
		out = append(out, "ci-try-empty does not give its script 59 of the row's 60 minutes")
	}
	guard := strings.Index(script, "[ \"${RUNNER_ENVIRONMENT:-}\" != github-hosted ]; then\n")
	fetch := min(strings.Index(script, "mktemp"), strings.Index(script, " clone --quiet"))
	if guard < 0 || fetch < guard || !strings.Contains(script[guard:max(guard, fetch)], "exit 1") {
		out = append(out, "gate/ci-try-empty.sh does not refuse a runner that is not hosted before it fetches")
	}
	if !regexp.MustCompile(`(?m)^rulebook=[0-9a-f]{40}$`).MatchString(script) || !strings.Contains(script, `[ "$got" = "$rulebook" ]`) {
		out = append(out, "gate/ci-try-empty.sh does not take the rulebook by a full commit and check it")
	}
	for _, line := range []string{
		"\ndeclared=$(jq -r .version \"$dir/rulebook/rulebook.json\")\n",
		"\n  [ \"$highest\" = \"v$declared\" ] || git -C \"$dir\" tag -d \"$tag\"\n",
		"\n[ \"$last\" = \"v$declared\" ] ||\n",
	} {
		if at := strings.Index(script, line); at < 0 || at > strings.Index(script, "\nexec bash .github/ci/gragas-try-empty.sh \"$sha\"\n") {
			out = append(out, "gate/ci-try-empty.sh does not hold the rulebook's release tags to the pinned version: no "+strings.TrimSpace(line))
		}
	}
	for _, line := range []string{"\nunset GOFLAGS GOTOOLCHAIN GOWORK GOPROXY GRAGAS_DEV_RELEASES\n", "\ntools=$PWD/.tools/bin\n", "\nPATH=$path\n"} {
		if at := strings.Index(script, line); at < 0 || at > strings.Index(script, "\nexec bash .github/ci/gragas-try-empty.sh \"$sha\"\n") {
			out = append(out, "gate/ci-try-empty.sh starts the try with this repository's Go settings or tools: no "+strings.TrimSpace(line))
		}
	}
	return out
}

// TestTheNightTriesTheCommitInEmptyProjects holds the night's try. Plants: each step of the way cut. Risk: the try leaves the
// night and no run is red, or it approves plugins on a person's machine.
func TestTheNightTriesTheCommitInEmptyProjects(t *testing.T) {
	t.Parallel()
	workflow, taskfile, script := read(t, longRunsFile), read(t, "Taskfile.yml"), read(t, "gate/ci-try-empty.sh")
	for _, p := range tryProblems(nightlyEntries(t, workflow), taskfile, script) {
		t.Error(p)
	}
	cut := func(text, from, to string) string {
		if !strings.Contains(text, from) {
			t.Errorf("a plant changes nothing: %q is gone", from)
		}
		return strings.Replace(text, from, to, 1)
	}
	for _, plant := range []struct{ name, wf, tf, sh string }{
		{"the row gone", cut(workflow, `{"task": "ci-try-empty"`, `{"task": "ci-try-gone"`), taskfile, script},
		{"the row on every system", cut(workflow, `{"task": "ci-try-empty", `, `{"task": "ci-try-empty", "systems": ["ubuntu-latest", "macos-latest"], `), taskfile, script},
		{"the target runs nothing", workflow, cut(taskfile, "cmd: sh gate/ci-try-empty.sh\n", "cmd: echo\n"), script},
		{"the step cut short of the row", workflow, cut(taskfile, "gate/ci-try-empty.sh\n        timeout: 59m", "gate/ci-try-empty.sh\n        timeout: 44m"), script},
		{"the script run by another target", workflow, cut(taskfile, "\n  ci-try-empty:\n", "\n  ci-try-other:\n"), script},
		{"a self-hosted runner let in", workflow, taskfile, cut(script, "!= github-hosted ]", "= none ]")},
		{"the refusal does not end it", workflow, taskfile, cut(script, "  exit 1\nfi", "fi")},
		{"the rulebook by a branch", workflow, taskfile, cut(script, "\nrulebook=", "\nrulebook=main #")},
		{"the Go settings handed on", workflow, taskfile, cut(script, "unset GOFLAGS GOTOOLCHAIN ", "unset GOFLAGS ")},
		{"this repository's tools left on PATH", workflow, taskfile, cut(script, "\nPATH=$path\n", "\n")},
		{"the declared version not read", workflow, taskfile, cut(script, "\ndeclared=$(jq -r .version", "\ndeclared=$(echo")},
		{"a later release's tag kept", workflow, taskfile, cut(script, ` || git -C "$dir" tag -d "$tag"`, "")},
		{"the last release not checked", workflow, taskfile, cut(script, `[ "$last" = "v$declared" ]`, "true")},
		{"the commit not checked", workflow, taskfile, cut(script, `[ "$got" = "$rulebook" ]`, "true")},
	} {
		if len(tryProblems(nightlyEntries(t, plant.wf), plant.tf, plant.sh)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// TestTheTryRefusesAMachineThatIsNotAHostedRunner runs gate/ci-try-empty.sh with neither word of a hosted runner, and with
// each alone: it ends red and says the refusal and nothing else. No case gives both, and the PATH is an empty folder, so a
// call of git or of any other program would add a line, and no case reaches a clone or an approval. Risk: the try approves
// plugins on a person's machine.
func TestTheTryRefusesAMachineThatIsNotAHostedRunner(t *testing.T) {
	t.Parallel()
	const refusal = "gate/ci-try-empty.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone\n"
	for name, words := range map[string][]string{
		"neither word":         nil,
		"GitHub Actions alone": {"GITHUB_ACTIONS=true"},
		"hosted alone":         {"RUNNER_ENVIRONMENT=github-hosted"},
		"a self-hosted runner": {"GITHUB_ACTIONS=true", "RUNNER_ENVIRONMENT=self-hosted"},
	} {
		empty := testenv.TempDir(t)
		cmd := exec.CommandContext(t.Context(), "sh", "gate/ci-try-empty.sh")
		cmd.Dir = ".."
		cmd.Env = append([]string{"PATH=" + empty, "RUNNER_TEMP=" + empty}, words...)
		out, err := cmd.CombinedOutput()
		if err == nil || string(out) != refusal {
			t.Errorf("%s: %v\n%s\nwant the refusal alone", name, err, out)
		}
	}
}

// TestTheReleaseRowsHoldCILimitOfACall holds the night's release targets to the call limit CI sets: each ci-release* task sets
// CALL_LIMIT and hands it to gate/ci-release.sh, which runs the tier with it. callLimitTaskfileProblems sees the whole tier's call
// alone, so the parts are read here. Plants: a task without the limit, one that does not hand it down, a script with a limit of its own.
func TestTheReleaseRowsHoldCILimitOfACall(t *testing.T) {
	t.Parallel()
	taskfile, script := read(t, "Taskfile.yml"), read(t, "gate/ci-release.sh")
	for _, p := range releaseCallLimitProblems(taskfile, script) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, tf, sh string }{
		{"the tests part sets no limit", strings.Replace(taskfile, "the tests but cmd/gragas, internal/core/api, internal/host/git and ./internal, as the night's extra check\n    vars: {CALL_LIMIT: 4m0s}\n", "the tests but cmd/gragas, internal/core/api, internal/host/git and ./internal, as the night's extra check\n", 1), script},
		{"the heavy part hands none down", strings.Replace(taskfile, "heavy CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "heavy", 1), script},
		{"the checks part hands none down", strings.Replace(taskfile, "checks CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "checks", 1), script},
		{"the gragas part hands none down", strings.Replace(taskfile, "gragas CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "gragas", 1), script},
		{"the root row runs the tests part", strings.Replace(taskfile, "{{.TASK_EXE}} root CALL_LIMIT=", "{{.TASK_EXE}} tests CALL_LIMIT=", 1), script},
		{"a script with no root part", taskfile, strings.Replace(script, "  root) target=release-root-part ;;\n", "", 1)},
		{"the gragas row runs the tests part", strings.Replace(taskfile, "{{.TASK_EXE}} gragas CALL_LIMIT=", "{{.TASK_EXE}} tests CALL_LIMIT=", 1), script},
		{"a script with no gragas part", taskfile, strings.Replace(script, "  gragas) target=release-gragas-part ;;\n", "", 1)},
		{"the gragas2 part hands none down", strings.Replace(taskfile, "gragas2 CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "gragas2", 1), script},
		{"a script with no gragas2 part", taskfile, strings.Replace(script, "  gragas2) target=release-gragas2-part ;;\n", "", 1)},
		{"a script with no commands part", taskfile, strings.Replace(script, "  commands) target=release-commands-part ;;\n", "", 1)},
		{"a script with a limit of its own", taskfile, strings.Replace(script, `NAMES_NOT_ASKED=1 "$limit"`, "NAMES_NOT_ASKED=1 CALL_LIMIT=4m0s", 1)},
	} {
		if plant.tf == taskfile && plant.sh == script {
			t.Errorf("plant %q changes nothing", plant.name)
			continue
		}
		if len(releaseCallLimitProblems(plant.tf, plant.sh)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// refusedProblems is what is wrong with the way from the night to one row where the system refuses the compiler: the
// nightly's row, on each system it names, the target that runs the script, and the script, which refuses any runner
// but a hosted one before it does anything.
func refusedProblems(entries []extraCheck, taskfile, task, scriptPath, script string, systems []string) []string {
	var out []string
	rows := 0
	for _, e := range entries {
		if e.Task == task && slices.Equal(e.Systems, systems) && string(e.Timeout) == "30" {
			rows++
		}
	}
	if rows != 1 {
		out = append(out, "the nightly has no one extra check "+task+" of 30 minutes on "+strings.Join(systems, " and "))
	}
	if !strings.Contains(targetSection(taskfile, task), "      - cmd: bash "+scriptPath+"\n") {
		out = append(out, task+" does not run "+scriptPath)
	}
	guard := strings.Index(script, "\n[ \"${GITHUB_ACTIONS:-}\" = true ] && [ \"${RUNNER_ENVIRONMENT:-}\" = github-hosted ] ||\n  red ")
	if first := strings.Index(script, "\nwork="); guard < 0 || first < guard {
		out = append(out, scriptPath+" does not refuse a runner that is not hosted before it works")
	}
	return out
}

// TestTheNightRunsWhereTheCompilerIsRefused holds the night's two rows. Plants: each step of the way cut. Risk: a
// system leaves the night and no run is red, or a script approves a plugin or sets a guard on a person's machine.
func TestTheNightRunsWhereTheCompilerIsRefused(t *testing.T) {
	t.Parallel()
	workflow, taskfile := read(t, longRunsFile), read(t, "Taskfile.yml")
	for _, row := range []struct {
		task, script string
		systems      []string
	}{
		{"ci-compiler-refused", ".github/scripts/compiler-refused.sh", []string{"ubuntu-latest", "ubuntu-24.04-arm"}},
		{"ci-compiler-refused-windows", ".github/scripts/compiler-refused-windows.sh", []string{"windows-latest"}},
	} {
		script := read(t, row.script)
		problems := func(wf, tf, sh string) []string {
			return refusedProblems(nightlyEntries(t, wf), tf, row.task, row.script, sh, row.systems)
		}
		for _, p := range problems(workflow, taskfile, script) {
			t.Error(p)
		}
		cut := func(text, from, to string) string {
			if !strings.Contains(text, from) {
				t.Errorf("a plant changes nothing: %q is gone", from)
			}
			return strings.Replace(text, from, to, 1)
		}
		entry := `{"task": "` + row.task + `", `
		for _, plant := range []struct{ name, wf, tf, sh string }{
			{"the row gone", cut(workflow, entry, `{"task": "ci-gone", `), taskfile, script},
			{"a system gone", cut(workflow, entry+`"systems": ["`+row.systems[0]+`"`, entry+`"systems": ["none"`), taskfile, script},
			{"the target runs nothing", workflow, cut(taskfile, "cmd: bash "+row.script+"\n", "cmd: echo\n"), script},
			{"the script run by another target", workflow, cut(taskfile, "\n  "+row.task+":\n", "\n  ci-other:\n"), script},
			{"a self-hosted runner let in", workflow, taskfile, cut(script, "= github-hosted ]", "!= none ]")},
		} {
			if len(problems(plant.wf, plant.tf, plant.sh)) == 0 {
				t.Errorf("%s, plant %q: judged sound", row.task, plant.name)
			}
		}
	}
}
