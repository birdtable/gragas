package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// unnamedRow is the one row that says the hook and CI lines that name no file
// were not checked.
const unnamedRow = "wiring not checked: the pre-commit hook, the pre-push hook, the CI line, as the wiring names no file for them"

// TestTheLinesThatNameNoFileAreOneRowNamingNoTool: the hook and CI lines name
// no file, so they are not read for and are said once, in one row naming no
// tool, and the run ends done. Risk: a line gragas cannot read is passed as
// checked, or said missing.
func TestTheLinesThatNameNoFileAreOneRowNamingNoTool(t *testing.T) {
	t.Parallel()
	files := map[string]string{"Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	var rows []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "wiring") {
			rows = append(rows, n)
		}
	}
	if len(rows) != 1 || rows[0].Tool != "" || rows[0].Msg != unnamedRow {
		t.Errorf("rows %+v, want one naming no tool: %q", rows, unnamedRow)
	}
	if f := ofKind(got, model.GateWiringMissing); len(f) != 0 || len(got.Wiring) != 0 {
		t.Errorf("wiring-missing %+v, wiring %+v, of lines that name no file", f, got.Wiring)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q, want done", got.Word())
	}
}

// TestAWiringThatCannotBeMadeIsOneRow: when the wiring value cannot be made
// (here a line maker that refuses a word), no line is read for, nothing is
// said missing, one row naming no tool says the wiring was not checked and
// why, and the run still ends done. Risk: a wiring that fails to build
// passes as checked, or ends a check that is otherwise sound. Planted
// failure: the error dropped, or returned as the check's.
func TestAWiringThatCannotBeMadeIsOneRow(t *testing.T) {
	t.Parallel()
	files := map[string]string{"Taskfile.yml": taskfileWith}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	a := asked()
	a.Line = func([]string) (string, error) { return "", errors.New("a word no line can carry") }
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatalf("the check ends on a wiring it cannot make: %v", err)
	}
	var rows []model.NotChecked
	for _, n := range got.NotChecked {
		if strings.Contains(n.Msg, "wiring") {
			rows = append(rows, n)
		}
	}
	if len(rows) != 1 || rows[0].Tool != "" || !strings.HasPrefix(rows[0].Msg, "the wiring was not checked: ") ||
		!strings.Contains(rows[0].Msg, "a word no line can carry") {
		t.Errorf("rows %+v, want one naming no tool that says the wiring was not checked and why", rows)
	}
	if f := ofKind(got, model.GateWiringMissing); len(f) != 0 || len(got.Wiring) != 0 {
		t.Errorf("wiring-missing %+v, wiring %+v, of a wiring not made", f, got.Wiring)
	}
	if got.Word() != model.Done {
		t.Errorf("the check ends %q, want done", got.Word())
	}
}
