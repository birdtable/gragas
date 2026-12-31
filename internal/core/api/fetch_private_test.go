package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: fetch says the reason a private rulebook's list gives.
func TestAFetchHoldsBackAPrivateRulebooksWithdrawalReason(t *testing.T) {
	t.Parallel()
	const list = "format: 1\nwithdrawn:\n  - release: 1.0.0\n    reason: MARKERWORD\n    date: 2026-11-20\n"
	for name, c := range map[string]struct {
		rulebook, mark, want string
	}{
		"private":        {`,"private":true`, "", model.HeldText},
		"not true":       {`,"private":"no"`, "", model.HeldText},
		"public":         {"", "", "MARKERWORD"},
		"marked private": {`,"private":true`, `"private":true,`, "MARKERWORD"},
	} {
		w := withdrawnWorld(t, map[string]string{"parts.yaml": "layers: []\n", "rulebook.json": rulebookLine(c.rulebook)}, c.mark, list)
		got, err := fetchOn(t, w, "2026-12-01")
		if err != nil || got.Withdrawn == nil || got.Withdrawn.Release == nil {
			t.Fatalf("%s: fetch = %+v, %v, want a withdrawn release", name, got, err)
		}
		if said := got.Withdrawn.Release.Reason; !strings.Contains(said, c.want) {
			t.Errorf("%s: reason %q, want %q", name, said, c.want)
		}
	}
}
