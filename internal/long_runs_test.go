package internal

import (
	"encoding/json"
	"maps"
	"slices"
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
		{"a write token on a long run", "  heavy:\n    runs-on: ubuntu-latest\n", "  heavy:\n    permissions:\n      contents: write\n    runs-on: ubuntu-latest\n"},
		{"no keeper", "  keeper:\n", "  keeperx:\n"},
		{"a job that ignores the plan", "  heavy:\n    needs: plan\n", "  heavy:\n"},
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
