package coreapi

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestTheLandTaskIsHeldToACIJob: a Taskfile's land task proves nothing before
// main unless a CI job runs it so that its failing counts. Where gragas cannot
// read what a job runs, or there is no workflow, a row says so and nothing is
// found. Risk: a project whose land task nobody calls is told it lands by it,
// or one that lands by a CI gragas cannot read is told it does not.
func TestTheLandTaskIsHeldToACIJob(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/tiers.json")
	if err != nil {
		t.Fatal(err)
	}
	tiers, err := tierRows(data)
	if err != nil {
		t.Fatal(err)
	}
	const (
		taskfile  = "version: '3'\ntasks:\n  landing:\n    cmds:\n      - task: pre-push\n      - task: full\n"
		lands     = "on: [pull_request]\njobs:\n  land:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v5\n      - run: task landing\n"
		other     = "on: [pull_request]\njobs:\n  lint:\n    runs-on: ubuntu-latest\n    steps:\n      - run: task lint\n"
		elsewhere = "on: [pull_request]\njobs:\n  ci:\n    uses: acme/ci/.github/workflows/go.yml@v1\n"
		action    = "on: [pull_request]\njobs:\n  own:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v5\n      - uses: ./.github/actions/land\n"
	)
	for name, c := range map[string]struct {
		flows     map[string]string
		found, at string // the finding's words and its file, empty where there is none
		unread    string // the row's words, empty where there is none
	}{
		"a job runs it":                      {flows: map[string]string{"ci.yml": lands}},
		"the second workflow runs it":        {flows: map[string]string{"a.yml": other, "b.yaml": lands}},
		"one runs it beside one not read":    {flows: map[string]string{"a.yml": elsewhere, "b.yml": lands}},
		"a merge queue runs it":              {flows: map[string]string{"ci.yml": strings.Replace(lands, "pull_request", "merge_group", 1)}},
		"no job runs it":                     {flows: map[string]string{"ci.yml": other}, found: "no job in .github/workflows runs \"task landing\"", at: "Taskfile.yml"},
		"only a person starts it":            {flows: map[string]string{"ci.yml": strings.Replace(lands, "pull_request", "workflow_dispatch", 1)}, found: "starts it whatever files changed", at: ".github/workflows/ci.yml"},
		"its failing is swallowed":           {flows: map[string]string{"ci.yml": strings.Replace(lands, "task landing", "task landing || true", 1)}, found: "so that its failing counts", at: ".github/workflows/ci.yml"},
		"its step is under a condition":      {flows: map[string]string{"ci.yml": lands + "        if: github.actor == 'x'\n"}, found: "its step has if", at: ".github/workflows/ci.yml"},
		"a longer task name":                 {flows: map[string]string{"ci.yml": strings.Replace(lands, "task landing", "task landing-notes", 1)}, found: "so that its failing counts", at: ".github/workflows/ci.yml"},
		"a job runs another workflow":        {flows: map[string]string{"ci.yml": elsewhere}, unread: "the job ci in .github/workflows/ci.yml runs another workflow"},
		"a person starts the other workflow": {flows: map[string]string{"ci.yml": strings.Replace(elsewhere, "pull_request", "workflow_dispatch", 1)}, found: "no job in .github/workflows", at: "Taskfile.yml"},
		"a job runs the project's action":    {flows: map[string]string{"ci.yml": action}, unread: "the job own in .github/workflows/ci.yml runs the project's own action ./.github/actions/land"},
		"one runs it beside an action":       {flows: map[string]string{"a.yml": action, "b.yml": lands}},
		"a person starts the action":         {flows: map[string]string{"ci.yml": strings.Replace(action, "pull_request", "workflow_dispatch", 1)}, found: "no job in .github/workflows", at: "Taskfile.yml"},
		"a workflow that is no mapping":      {flows: map[string]string{"ci.yml": "- a\n"}, unread: ".github/workflows/ci.yml cannot be read"},
		"no workflow":                        {unread: "there is no workflow in .github/workflows"},
		"a file that is no workflow":         {flows: map[string]string{"notes.md": "task landing\n"}, unread: "there is no workflow in .github/workflows"},
	} {
		repo := fstest.MapFS{"go.mod": {Data: []byte("module x\n")}, "Taskfile.yml": {Data: []byte(taskfile)}}
		for file, text := range c.flows {
			repo[".github/workflows/"+file] = &fstest.MapFile{Data: []byte(text)}
		}
		res := audit.CheckTiers(audit.TierInput{
			Repo: repo, Sources: []audit.Source{{Tool: audit.TaskTool, Files: []string{"Taskfile.yml"}}}, Tiers: tiers, CI: ciRuns(ShippedWords().read, repo, nil, nil),
		})
		var found, unread []string
		for _, f := range res.Findings {
			if f.Key == "land landing in CI" {
				found = append(found, f.File+": "+f.Missing)
			}
		}
		for _, n := range res.NotChecked {
			if strings.HasPrefix(n.Why, "whether a CI job runs") {
				unread = append(unread, n.Why)
			}
		}
		if !oneOrNone(found, c.found) || c.found != "" && !strings.HasPrefix(found[0], c.at+": ") {
			t.Errorf("%s: found %q, want %q in %s", name, found, c.found, c.at)
		}
		if !oneOrNone(unread, c.unread) {
			t.Errorf("%s: not checked %q, want %q", name, unread, c.unread)
		}
	}
}

// oneOrNone is whether got is one text that holds want, or none where want is empty.
func oneOrNone(got []string, want string) bool {
	if want == "" {
		return len(got) == 0
	}
	return len(got) == 1 && strings.Contains(got[0], want)
}
