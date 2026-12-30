package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// fixtureHealth is the health of the contract fixture's rulebook at 1.2.0,
// computed by HealthOf from the book, history and coverage the bundle's
// assembly holds, and the proof grid and standing of each rule the contract
// fixture's bundle carries: the assembly runs no proof, so its own grid is all
// not run and would mark every binding unproven. The release date is the
// bundle's own, never a clock's.
func fixtureHealth(t *testing.T) (release.Health, model.Bundle, releaseFacts) {
	t.Helper()
	b, _ := fixtureAssembled(t, "health/repo", true)
	doc := fixtureFacts(t)
	var grid model.ProofGrid
	for _, c := range doc.ProofGrid {
		grid.Cells = append(grid.Cells, model.Cell{Binding: string(c.Binding), ToolVersion: string(c.ToolVersion), Result: model.Truth(c.Result)})
	}
	var held []model.Held
	for _, r := range doc.Rules {
		h := model.Held{Rule: model.RuleID(r.ID), Standing: model.Standing(r.Standing)}
		for _, m := range r.Marks {
			h.Marks = append(h.Marks, model.Mark(m))
		}
		held = append(held, h)
	}
	truth := release.HealthTruth{Coverage: b.Coverage, Held: held, ProofComplete: true}
	return release.HealthOf(truth, grid, b.Book, b.Book.History, b.Release.Date), b, doc
}

// TestTheFixtureOf120HasTheHealthItsGoldenHolds keeps the seven numbers of the
// fixture at its 1.2.0 release as a golden a person reads. The golden is
// written from CI's diff, never by hand.
func TestTheFixtureOf120HasTheHealthItsGoldenHolds(t *testing.T) {
	t.Parallel()
	h, b, _ := fixtureHealth(t)

	configtest.Golden(t, "health-fixture-1.2.0.golden", []byte(healthShown(b.Release.Version, h)))
}

// healthShown is h, the health of the release at version, as its golden holds it.
func healthShown(version string, h release.Health) string {
	var out strings.Builder
	fmt.Fprintf(&out, "health of the fixture at %s\n", version)
	for _, s := range h.Sets {
		fmt.Fprintf(&out, "set %s resolved=%t no-rules=%t\n", s.Label, s.Resolved, s.NoRules)
		for _, n := range s.Numbers {
			switch {
			case n.Value == nil:
				fmt.Fprintf(&out, "%s\tnull\t%s\n", n.Name, n.Reason)
			case n.Den > 0:
				fmt.Fprintf(&out, "%s\t%v\t%d/%d\n", n.Name, *n.Value, n.Num, n.Den)
			default:
				fmt.Fprintf(&out, "%s\t%v\n", n.Name, *n.Value)
			}
		}
	}
	return out.String()
}

// TestTheHealthOfTheFixtureIsTheSevenNumbersTheContractCarries holds HealthOf,
// over the contract fixture's own data, to the seven numbers of
// testdata/fixture_facts.json. The contract stands: the engine is held to it
// and never the other way. A rules-held that counted only the rules a passed
// proof holds, or an attention-size that counted the attention list's kinds,
// is red here.
func TestTheHealthOfTheFixtureIsTheSevenNumbersTheContractCarries(t *testing.T) {
	t.Parallel()
	h, _, doc := fixtureHealth(t)
	if doc.Release.Health == nil {
		t.Fatal("the contract fixture's release carries no health")
	}
	want := doc.Release.Health.Numbers
	got := h.Sets[0].Numbers
	if len(got) != len(want) {
		t.Fatalf("%d numbers, the contract carries %d", len(got), len(want))
	}
	for i, n := range got {
		if string(want[i].Name) != n.Name {
			t.Errorf("number %d is %s, the contract's is %s", i, n.Name, want[i].Name)
			continue
		}
		if n.Value == nil || want[i].Value == nil || *n.Value != *want[i].Value {
			t.Errorf("%s = %v (%q), the contract carries %v", n.Name, n.Value, n.Reason, want[i].Value)
		}
	}
}
