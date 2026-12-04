package internal

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// releaseTierWorkflow is the part of release-tier.yml the nightly and its record are held by.
type releaseTierWorkflow struct {
	On struct {
		Schedule []struct {
			Cron string `json:"cron"`
		} `json:"schedule"`
	} `json:"on"`
	Jobs map[string]releaseTierJob `json:"jobs"`
}

type releaseTierJob struct {
	Needs []string          `json:"needs"`
	If    string            `json:"if"`
	Steps []releaseTierStep `json:"steps"`
}

type releaseTierStep struct {
	Name string            `json:"name"`
	Uses string            `json:"uses"`
	Env  map[string]string `json:"env"`
	With map[string]string `json:"with"`
	Run  string            `json:"run"`
}

// releaseTierProblems are the findings on release-tier.yml: it runs every night as well as by dispatch, every
// sha it reads is the input's or, at night, the run's own, and its record job, on the nightly alone, uploads
// release-tier-<sha> with the run, the sha and the tier's result, whatever the legs ended but a cancel.
func releaseTierProblems(text string, w releaseTierWorkflow) []string {
	var out []string
	if len(w.On.Schedule) != 1 {
		out = append(out, "release-tier.yml has no nightly schedule, so a tag has no record to read")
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
		out = append(out, "the record job runs on "+rec.If+", not on the nightly whatever its legs ended")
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

// TestTheNightlyReleaseTierRecordsItsRun holds the nightly release tier and the record a tag reads.
// Planted failures: no schedule, a bare inputs.sha, the record on every event, and an upload named for no sha.
func TestTheNightlyReleaseTierRecordsItsRun(t *testing.T) {
	t.Parallel()
	const path = ".github/workflows/release-tier.yml"
	text := read(t, path)
	var w releaseTierWorkflow
	workflowInto(t, path, &w)
	for _, p := range releaseTierProblems(text, w) {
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
	unscheduled := w
	unscheduled.On.Schedule = nil
	plants := map[string]struct {
		text string
		w    releaseTierWorkflow
	}{
		"no schedule":    {text, unscheduled},
		"bare input sha": {strings.Replace(text, "${{ inputs.sha || github.sha }}", "${{ inputs.sha }}", 1), w},
		"every event":    {text, record(func(job *releaseTierJob) { job.If = "${{ !cancelled() }}" })},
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
}
