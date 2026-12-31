package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestFetchBringsEveryRulebookOfThePin: on an empty releases cache, fetch
// plans and brings the release of each rulebook of the pin, each held to its
// own entry of the lock, and reads each one's withdrawn list, so that check
// then reads the project. Risk: the first rulebook is brought alone, check
// stays not ready and a later one's withdrawal is never heard of.
func TestFetchBringsEveryRulebookOfThePin(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	severalSetUp(t, w, root, f)
	p := w.Ports()
	sources := map[string]string{f.Source: "v" + f.Version, f.More[0].Source: "v1.0.0"}
	for from, tag := range sources {
		held, err := p.Medium.Held(t.Context(), from, strings.TrimPrefix(tag, "v"))
		if errors.Is(err, port.ErrNotFetched) {
			continue
		}
		if err == nil {
			err = p.Remote.Discard(t.Context(), held.Root)
		}
		if err != nil {
			t.Fatalf("%s is not dropped from the cache: %v", from, err)
		}
	}
	w.CommitTip(secondFrom, "withdrawn.json", jsonLine(listOf100))
	plan, err := coreapi.FetchPlanAt(t.Context(), p, string(root), pinFile, coreapi.FetchAsk{})
	if err != nil || plan.State != model.FetchMissing || len(plan.Further) != 1 || plan.Further[0].State != model.FetchMissing {
		t.Fatalf("the plan = %+v, %v; want both releases missing", plan, err)
	}
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return "2026-11-22" }, WithdrawnDays: 7}
	got, err := coreapi.FetchAt(t.Context(), p, string(root), pinFile, ask)
	if err != nil || len(got.Further) != 1 {
		t.Fatalf("fetch = %+v, %v; want both releases", got, err)
	}
	more := got.Further[0]
	if got.State != model.FetchPlaced || more.State != model.FetchPlaced || more.Rulebook != "second" ||
		more.Source != secondFrom || more.Sum != f.More[0].ContentHash || more.ContentHash != f.More[0].ContentHash {
		t.Errorf("fetch = %+v; want both placed, the second held to its own fingerprint", got)
	}
	if more.Withdrawn == nil || more.Withdrawn.Release == nil || got.Withdrawn == nil || got.Withdrawn.Release != nil {
		t.Errorf("the lists = %+v and %+v; want the second's withdrawal alone", got.Withdrawn, more.Withdrawn)
	}
	for from, tag := range sources {
		if _, err := p.Medium.Held(t.Context(), from, strings.TrimPrefix(tag, "v")); err != nil {
			t.Errorf("%s is not in the cache: %v", from, err)
		}
	}
	if _, err := coreapi.CheckProjectAt(t.Context(), p, string(root), pinFile, severalAsk(w)); err != nil {
		t.Errorf("check after the fetch: %v", err)
	}
}
