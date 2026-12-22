package internal

import (
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const longRunsFile = ".github/workflows/long-runs.yml"

// longRuns is the part of long-runs.yml the nightly's promises rest on.
type longRuns struct {
	On struct {
		Schedule []struct {
			Cron string `json:"cron"`
		} `json:"schedule"`
	} `json:"on"`
	Permissions map[string]string `json:"permissions"`
	Jobs        map[string]struct {
		If          string            `json:"if"`
		Uses        string            `json:"uses"`
		Needs       []string          `json:"needs"`
		Permissions map[string]string `json:"permissions"`
	} `json:"jobs"`
}

// releaseRowSystems is where the nightly runs each release row, by task: the tier whole on Linux alone, its three parts on Windows
// and the Apple-silicon macOS pool (never the Intel pool). An entry with no systems
// runs on ubuntu-latest alone, so a row that loses its systems silently drops the tier from Windows and macOS.
func releaseRowSystems() map[string][]string {
	apple := []string{"windows-latest", "macos-latest"}
	return map[string][]string{"ci-release": nil, "ci-release-tests": apple, "ci-release-heavy": apple, "ci-release-checks": apple}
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

// releaseLinuxOnly are the members of the release tier no part runs, so the night runs each once, in the Linux row: the history a
// scan reads is the same on every system. push-checks' secrets, which every part's system runs, proves the scan works there.
func releaseLinuxOnly() map[string]bool { return map[string]bool{"secrets-full": true} }

// releasePartsProblems is what is wrong with the three parts of the release tier against release-body, which the Linux row runs whole:
// a task of release-body that no part runs, one a part runs that release-body does not (gate-build, which a part builds the
// gate with, aside), and a member of release-members that the parts do not run exactly once, or, for one of releaseLinuxOnly, run at all. Without it a member added to release-members
// and to no part drops out of the Windows and macOS runs, red nowhere.
func releasePartsProblems(tasks map[string]releaseTfTask) []string {
	var out []string
	lists := map[string]bool{"release-members": true, "release-tests-members": true, "release-checks-members": true}
	body := releaseLeaves(tasks, "release-body", lists)
	parts := map[string]map[string]int{}
	for _, name := range []string{"release-tests-part", "release-heavy-part", "release-checks-part"} {
		parts[name] = releaseLeaves(tasks, name, lists)
		delete(parts[name], "gate-build")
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
		if runs(task) == 0 && !releaseLinuxOnly()[task] {
			out = append(out, task+" is run by release-body but by no part of the tier")
		}
	}
	for task := range releaseLeaves(tasks, "release-members", lists) {
		want := 1
		if releaseLinuxOnly()[task] {
			want = 0
		}
		if n := runs(task); n != want {
			out = append(out, "member "+task+" of release-members is run "+strconv.Itoa(n)+" times by the parts, not "+strconv.Itoa(want))
		}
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
	for _, name := range []string{"ci-release", "ci-release-tests", "ci-release-heavy", "ci-release-checks"} {
		lines := tasks[name]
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

var nightlyCall = regexp.MustCompile(`^birdtable/ci/\.github/workflows/go-nightly\.yml@main$`)

// longRunsProblems is what is wrong with the text of a long-runs.yml: a schedule on the hour, a call that is
// not go-nightly at main or whose job is not named nightly (the name the release's vulnerability read
// takes, "nightly / deps"), a job the report does not read, or a token with more than its job needs.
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
			// go-release's publish job asks for contents: write, and a called workflow may not hold more than its caller; the dry run
			// publishes nothing (guard's publish is false).
			want = map[string]string{"contents": "write", "actions": "read"}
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

// TestTheNightlyReportsAndKeepsItself holds long-runs.yml's promises (docs/checks.md, On demand): it runs off
// the hour, its call is go-nightly at main in a job named nightly, every job's result reaches the
// report, and only the report may write issues and actions (its keeper enables the workflow each night).
// Plants: a schedule on the hour, a call at a tag, the job renamed, a job the report leaves out, a write token
// on the call, and a report that runs on a dispatch.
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
		{"the tests part without its systems", `"ci-release-tests", "systems": ["windows-latest", "macos-latest"], `, `"ci-release-tests", `},
		{"the checks part on the Intel pool", `"ci-release-checks", "systems": ["windows-latest", "macos-latest"]`, `"ci-release-checks", "systems": ["windows-latest", "macos-latest", "macos-26-intel"]`},
		{"the whole tier on Windows too", `{"task": "ci-release", "timeout": 60}`, `{"task": "ci-release", "systems": ["ubuntu-latest", "windows-latest"], "timeout": 60}`},
		{"a row given twice", `{"task": "ci-release", "timeout": 60}`, `{"task": "ci-release", "timeout": 60}, {"task": "ci-release", "timeout": 60}`},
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
		if strings.HasPrefix(name, "ci-") {
			b.WriteString(taskSection(t, name))
		}
	}
	return b.String()
}

// TestTheCITargetsRunOnMacOSBash: the Taskfile's ci-* targets, which run the tests of test.yml's extra checks
// (and on a Mac, a person's own run of the same), use no mapfile or readarray, since a macOS shell is bash 3.2 and
// go-task's interpreter has neither. Plant: the os-code target's own line, with a mapfile read in front of it.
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
		{"the prepare script with the line after the tools task", prepare, "task$exe\" tools\n", "task$exe\" tools\n" + releasesFolderExport, func(s string) []string {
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

// TestTheReleaseTierPartsAreTheReleaseBody holds the three parts the night's Windows and macOS rows run to the whole tier the
// Linux row runs: every task of release-body is run by a part, a part runs nothing release-body does not, and each member of
// release-members is run by exactly one part, releaseLinuxOnly's by none. Plants: a member left out of each part, a member in two,
// a task only a part runs, the whole scan back in a part and the self-check left out. Risk: a member added to release-members and to no part, which Windows and macOS then never run.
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
	const testsMembers = "  release-tests-members:\n    internal: true\n    deps:\n      - task: test-uncached\n      - task: gate-tests\n      - task: pty\n"
	const checksMembers = "  release-checks-members:\n    internal: true\n    deps:\n      - task: push-checks\n        vars: {SKIP_UNCHANGED: \"0\"}\n      - task: full-checks\n        vars: {SKIP_UNCHANGED: \"0\"}\n      - task: names\n"
	for _, plant := range []struct{ name, from, to string }{
		{"a member left out of the tests part", testsMembers, strings.Replace(testsMembers, "      - task: pty\n", "", 1)},
		{"a member left out of the checks part", checksMembers, strings.Replace(checksMembers, "      - task: names\n", "", 1)},
		{"the whole scan back in the checks part", checksMembers, checksMembers + "      - task: secrets-full\n"},
		{"the heavy part left out", "      - task: test-heavy\n\n  release-checks-part:", "\n  release-checks-part:"},
		{"a member in two parts", testsMembers, testsMembers + "      - task: names\n"},
		{"a task only the checks part runs", checksMembers, checksMembers + "      - task: lint-extra\n"},
		{"the self-check left out of the checks part", "      - task: release-checks-members\n      - task: self-check\n", "      - task: release-checks-members\n"},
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

// wholeScanProblems is what is wrong with the way from the night to the scan of the whole history: the nightly's Linux row
// ci-release, the script it runs, the release tier that script runs, its release-body and secrets-full among the members.
func wholeScanProblems(t *testing.T, workflow, taskfile, script string) []string {
	t.Helper()
	var out []string
	if !slices.ContainsFunc(nightlyEntries(t, workflow), func(e extraCheck) bool { return e.Task == "ci-release" && len(e.Systems) == 0 }) {
		out = append(out, "the nightly has no extra check ci-release on Linux")
	}
	if !strings.Contains(taskfile, "sh gate/ci-release.sh {{.TASK_EXE}} release CALL_LIMIT=") {
		out = append(out, "ci-release does not run gate/ci-release.sh for the whole tier")
	}
	if !strings.Contains(script, "  release) target=release ;;\n") {
		out = append(out, "gate/ci-release.sh does not run the task release for the whole tier")
	}
	var tf struct {
		Tasks map[string]releaseTfTask `json:"tasks"`
	}
	ciDocInto(t, taskfile, &tf)
	if !strings.Contains(taskfile, "-- {{.TASK_EXE}} release-body --force ") {
		out = append(out, "release does not run release-body")
	}
	if releaseLeaves(tf.Tasks, "release-body", map[string]bool{"release-members": true})["secrets-full"] != 1 {
		out = append(out, "release-body does not run secrets-full, so no night scans the whole history")
	}
	return out
}

// TestTheNightScansTheWholeHistoryOnLinux holds the one run of secrets-full the night has: no part of the tier runs it
// (releaseLinuxOnly), so it is the Linux row's alone. Plants: each step of the way from the nightly to the scan cut. Risk: the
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
		{"the row on macOS alone", cut(workflow, `{"task": "ci-release", `, `{"task": "ci-release", "systems": ["macos-latest"], `), taskfile, script},
		{"ci-release runs the checks part", workflow, cut(taskfile, "{{.TASK_EXE}} release CALL_LIMIT=", "{{.TASK_EXE}} checks CALL_LIMIT="), script},
		{"the script runs a part for the whole tier", workflow, taskfile, cut(script, "release) target=release ;;", "release) target=release-checks-part ;;")},
		{"release runs no release-body", workflow, cut(taskfile, "-- {{.TASK_EXE}} release-body --force ", "-- {{.TASK_EXE}} release-checks-part --force "), script},
		{"secrets-full left out of the members", workflow, cut(taskfile, "      - task: secrets-full\n      - task: pty\n", "      - task: pty\n"), script},
	} {
		if len(wholeScanProblems(t, plant.wf, plant.tf, plant.sh)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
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
		{"the tests part sets no limit", strings.Replace(taskfile, "    desc: a part of the release tier, the tests, as the night's extra check on Windows and macOS\n    vars: {CALL_LIMIT: 4m0s}\n", "    desc: a part of the release tier, the tests, as the night's extra check on Windows and macOS\n", 1), script},
		{"the heavy part hands none down", strings.Replace(taskfile, "heavy CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "heavy", 1), script},
		{"the checks part hands none down", strings.Replace(taskfile, "checks CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "checks", 1), script},
		{"the whole tier hands none down", strings.Replace(taskfile, "release CALL_LIMIT={{shellQuote .CALL_LIMIT}}", "release", 1), script},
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
