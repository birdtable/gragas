package internal

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// releaseTierWorkflow is the part of release-tier.yml, and of long-runs.yml, the nightly and its record are held by.
type releaseTierWorkflow struct {
	On struct {
		Schedule []struct {
			Cron string `json:"cron"`
		} `json:"schedule"`
		WorkflowCall map[string]any `json:"workflow_call"`
	} `json:"on"`
	Jobs map[string]releaseTierJob `json:"jobs"`
}

type releaseTierJob struct {
	Needs []string          `json:"needs"`
	If    string            `json:"if"`
	Uses  string            `json:"uses"`
	Steps []releaseTierStep `json:"steps"`
}

type releaseTierStep struct {
	Name string         `json:"name"`
	Uses string         `json:"uses"`
	Env  map[string]any `json:"env"`
	With map[string]any `json:"with"`
	Run  string         `json:"run"`
}

// releaseTierProblems are the findings on release-tier.yml: it has no schedule of its own and is called, so
// long-runs.yml's schedule is the one nightly; every sha it reads is the input's or, on a call without one, the
// run's own; its record job, on the nightly call alone, uploads release-tier-<sha> with the run, the sha and the
// tier's result, whatever the legs ended but a cancel; and the record's reader is told to count long-runs.yml's run.
func releaseTierProblems(text string, w releaseTierWorkflow) []string {
	var out []string
	if len(w.On.Schedule) != 0 {
		out = append(out, "release-tier.yml has a schedule of its own: long-runs.yml's schedule is the one nightly")
	}
	if w.On.WorkflowCall == nil {
		out = append(out, "release-tier.yml is not callable, so long-runs.yml's nightly cannot run it")
	}
	if !strings.Contains(text, "repository's long-runs.yml, event schedule, branch main, head the record's sha, completed with") {
		out = append(out, "release-tier.yml does not tell a reader to count the record of long-runs.yml's nightly run, on main, at that sha, with success")
	}
	if n := strings.Count(text, "${{ inputs.sha }}"); n > 0 {
		out = append(out, "release-tier.yml reads ${{ inputs.sha }} alone in "+strconv.Itoa(n)+" places, which the nightly leaves empty")
	}
	rec, ok := w.Jobs["record"]
	if !ok {
		return append(out, "release-tier.yml has no record job")
	}
	if !slices.Equal(rec.Needs, []string{"tier"}) {
		out = append(out, "the record job does not wait for the tier's legs")
	}
	if rec.If != "${{ !cancelled() && github.event_name == 'schedule' }}" {
		out = append(out, "the record job runs on "+rec.If+", not on the nightly call whatever its legs ended")
	}
	var write, upload *releaseTierStep
	for i := range rec.Steps {
		switch s := &rec.Steps[i]; {
		case strings.HasPrefix(s.Uses, "actions/upload-artifact@"):
			upload = s
		case s.Run != "":
			write = s
		}
	}
	if write == nil || write.Env["SHA"] != "${{ github.sha }}" || write.Env["RESULT"] != "${{ needs.tier.result }}" || write.Env["RUN"] != "${{ github.run_id }}" {
		out = append(out, "the record job does not write the run, the sha and the tier's result")
	}
	if upload == nil || upload.With["name"] != "release-tier-${{ github.sha }}" || upload.With["if-no-files-found"] != "error" {
		out = append(out, "the record job does not upload release-tier-<sha>, refusing an empty upload")
	}
	return out
}

// nightlyCallProblems are the findings on long-runs.yml's side: its schedule is the one nightly, and its
// release-tier job calls release-tier.yml, whose record job runs on that call.
func nightlyCallProblems(l releaseTierWorkflow) []string {
	var out []string
	if len(l.On.Schedule) != 1 {
		out = append(out, "long-runs.yml has no nightly schedule, so release-tier.yml's record is never written")
	}
	if l.Jobs["release-tier"].Uses != "./.github/workflows/release-tier.yml" {
		out = append(out, "long-runs.yml's release-tier job does not call release-tier.yml, so the nightly writes no record")
	}
	return out
}

