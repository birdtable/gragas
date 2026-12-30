package project_test

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/ordered"
)

// repoText is the text of a file of this repository.
func repoText(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("../../.."), name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestTheHandbooksScheduledWorkflowIsThePrintedOne holds the weekly workflow of
// docs/checks.md to the text init prints. Risk: a person copies an older form
// from the page. Planted failure: a line of either changed alone.
func TestTheHandbooksScheduledWorkflowIsThePrintedOne(t *testing.T) {
	t.Parallel()
	_, section, found := strings.Cut(repoText(t, "docs/checks.md"), "\n## A newer release, once a week\n")
	section, _, _ = strings.Cut(section, "\n## ")
	blocks := strings.Split(section, "```yaml\n")
	if !found || len(blocks) != 2 {
		t.Fatalf("docs/checks.md: section found %t, with %d yaml blocks, want one", found, len(blocks)-1)
	}
	got, _, _ := strings.Cut(blocks[1], "```\n")
	if want := ciWords(t).UpgradeWorkflow; got != want {
		t.Errorf("docs/checks.md shows:\n%s\nwant the workflow init prints:\n%s", got, want)
	}
}

// TestTheScheduledWorkflowOnlyAsks: the weekly workflow runs on its schedule
// alone, reads the repository and no more, holds no secret, approves nothing and
// writes nothing to the project, and its steps up to the last are the first
// steps of the workflow that checks, word for word. Risk: a job nobody watches
// that can do more than ask, or that installs gragas in a way of its own.
// Planted failure: a trigger, a permission or --apply added, or an install step
// written out a second time and changed.
func TestTheScheduledWorkflowOnlyAsks(t *testing.T) {
	t.Parallel()
	words := ciWords(t)
	text := words.UpgradeWorkflow
	type step struct {
		Name string            `json:"name"`
		Uses string            `json:"uses"`
		With map[string]any    `json:"with"`
		Run  string            `json:"run"`
		Env  map[string]string `json:"env"`
	}
	type job struct {
		Permissions map[string]string `json:"permissions"`
		Env         map[string]string `json:"env"`
		Steps       []step            `json:"steps"`
	}
	type workflow struct {
		On          any               `json:"on"`
		Permissions map[string]string `json:"permissions"`
		Jobs        map[string]job    `json:"jobs"`
	}
	var weekly workflow
	tree, err := ordered.ParseTextKeys([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(ordered.JSON(tree, 0)), &weekly); err != nil {
		t.Fatal(err)
	}
	on, _ := weekly.On.(map[string]any)
	if times, _ := on["schedule"].([]any); len(on) != 1 || len(times) != 1 {
		t.Errorf("it starts on %v, want one schedule alone", weekly.On)
	}
	if !maps.Equal(weekly.Permissions, map[string]string{"contents": "read"}) {
		t.Errorf("its permissions are %v, want contents: read alone", weekly.Permissions)
	}
	if len(weekly.Jobs) != 1 || !maps.Equal(weekly.Jobs["gragas"].Permissions, map[string]string{"contents": "read"}) {
		t.Fatalf("its jobs are %v, want one whose permissions are contents: read alone", weekly.Jobs)
	}
	for _, never := range []string{"secrets.", "github.token", "--apply", "approve", "GITHUB_TOKEN"} {
		if strings.Contains(strings.ReplaceAll(text, "approves no plugin", ""), never) {
			t.Errorf("it holds %q", never)
		}
	}
	steps := weekly.Jobs["gragas"].Steps
	last := len(steps) - 1
	if last < 1 || steps[last].Run != "gragas upgrade" {
		t.Fatalf("its steps are %+v, want the last to run gragas upgrade", steps)
	}
	shared := func(whole string) string {
		_, after, _ := strings.Cut(whole, "\npermissions:\n")
		return after
	}
	head, _, _ := strings.Cut(shared(text), "      # Where the rulebook's source")
	if !strings.Contains(head, "        run: |\n") || !strings.Contains(head, "curl ") || !strings.HasPrefix(shared(words.Workflow), head) {
		t.Errorf("its job starts:\n%s\nwant the start of the workflow that checks", head)
	}
}

// TestAWordsFileWhoseWorkflowsShareNoJobIsRefused: the scheduled workflow is
// given whole or not at all. Risk: init prints one with no install, or with the
// line that stands for it. Planted failure: a place or an end not looked for.
func TestAWordsFileWhoseWorkflowsShareNoJobIsRefused(t *testing.T) {
	t.Parallel()
	whole := repoText(t, "internal/host/assets/audit/ci_words.json")
	const (
		place = "    \"{shared_job}\",\n"
		first = "    \"permissions:\""
		last  = "    \"      - name: fetch the rulebook's release\""
		open  = "  \"shared_job\": [\n"
	)
	for name, change := range map[string][2]string{
		"no place":          {place, ""},
		"two places":        {place, place + place},
		"no scheduled text": {`"upgrade_workflow": [`, `"another": [`},
		"a first line gone": {open + first, open + `    "nothing:"`},
		"a last line gone":  {first + ",\n" + last + "\n", first + ",\n    \"another\"\n"},
		"one end alone":     {open + first + ",\n", open},
		"the ends turned":   {first + ",\n" + last + "\n", last + ",\n" + first + "\n"},
	} {
		planted := strings.Replace(whole, change[0], change[1], 1)
		if planted == whole {
			t.Fatalf("%s: the plant changed nothing", name)
		}
		if words, err := project.ParseWords([]byte(planted)); err == nil {
			t.Errorf("%s: taken, with the text\n%s", name, words.UpgradeWorkflow)
		}
	}
}

// TestAToolsFileStepWithNoPlaceForItsEntriesIsRefused: the step that writes a
// job's tools file says where the entries go. Risk: a job that writes a tools
// file naming no program. Planted failure: the place not looked for.
func TestAToolsFileStepWithNoPlaceForItsEntriesIsRefused(t *testing.T) {
	t.Parallel()
	whole := repoText(t, "internal/host/assets/audit/ci_words.json")
	planted := strings.Replace(whole, project.ToolsPlace, "", 1)
	if planted == whole {
		t.Fatal("the plant changed nothing")
	}
	if _, err := project.ParseWords([]byte(planted)); err == nil {
		t.Error("taken")
	}
}
