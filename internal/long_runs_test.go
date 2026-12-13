package internal

import (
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

// releaseRows are the extra checks the nightly runs in place of release-tier.yml: the tier whole on Linux, its two halves on Windows and macOS, and the release build as a dry run.
var releaseRows = []string{"ci-release", "ci-release-tests", "ci-release-checks", "ci-release-dry-run"}

// releaseRowProblems is each of releaseRows the text of long-runs.yml holds no extra-checks entry for.
func releaseRowProblems(text string) []string {
	var out []string
	for _, task := range releaseRows {
		if !strings.Contains(text, `"task": "`+task+`"`) {
			out = append(out, "it runs no extra check "+task+", so the release tier or its dry run runs nowhere")
		}
	}
	return out
}

var fullShaCall = regexp.MustCompile(`^birdtable/ci/\.github/workflows/go-nightly\.yml@[0-9a-f]{40}$`)

// longRunsProblems is what is wrong with the text of a long-runs.yml: a schedule on the hour, a call that is
// not go-nightly at a full commit or whose job is not named nightly (the name the release's vulnerability read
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
	} else if !fullShaCall.MatchString(nightly.Uses) {
		out = append(out, "job nightly does not call birdtable/ci's go-nightly.yml at a full commit: "+nightly.Uses)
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
// the hour, its call is go-nightly at a full commit in a job named nightly, every job's result reaches the
// report, and only the report may write issues and actions (its keeper enables the workflow each night).
// Plants: a schedule on the hour, a call at main, the job renamed, a job the report leaves out, a write token
// on the call, and a report that runs on a dispatch.
func TestTheNightlyReportsAndKeepsItself(t *testing.T) {
	t.Parallel()
	var w longRuns
	workflowInto(t, longRunsFile, &w)
	for _, p := range longRunsProblems(w) {
		t.Error(p)
	}
	text := read(t, longRunsFile)
	for _, p := range releaseRowProblems(text) {
		t.Errorf("%s: %s", longRunsFile, p)
	}
	if got := releaseRowProblems(strings.Replace(text, `{"task": "ci-release-tests"`, `{"task": "ci-release-tests-gone"`, 1)); len(got) == 0 {
		t.Error("a nightly without its release tests row is judged sound")
	}
	for _, plant := range []struct{ name, from, to string }{
		{"on the hour", "cron: '17 2 * * *'", "cron: '0 2 * * *'"},
		{"a call at main", "go-nightly.yml@469dd91c8b5c4a27d2b87b4fee4e77bbfbfc0a43", "go-nightly.yml@main"},
		{"the job renamed", "  nightly:\n", "  night:\n"},
		{"a job the report leaves out", "needs: [nightly]", "needs: []"},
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
	if i, j := strings.Index(script, releasesFolderExport), strings.Index(script, "task tools"); i >= 0 && j >= 0 && i > j {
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
		{"the prepare script with the line after the tools task", prepare, "./.tools/bin/task tools\n", "./.tools/bin/task tools\n" + releasesFolderExport, func(s string) []string {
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
