package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestAClaimOfNoRuleRefusesThePin: the one call that judges the pin's lines of
// change judges its claims too.
func TestAClaimOfNoRuleRefusesThePin(t *testing.T) {
	t.Parallel()
	pin := model.Pin{Changes: []model.PinChange{{Rule: "go.none.1", By: &model.ClaimBy{Tool: "other", Rule: "x"}, Reason: "r", Line: 7}}}
	if _, err := changesOf("pin.json", pin, nil, "2026-12-31"); err == nil || !strings.Contains(err.Error(), "go.none.1 says nothing") {
		t.Errorf("want the claim refused, got %v", err)
	}
}

// TestAClaimOfARuleNotInForceDoesNothing: a claim of a rule in force is said
// among the claimed, and one of a draft is said to do nothing.
// Planted failure: the draft rule is counted as claimed.
func TestAClaimOfARuleNotInForceDoesNothing(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{
		{ID: "go.a.1", Strength: model.Must, Status: model.Active},
		{ID: "go.c.1", Strength: model.Must, Status: model.Proposed},
	}
	var l project.Loaded
	for i, r := range rules {
		l.Pin.Changes = append(l.Pin.Changes, model.PinChange{Rule: string(r.ID), By: &model.ClaimBy{Tool: "other", Rule: "x"}, Reason: "why", Line: i + 1})
	}
	got, err := changeChecks(l, rules, "2026-12-31", claimsSaid{mask: asIs}, model.ProjectCheck{})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"go.a.1: claimed by other x in . because why"}; !slices.Equal(got.Claimed, want) {
		t.Errorf("check says claimed %q, want %q", got.Claimed, want)
	}
	if want := []string{"claim of go.c.1: does nothing, as the rule is not in force"}; !slices.Equal(got.Exempt, want) {
		t.Errorf("check says %q, want %q", got.Exempt, want)
	}
}

// TestAnExampleNamedLikeAnOptionStaysAFile: the command is given ./ and the
// path, so it cannot read an example's name as one of its own options.
func TestAnExampleNamedLikeAnOptionStaysAFile(t *testing.T) {
	t.Parallel()
	got, err := (&claimCommand{}).place(proof.Example{Name: "-c", Data: []byte("x\n")}, "")
	if err != nil || got.file != "./-c" || len(got.example) != 1 || got.example[0].Path != "-c" {
		t.Errorf("an example named -c is placed as %+v, %v", got, err)
	}
}
