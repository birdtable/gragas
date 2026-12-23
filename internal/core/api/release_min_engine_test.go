package coreapi_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseNamesNoEngineTooOldToReadIt: the release writes documents of
// this contract, so the oldest engine it names, the grid's proposal before
// the book's own, is one that reads them. A build that names no release
// proposes 0.0.0, which is let through where such a build releases, and
// nowhere else.
// Planted failure: a grid proven by 0.4.0.
func TestAReleaseNamesNoEngineTooOldToReadIt(t *testing.T) {
	t.Parallel()
	named := regexp.MustCompile(`("minimum_engine": ?)"[^"]*"`)
	for name, row := range map[string]struct {
		found, engine string
		refused       bool
	}{
		"older":                        {"0.4.0", "0.5.0", true},
		"unnamed, by a release":        {"0.0.0", "0.5.0", true},
		"unnamed, by an unnamed build": {"0.0.0", "0.0.0", false},
		"the floor":                    {model.DocumentsEngine, "0.5.0", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			grid := fixtureGrid(t, fixtureBundleDoc(t))
			if !named.MatchString(grid) {
				t.Fatal("the fixture's grid names no minimum_engine")
			}
			change := map[string]string{proof.Path: named.ReplaceAllString(grid, `${1}"`+row.found+`"`)}
			w, root := releasableWorld(t, "repo", unblocked(t, change), porttest.Repo{})
			p := w.Ports()
			ask := checkersAsk(t, root, coreapi.Releases{Contracts: p.Schema})
			ask.Engine = row.engine
			_, err := coreapi.PlanRelease(t.Context(), p, ask)
			r, ok := errors.AsType[*release.Refusal](err)
			if !row.refused {
				if err != nil {
					t.Errorf("PlanRelease = %v, want a plan", err)
				}
				return
			}
			if !ok || !strings.Contains(r.Msg, row.found) || !strings.Contains(r.Msg, model.DocumentsEngine) || !strings.Contains(r.Hint, "gragas prove") {
				t.Errorf("PlanRelease = %v, want it refused naming %s and %s, with prove as the way", err, row.found, model.DocumentsEngine)
			}
		})
	}
}
