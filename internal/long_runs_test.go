package internal

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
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
		Needs       []string          `json:"needs"`
		Permissions map[string]string `json:"permissions"`
	} `json:"jobs"`
}

// longRunsProblems is what is wrong with the text of a long-runs.yml: a schedule on the hour, a job
// the report does not read, a token with more than its job needs, or a keeper that is gone.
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
	report, ok := w.Jobs["report"]
	if !ok {
		out = append(out, "it has no report job, so no red reaches the standing issue")
	}
	if _, ok := w.Jobs["keeper"]; !ok {
		out = append(out, "it has no keeper job, so GitHub stops the schedule after 60 days without activity")
	}
	for _, name := range slices.Sorted(maps.Keys(w.Jobs)) {
		job := w.Jobs[name]
		want := map[string]string(nil)
		switch name {
		case "report":
			want = map[string]string{"issues": "write"}
		case "keeper":
			want = map[string]string{"actions": "write"}
		}
		if !maps.Equal(job.Permissions, want) {
			out = append(out, "job "+name+" has permissions "+strings.TrimSpace(strings.Join(slices.Sorted(maps.Keys(job.Permissions)), ","))+", not the ones it needs")
		}
		if name != "plan" && name != "keeper" && !slices.Contains(job.Needs, "plan") {
			out = append(out, "job "+name+" does not wait for plan, so a dispatch's set and a label's set do not reach it")
		}
		if name != "report" && name != "keeper" && !slices.Contains(report.Needs, name) {
			out = append(out, "the report does not read job "+name+", so its red is never reported")
		}
	}
	for _, name := range []string{"report", "keeper"} {
		if job, ok := w.Jobs[name]; ok && !strings.Contains(job.If, "github.event_name == 'schedule'") {
			out = append(out, "job "+name+" runs off the nightly: a dispatch or a label run comments on the standing issue")
		}
	}
	return out
}

