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
// proposes 0.0.0, which is let through.
// Planted failure: a grid proven by 0.2.0.
func TestAReleaseNamesNoEngineTooOldToReadIt(t *testing.T) {
	t.Parallel()
	named := regexp.MustCompile(`("minimum_engine": ?)"[^"]*"`)
	for found, refused := range map[string]bool{"0.2.0": true, "0.0.0": false, model.DocumentsEngine: false} {
		t.Run(found, func(t *testing.T) {
			t.Parallel()
			grid := fixtureGrid(t, fixtureBundleDoc(t))
			if !named.MatchString(grid) {
				t.Fatal("the fixture's grid names no minimum_engine")
			}
			change := map[string]string{proof.Path: named.ReplaceAllString(grid, `${1}"`+found+`"`)}
			p, root := fixtureWorldIn(t, "repo", unblocked(t, change), porttest.Repo{})
			_, err := coreapi.PlanRelease(t.Context(), p, planAsk(t, root, coreapi.Releases{Contracts: p.Schema}))
			r, ok := errors.AsType[*release.Refusal](err)
			if !refused {
				if err != nil {
					t.Errorf("PlanRelease = %v, want a plan", err)
				}
				return
			}
			if !ok || !strings.Contains(r.Msg, found) || !strings.Contains(r.Msg, model.DocumentsEngine) || !strings.Contains(r.Hint, "gragas prove") {
				t.Errorf("PlanRelease = %v, want it refused naming %s and %s, with prove as the way", err, found, model.DocumentsEngine)
			}
		})
	}
}
