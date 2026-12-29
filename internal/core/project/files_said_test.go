package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARecordsRefusalSaysNoLogin: no refusal of the state file,
// the baselines or the held checks says a login in a word it quotes, or in the id it names a row
// by, and a listed name is hidden before the word is escaped. Risk: a
// credential written into a record is printed.
func TestARecordsRefusalSaysNoLogin(t *testing.T) {
	t.Parallel()
	const bad = lockLogin
	state := func(s model.ProjectState) error {
		s.Format = project.StateFormat
		data, err := project.RenderState(s)
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.ParseState("state.json", data)
		return err
	}
	stamp := model.Stamp{By: "alex", On: "2026-01-02"}
	baselines := func(rows ...model.Baseline) error {
		data, err := project.RenderBaselines(model.Baselines{Format: project.BaselinesFormat, Baselines: rows})
		if err != nil {
			t.Fatal(err)
		}
		_, err = project.ParseBaselines("baselines.json", data)
		return err
	}
	held := func(file string) error {
		_, err := project.ParseHeldChecks("checks.json", []byte(`{"checks":[{"command":"c","rule":"a.b.1","wired":{"file":"`+file+`"}}],"format":1}`+"\n"))
		return err
	}
	base := model.Baseline{ID: bad, Rule: "r", Tool: "lint-a", Count: 1, Owner: "alex", ZeroBy: "2026-02-01", Created: stamp, Counted: stamp}
	due := base
	due.ZeroBy = bad
	for name, err := range map[string]error{
		"a step":              state(model.ProjectState{Tools: []model.StateTool{{Name: bad, Version: "1", Step: bad}}}),
		"a release twice":     state(model.ProjectState{Withdrawn: []model.WithdrawnList{{Source: "s", Read: "2026-01-02", Releases: []string{bad, bad}}}}),
		"a day read":          state(model.ProjectState{Withdrawn: []model.WithdrawnList{{Source: "s", Read: bad}}}),
		"a baseline's day":    baselines(due),
		"a held check's file": held("zq@example.com/x"),
		"a baseline twice":    baselines(base, base),
	} {
		if err == nil || strings.Contains(err.Error(), "bob:zq") || strings.Contains(err.Error(), "zq@") {
			t.Errorf("%s: %v", name, err)
		}
	}
	err := state(model.ProjectState{Tools: []model.StateTool{{Name: "a", Version: "1", Step: "x\tzorbquux"}}})
	fe, ok := errors.AsType[*project.FileError](err)
	if !ok {
		t.Fatalf("a name behind an escape: %v", err)
	}
	fe.Mask(func(s string) string { return strings.ReplaceAll(s, "x\tzorbquux", "<name>") })
	if strings.Contains(fe.Msg, "zorbquux") || !strings.Contains(fe.Msg, "<name>") {
		t.Errorf("a name behind an escape: %q", fe.Msg)
	}
}