// TestTheNightlyReleaseTierRecordsItsRun holds the nightly release tier and the record a tag reads.
// Planted failures: a schedule of its own, no call, a reader that names release-tier.yml, a bare inputs.sha, the
// record on every event, an upload named for no sha, and a long-runs.yml with no nightly or no call.
func TestTheNightlyReleaseTierRecordsItsRun(t *testing.T) {
	t.Parallel()
	const path = ".github/workflows/release-tier.yml"
	text := read(t, path)
	var w, l releaseTierWorkflow
	workflowInto(t, path, &w)
	workflowInto(t, ".github/workflows/long-runs.yml", &l)
	for _, p := range releaseTierProblems(text, w) {
		t.Error(p)
	}
	for _, p := range nightlyCallProblems(l) {
		t.Error(p)
	}
	record := func(change func(job *releaseTierJob)) releaseTierWorkflow {
		p := w
		p.Jobs = maps.Clone(w.Jobs)
		job := p.Jobs["record"]
		job.Steps = slices.Clone(job.Steps)
		for i := range job.Steps {
			job.Steps[i].With = maps.Clone(job.Steps[i].With)
		}
		change(&job)
		p.Jobs["record"] = job
		return p
	}
	scheduled := w
	scheduled.On.Schedule = []struct {
		Cron string `json:"cron"`
	}{{Cron: "43 3 * * *"}}
	uncallable := w
	uncallable.On.WorkflowCall = nil
	unscheduledNightly := l
	unscheduledNightly.On.Schedule = nil
	uncalled := l
	uncalled.Jobs = maps.Clone(l.Jobs)
	uncalled.Jobs["release-tier"] = releaseTierJob{Uses: "./.github/workflows/other.yml"}
	plants := map[string]struct {
		text string
		w    releaseTierWorkflow
	}{
		"own schedule":                    {text, scheduled},
		"no call":                         {text, uncallable},
		"reader names the tier's own run": {strings.Replace(text, "repository's long-runs.yml, event schedule", "repository's release-tier.yml, event schedule", 1), w},
		"bare input sha":                  {strings.Replace(text, "${{ inputs.sha || github.sha }}", "${{ inputs.sha }}", 1), w},
		"every event":                     {text, record(func(job *releaseTierJob) { job.If = "${{ !cancelled() }}" })},
		"no sha": {text, record(func(job *releaseTierJob) {
			for i := range job.Steps {
				if job.Steps[i].With != nil {
					job.Steps[i].With["name"] = "release-tier"
				}
			}
		})},
	}
	for name, p := range plants {
		if len(releaseTierProblems(p.text, p.w)) == 0 {
			t.Errorf("plant %q: the check found nothing", name)
		}
	}
	for name, p := range map[string]releaseTierWorkflow{"long-runs.yml with no nightly": unscheduledNightly, "long-runs.yml with no call": uncalled} {
		if len(nightlyCallProblems(p)) == 0 {
			t.Errorf("plant %q: the check found nothing", name)
		}
	}
}

// TestTheReleaseTierRunsLinuxMacOSArm64AndWindows holds that release-tier.yml's test matrix is
// ubuntu-latest, windows-latest and macos-latest alone, and names no Intel pool (macos-26-intel),
// which long-runs.yml's os job, the nightly's, tests. Planted: the file with an Intel leg added
// names it. Risk: a release run that holds an Intel runner the gate no longer runs on a pull request.
func TestTheReleaseTierRunsLinuxMacOSArm64AndWindows(t *testing.T) {
	t.Parallel()
	text := read(t, ".github/workflows/release-tier.yml")
	var w struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					OS []string `json:"os"`
				} `json:"matrix"`
			} `json:"strategy"`
		} `json:"jobs"`
	}
	ciDocInto(t, text, &w)
	got := w.Jobs["tier"].Strategy.Matrix.OS
	if want := []string{"ubuntu-latest", "windows-latest", "macos-latest"}; !slices.Equal(got, want) {
		t.Errorf("release-tier.yml's tier matrix runs %q, want %q", got, want)
	}
	planted := strings.Replace(text, "os: [ubuntu-latest, windows-latest, macos-latest]", "os: [ubuntu-latest, windows-latest, macos-latest, macos-26-intel]", 1)
	if planted == text {
		t.Fatalf("release-tier.yml's os axis moved under the plant")
	}
	var p struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					OS []string `json:"os"`
				} `json:"matrix"`
			} `json:"strategy"`
		} `json:"jobs"`
	}
	ciDocInto(t, planted, &p)
	if slices.Equal(p.Jobs["tier"].Strategy.Matrix.OS, got) {
		t.Errorf("an Intel leg added reads as the real matrix: the test reads nothing")
	}
}
