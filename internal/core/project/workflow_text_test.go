package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

const (
	printedFile = ".github/workflows/gragas.yml"
	checkInCI   = "gragas check --ci"
)

// TestThePrintedWorkflowRunsTheCheck: the workflow init prints is read as one
// whose job runs gragas check --ci so that its failing counts. Risk: a person
// saves the file gragas gave, and check says the line is missing.
func TestThePrintedWorkflowRunsTheCheck(t *testing.T) {
	t.Parallel()
	words := ciWords(t)
	if got := words.ReadCIRun(printedFile, []byte(words.Workflow), checkInCI, "."); !got.Held {
		t.Errorf("the printed workflow: %+v", got)
	}
}

// TestAToolsLineIsSafeAfterThePrintedWorkflow: a tool's line put at the end of
// the printed workflow stands directly after the check, in a job that holds
// nothing to take. Risk: gragas prints a workflow its own tools' lines cannot
// be added to, and a person loosens the job to get by.
func TestAToolsLineIsSafeAfterThePrintedWorkflow(t *testing.T) {
	t.Parallel()
	words := ciWords(t)
	const table = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	const text = "node rules/run.mjs --table " + table
	data := strings.TrimSuffix(words.Workflow, "\n") + "\n      - run: " + text + "\n"
	places, unread := words.ReadCIPlaces([]byte(data), project.CILine{Text: text, Start: "rules/run.mjs", Table: table, Check: checkInCI, Folder: "."})
	if unread != "" || len(places) != 1 || !places[0].Held() {
		t.Errorf("unread %q, places %+v", unread, places)
	}
}