// TestTheNightlyReportsAndKeepsItself holds long-runs.yml's promises (docs/checks.md, On demand): it
// runs off the hour, every job's result reaches the report, only the report may write issues and
// only the keeper may write actions. Plants: a schedule on the hour, a job the report leaves out, a
// write token on a long run, and no keeper.
func TestTheNightlyReportsAndKeepsItself(t *testing.T) {
	t.Parallel()
	var w longRuns
	workflowInto(t, longRunsFile, &w)
	for _, p := range longRunsProblems(w) {
		t.Error(p)
	}
	text := read(t, longRunsFile)
	for _, plant := range []struct{ name, from, to string }{
		{"on the hour", "cron: '17 2 * * *'", "cron: '0 2 * * *'"},
		{"a job the report leaves out", " heavy, explorer,", " explorer,"},
		{"a write token on a long run", "  heavy:\n    needs: [plan]\n", "  heavy:\n    needs: [plan]\n    permissions:\n      contents: write\n"},
		{"no keeper", "  keeper:\n", "  keeperx:\n"},
		{"a job that ignores the plan", "  heavy:\n    needs: [plan]\n", "  heavy:\n"},
	} {
		planted := strings.Replace(text, plant.from, plant.to, 1)
		if planted == text {
			t.Errorf("plant %q changes nothing: its text is gone from %s", plant.name, longRunsFile)
			continue
		}
		var pw longRuns
		doc, err := ordered.ParseTextKeys([]byte(planted))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(ordered.JSON(doc, 0)), &pw); err != nil {
			t.Fatal(err)
		}
		if len(longRunsProblems(pw)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// nightlyWorkflow reads only the steps of each job: the shared testWorkflow reads a job's matrix
// os as a string, and the os job's matrix holds a list.
type nightlyWorkflow struct {
	Jobs map[string]nightlyJob `json:"jobs"`
}

type nightlyJob struct {
	Steps []ciStep `json:"steps"`
}

// nightlyExplorerProblems are the findings on long-runs.yml's explorer job: it installs the system
// libraries of both engines, WebKit's among them, then runs explorer-test through the landing's
// members, with GRAGAS_BROWSER_ENGINES unset or naming webkit, so WebKit runs.
func nightlyExplorerProblems(w nightlyWorkflow) []string {
	job, ok := w.Jobs["explorer"]
	if !ok {
		return []string{"long-runs.yml has no explorer job, so no nightly run starts the explorer's browsers"}
	}
	var out []string
	deps := slices.IndexFunc(job.Steps, func(s ciStep) bool { return s.Name == "browser system libraries" })
	if deps < 0 || !strings.Contains(job.Steps[deps].Run, "install-deps") || !strings.Contains(job.Steps[deps].Run, "webkit") {
		out = append(out, "the explorer job does not install WebKit's system libraries")
	}
	run := slices.IndexFunc(job.Steps, func(s ciStep) bool {
		return strings.Contains(s.Run, "gragas-dev landing members") && strings.Contains(s.Run, "explorer-test:")
	})
	if run < 0 {
		return append(out, "the explorer job does not run explorer-test through gragas-dev landing members")
	}
	if engines, set := job.Steps[run].Env["GRAGAS_BROWSER_ENGINES"]; set && !strings.Contains(engines, "webkit") {
		out = append(out, "the explorer job runs explorer-test with GRAGAS_BROWSER_ENGINES="+engines+", which leaves WebKit out")
	}
	if deps >= 0 && deps > run {
		out = append(out, "the explorer job runs explorer-test before it installs the browsers' system libraries")
	}
	return out
}

// TestTheNightlyRunsTheExplorerInBothEngines holds the nightly explorer run (docs/checks.md, On
// demand). Plants: the engines set to chromium, webkit dropped from the libraries, the libraries
// installed after the tests, and no job.
func TestTheNightlyRunsTheExplorerInBothEngines(t *testing.T) {
	t.Parallel()
	var w nightlyWorkflow
	workflowInto(t, longRunsFile, &w)
	for _, p := range nightlyExplorerProblems(w) {
		t.Error(p)
	}
	plant := func(change func(job *nightlyJob)) nightlyWorkflow {
		job := w.Jobs["explorer"]
		job.Steps = slices.Clone(job.Steps)
		for i := range job.Steps {
			job.Steps[i].Env = maps.Clone(job.Steps[i].Env)
		}
		change(&job)
		return nightlyWorkflow{Jobs: map[string]nightlyJob{"explorer": job}}
	}
	librariesAt := func(job *nightlyJob) int {
		return slices.IndexFunc(job.Steps, func(s ciStep) bool { return s.Name == "browser system libraries" })
	}
	plants := map[string]nightlyWorkflow{
		"chromium": plant(func(job *nightlyJob) {
			i := slices.IndexFunc(job.Steps, func(s ciStep) bool { return strings.Contains(s.Run, "landing members") })
			if i >= 0 {
				if job.Steps[i].Env == nil {
					job.Steps[i].Env = ciTexts{}
				}
				job.Steps[i].Env["GRAGAS_BROWSER_ENGINES"] = "chromium"
			}
		}),
		"webkit dropped from the libraries": plant(func(job *nightlyJob) {
			if i := librariesAt(job); i >= 0 {
				job.Steps[i].Run = strings.ReplaceAll(job.Steps[i].Run, "webkit", "")
			}
		}),
		"libraries last": plant(func(job *nightlyJob) {
			if i := librariesAt(job); i >= 0 {
				s := job.Steps[i]
				job.Steps = append(slices.Delete(job.Steps, i, i+1), s)
			}
		}),
		"no job": {Jobs: map[string]nightlyJob{}},
	}
	for name, planted := range plants {
		if len(nightlyExplorerProblems(planted)) == 0 {
			t.Errorf("plant %q: the check found nothing", name)
		}
	}
}

// longRunsShaProblems is what is wrong with how long-runs.yml names a commit: a job checks out the
// plan's sha, which on a dispatch or a label is not the run's own, so no script may print
// GITHUB_SHA as the commit it ran. The report alone names the run's, in its comment, which only
// the nightly writes.
func longRunsShaProblems(text string) []string {
	var out []string
	for i, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		if strings.Contains(line, "GITHUB_SHA") {
			out = append(out, "line "+strconv.Itoa(i+1)+" names GITHUB_SHA, not the commit the job checked out: "+strings.TrimSpace(line))
		}
	}
	return out
}

// TestTheNightlySummariesNameTheCommitThatRan: a summary says "at $(git rev-parse HEAD)". Plant: a
// summary that prints GITHUB_SHA again.
func TestTheNightlySummariesNameTheCommitThatRan(t *testing.T) {
	t.Parallel()
	text := read(t, longRunsFile)
	for _, p := range longRunsShaProblems(text) {
		t.Error(p)
	}
	planted := strings.Replace(text, "at $(git rev-parse HEAD)", "at $GITHUB_SHA", 1)
	if planted == text {
		t.Fatalf("%s holds no summary that names git rev-parse HEAD", longRunsFile)
	}
	if len(longRunsShaProblems(planted)) == 0 {
		t.Error("a summary that prints GITHUB_SHA is judged sound")
	}
}

// longRunsBashProblems is what is wrong with the shell long-runs.yml's scripts assume: a job on a
// macOS runner runs /bin/bash, which is 3.2, so no script may use a builtin it lacks, mapfile or
// readarray; race-macos died on mapfile there with exit 127.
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

// TestTheNightlyScriptsRunOnMacOSBash: no script uses mapfile or readarray. Plant: race-macos's own
// line that read the packages with mapfile.
func TestTheNightlyScriptsRunOnMacOSBash(t *testing.T) {
	t.Parallel()
	text := read(t, longRunsFile)
	for _, p := range longRunsBashProblems(text) {
		t.Error(p)
	}
	planted := strings.Replace(text, "pkgs=()\n", "mapfile -t pkgs < <(go run ./cmd/gragas-dev race-packages)\n", 1)
	if planted == text {
		t.Fatalf("%s holds no pkgs=() for race-macos", longRunsFile)
	}
	if len(longRunsBashProblems(planted)) == 0 {
		t.Error("a script that uses mapfile is judged sound")
	}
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
// go-task's interpreter has neither. Plant: the base shard's own line, with a mapfile read in front of it.
func TestTheCITargetsRunOnMacOSBash(t *testing.T) {
	t.Parallel()
	text := ciTargetsText(t)
	if !strings.Contains(text, "ci-shard --shard base") {
		t.Fatal("the Taskfile holds no ci target that runs gragas-dev ci-shard on the base shard")
	}
	for _, p := range longRunsBashProblems(text) {
		t.Error(p)
	}
	planted := strings.Replace(text, "ci-shard --shard base", "ci-shard --shard base\n        mapfile -t args <<< \"$list\"", 1)
	if len(longRunsBashProblems(planted)) == 0 {
		t.Error("a ci target that uses mapfile is judged sound")
	}
}

// testStaticMembersStep is the text of test.yml's static job's "members" step: from its name to the
// next step's, or to the end of the file.
func testStaticMembersStep(text string) string {
	_, rest, ok := strings.Cut(text, "      - name: members\n")
	if !ok {
		return ""
	}
	step, _, _ := strings.Cut(rest, "\n      - name:")
	step, _, _ = strings.Cut(step, "\n\n")
	return step
}

// TestTheStaticMembersStepRunsOnMacOSBash: the static job's members step uses no mapfile or
// readarray, since TestTheStaticGroupsRunEveryMemberExactlyOnce runs it as the runner does on every
// OS, macOS's bash 3.2 among them (it died there on mapfile with exit 127). Plant: the step's own
// line that starts the list the members are read into, with a mapfile in its place.
func TestTheStaticMembersStepRunsOnMacOSBash(t *testing.T) {
	t.Parallel()
	text := read(t, ".github/workflows/test.yml")
	step := testStaticMembersStep(text)
	if !strings.Contains(step, "landing members") {
		t.Fatal("test.yml holds no members step that runs landing members")
	}
	for _, p := range longRunsBashProblems(step) {
		t.Error(p)
	}
	planted := testStaticMembersStep(strings.Replace(text, "members=()\n", "mapfile -t members <<< \"$picked\"\n", 1))
	if planted == step {
		t.Fatal("test.yml's members step holds no members=()")
	}
	if len(longRunsBashProblems(planted)) == 0 {
		t.Error("a members step that uses mapfile is judged sound")
	}
}

// releasesFolderLine is the line by which a workflow names the rulebook release's folder,
// GRAGAS_DEV_RELEASES (docs/checks.md), under the runner account's Go path.
const releasesFolderLine = `echo "GRAGAS_DEV_RELEASES=$(go env GOPATH)/gragas-releases" >> "$GITHUB_ENV"`

// releasesFolderProblems is what is wrong with how the workflow text names its releases folder: no
// "releases folder" step that writes releasesFolderLine, a step after it other than "tools", which
// places the release there, or a step that hands the runner's disk to another owner, icacls
// /setowner, in the place of the variable.
func releasesFolderProblems(text string) []string {
	var out []string
	_, rest, ok := strings.Cut(text, "      - name: releases folder\n")
	if !ok {
		out = append(out, "it has no releases folder step")
	} else {
		step, next, _ := strings.Cut(rest, "\n      - name: ")
		if !strings.Contains(step, releasesFolderLine) {
			out = append(out, "its releases folder step does not write "+releasesFolderLine)
		}
		if !strings.HasPrefix(next, "tools\n") {
			out = append(out, "its releases folder step is not followed by the tools step, which places the release")
		}
	}
	return append(out, ownerProblems(text)...)
}

// ownerProblems is what is wrong with how the workflow text treats the runner's disk: a step that hands it to
// another owner, icacls /setowner.
func ownerProblems(text string) []string {
	if strings.Contains(text, "/setowner") {
		return []string{"it changes an owner on the runner's disk with icacls /setowner"}
	}
	return nil
}

// TestEveryWorkflowThatPlacesTheReleaseNamesItsFolder: test.yml, release-tier.yml and
// long-runs.yml, each with a Windows leg whose checkout's volume root another account owns, name the
// releases folder by GRAGAS_DEV_RELEASES before their tools step, and none changes an owner on the
// runner's disk. Plants: release-tier.yml with no releases folder step, test.yml with a step between
// it and its tools step, and test.yml with an icacls /setowner step back. Risk: pin-place refused on
// the Windows leg, or the trust walk's refusal answered by loosening the disk it walks.
func TestEveryWorkflowThatPlacesTheReleaseNamesItsFolder(t *testing.T) {
	t.Parallel()
	texts := map[string]string{}
	for _, name := range []string{".github/workflows/release-tier.yml", longRunsFile} {
		texts[name] = read(t, name)
		for _, p := range releasesFolderProblems(texts[name]) {
			t.Errorf("%s: %s", name, p)
		}
	}
	// test.yml runs on Linux alone, through the shared workflow, and places no release of its own: it has no
	// releases folder step to hold, and only the owner change is still refused in it.
	test := read(t, ".github/workflows/test.yml")
	for _, p := range ownerProblems(test) {
		t.Errorf(".github/workflows/test.yml: %s", p)
	}
	rel := texts[".github/workflows/release-tier.yml"]
	plants := []struct {
		name, text, from, to string
		problems             func(string) []string
	}{
		{"release-tier.yml with no releases folder step", rel, "      - name: releases folder\n", "      - name: releases\n", releasesFolderProblems},
		{"release-tier.yml with a step between it and its tools step", rel, "      - name: tools\n", "      - name: go vet\n        run: go vet ./...\n      - name: tools\n", releasesFolderProblems},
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
