package plugins_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestPlacedIsSentAndHeldTakenOnlyAsAsked: placed goes only to a plugin that
// needs placed-held, and held answers it alone, naming its paths alone.
//
// Risk: an older plugin is sent a member it refuses, or a plugin calls a file
// held that nobody placed.
func TestPlacedIsSentAndHeldTakenOnlyAsAsked(t *testing.T) {
	t.Parallel()
	needs := []string{plugin.FeaturePlacedHeld}
	placed := []string{"a", "b"}
	for _, c := range []struct {
		name                string
		needs, placed, held []string
		sent                []string
		refused             string
	}{
		{name: "sent and answered", needs: needs, placed: placed, held: placed, sent: placed},
		{name: "not needed", placed: placed},
		{name: "held, not needed", placed: placed, held: []string{"a"}, refused: "/ok/held"},
		{name: "none placed", needs: needs, placed: []string{}},
		{name: "held, none placed", needs: needs, held: []string{}, refused: "/ok/held"},
		{name: "a path not sent", needs: needs, placed: placed, held: []string{"a", "c"}, sent: placed, refused: "/ok/held/1"},
	} {
		var sent []string
		p := &porttest.StandinPlugin{
			OnPlan: func(plugin.PlanRequest) (plugin.PlanResponse, error) {
				return plugin.PlanResponse{Final: true, Steps: []plugin.Step{}}, nil
			},
			OnEntries: func(q plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				sent = slices.Clone(q.Placed)
				return plugin.EntriesResponse{Held: c.held}, nil
			},
		}
		p.Facts.Needs = c.needs
		_, err := plugins.Entries(t.Context(), open(t, p), &runner{tr: &trace{}, script: []answer{{bad: -1}}}, seed(), c.placed...)
		var bad *plugin.AnswerError
		if errors.As(err, &bad); (bad == nil) != (c.refused == "") || bad != nil && bad.Path != c.refused || (err == nil) != (c.refused == "") {
			t.Errorf("%s: %v, want refused at %q", c.name, err, c.refused)
		}
		if !slices.Equal(sent, c.sent) {
			t.Errorf("%s: sent %q, want %q", c.name, sent, c.sent)
		}
	}
}

// TestAHeldThatNamesAPathTwiceIsNoAnswer. Risk: two names of one file stand
// for two placed files.
func TestAHeldThatNamesAPathTwiceIsNoAnswer(t *testing.T) {
	t.Parallel()
	doc := canon.Object{"entries": canon.Array{}, "held": canon.Array{canon.String("a"), canon.String("a")}}
	if err := new(plugin.EntriesResponse).FromCanon(doc); err == nil {
		t.Error("a held with one path twice was read")
	}
}
