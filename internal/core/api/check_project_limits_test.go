package coreapi_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAFilePastAYAMLLimitNeverPassesACheck: a project with no finding that
// fails gets one when its workflow, its Taskfile or its exemptions file is past
// the level limit. Risk: a refused file is taken for an empty one and the check
// passes.
func TestAFilePastAYAMLLimitNeverPassesACheck(t *testing.T) {
	t.Parallel()
	deep := "a: " + strings.Repeat("[", 201) + "\n"
	for _, file := range []string{"", wiredCI, "Taskfile.yml", "gate/exemptions.yaml"} {
		files := maps.Clone(cleanOfTiers(t))
		if file != "" {
			files[file] += deep
		}
		got := heldUnderParts(t, []string{"gates", "go"}, files, nil)
		failing := slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool { return !f.Fails() })
		said, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if (file != "") != (len(failing) != 0) {
			t.Errorf("%q: findings that fail: %+v\nrows: %+v", file, failing, got.NotChecked)
		}
		if file != "" && !strings.Contains(string(said), "open levels") {
			t.Errorf("%q: the limit is not named: %+v", file, failing)
		}
	}
}

// TestTheWorkflowPastAYAMLLimitIsTheOneNamed: the finding of a workflow past
// the limit stands at that workflow, and there is none where another workflow
// holds the land task. Risk: it names a file that was read, or fails a project
// whose own workflow is good.
func TestTheWorkflowPastAYAMLLimitIsTheOneNamed(t *testing.T) {
	t.Parallel()
	const deepFile = ".github/workflows/a.yml"
	for name, c := range map[string]struct {
		ci     string
		places []string
	}{
		"beside a workflow with a fault": {ciFile("      - run: " + wiredCILine + "\n      - run: task landing || true\n"), []string{deepFile}},
		"beside the workflow that holds": {"", nil},
	} {
		files := maps.Clone(cleanOfTiers(t))
		files[deepFile] = "a: " + strings.Repeat("[", 201) + "\n"
		if c.ci != "" {
			files[wiredCI] = c.ci
		}
		var places []string
		for _, f := range heldUnderParts(t, []string{"gates", "go"}, files, nil).Findings {
			if f.Fails() && strings.Contains(f.Msg, "open levels") {
				places = append(places, f.File)
			}
		}
		if !slices.Equal(places, c.places) {
			t.Errorf("%s: the limit is named at %q, want %q", name, places, c.places)
		}
	}
}
