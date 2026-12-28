package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAFirstCheckWithNoCIFileEndsOnZero: a project with no CI file whose tool
// holds a must rule is told of the missing CI line, and that line ends nothing.
//
// Risk: a project is red at its first check.
// Planted: the missing CI step made a finding that fails or a rule not judged.
func TestAFirstCheckWithNoCIFileEndsOnZero(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.json": "{}\n"}
	got, _, err := (placedProject{
		files: files,
		install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
				book, ok := bookIn(data)
				book.Rules = append(book.Rules, model.Rule{ID: "go.errors.9", Status: model.Active, Strength: model.Must,
					Bindings: []model.Binding{{Tool: "standin", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
				return book, ok
			})
			w.SeedRepo(root, porttest.Repo{Index: files})
			p := reads(w, root)
			line := "standin run"
			p.Facts.Wiring = &plugin.Wiring{RunLine: &line}
			return p
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets) },
	}).check(t)
	if err != nil {
		t.Fatal(err)
	}
	asked := ofKind(got, model.GateWiringMissing)
	if !slices.ContainsFunc(asked, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "standin holds ") }) {
		t.Errorf("the CI line isn't listed: %+v", got.Findings)
	}
	if slices.ContainsFunc(asked, model.GateFinding.Fails) || len(ofKind(got, model.GateNotJudged)) != 0 || got.NotJudged() != 0 {
		t.Errorf("%d not judged: %+v", got.NotJudged(), got.Findings)
	}
}

// TestAFirstCheckWithNoPlaceNamedEndsOnZero: a must rule that waits for a
// place nobody named is listed with what it waits for, and ends nothing.
//
// Risk: a project is red over a folder it does not have.
// Planted: the waiting rule said as not judged.
func TestAFirstCheckWithNoPlaceNamedEndsOnZero(t *testing.T) {
	t.Parallel()
	e := placedWorld(t, "\n", nil)
	got, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), ".gragas/pin.json", e.ask)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(placeRows(got), "go.errors.1 waits for views") {
		t.Errorf("the waiting rule isn't listed:\n%s", placeRows(got))
	}
	if len(ofKind(got, model.GateNotJudged)) != 0 || got.NotJudged() != 0 {
		t.Errorf("%d not judged: %+v", got.NotJudged(), got.Findings)
	}
}
