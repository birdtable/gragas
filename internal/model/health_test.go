package model_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestEachHealthNumberHasItsOwnReasons: a number may be absent for "no rules"
// or for its own reason and for no other number's, attention-size, a count
// that is always there once a rule is, for "no rules" alone, and a name that
// is none of the seven for nothing.
func TestEachHealthNumberHasItsOwnReasons(t *testing.T) {
	t.Parallel()
	want := map[string][]string{
		"rules-held":            {"no rules", "no rule is active or trial"},
		"entries-explained":     {"no rules", "the rulebook has no entries"},
		"proof-pass-rate":       {"no rules", "no proof ran", "a proof is out of date"},
		"completeness":          {"no rules", "no rule is active"},
		"review-currency":       {"no rules", "no live rule has a review-by"},
		"attention-size":        {"no rules"},
		"days-to-active-median": {"no rules", "no rule went from proposed to active in the history"},
		"coverage":              nil,
	}
	if got := model.HealthReasons(""); got != nil {
		t.Errorf("a number with no name has the reasons %q", got)
	}
	for name, reasons := range want {
		if got := model.HealthReasons(name); !slices.Equal(got, reasons) {
			t.Errorf("HealthReasons(%q) = %q, want %q", name, got, reasons)
		}
		if listed := slices.Contains(model.HealthNames(), name); listed != (reasons != nil) {
			t.Errorf("HealthNames holds %q: %t", name, listed)
		}
	}
}

// TestAResolvedSetHasNoNumberOfTheHistory: the three numbers that are read from
// the history are absent for the parent's in a resolved set, or for "no rules",
// and for no other reason; each other number has the reasons it has in the
// overlay's own set, and no own set has the parent's.
func TestAResolvedSetHasNoNumberOfTheHistory(t *testing.T) {
	t.Parallel()
	const parents = "the parent's release holds no history"
	unread := []string{"completeness", "attention-size", "days-to-active-median"}
	for _, name := range append(model.HealthNames(), "coverage", "") {
		want := model.HealthReasons(name)
		if slices.Contains(want, parents) {
			t.Errorf("HealthReasons(%q) = %q: an overlay's own set reads its own history", name, want)
		}
		if slices.Contains(unread, name) {
			want = []string{"no rules", parents}
		}
		if got := model.ResolvedHealthReasons(name); !slices.Equal(got, want) {
			t.Errorf("ResolvedHealthReasons(%q) = %q, want %q", name, got, want)
		}
	}
}
