package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestValidateSaysAReleaseHoldsTheCheckerSettings holds the notice to what a
// release does: it refuses a row over either setting, so validate never says
// that nothing does.
func TestValidateSaysAReleaseHoldsTheCheckerSettings(t *testing.T) {
	t.Parallel()
	publishers := model.Governance{CheckerPublishers: []string{"team"}}
	both := model.Governance{CheckerPublishers: []string{"team"}, CheckerSecondReviewer: true}
	for name, c := range map[string]struct {
		tables bool
		gov    model.Governance
		want   string
	}{
		"publishers":          {true, publishers, "sets checker_publishers: "},
		"a second reviewer":   {true, model.Governance{CheckerSecondReviewer: true}, "sets checker_second_reviewer: "},
		"both":                {true, both, "sets checker_publishers and checker_second_reviewer: "},
		"neither":             {true, model.Governance{}, ""},
		"both, the file form": {false, both, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := BookReport{tables: c.tables}
			r.Book.Identity.Governance = c.gov
			got := r.settingsNotices()
			if c.want == "" {
				if len(got) != 0 {
					t.Fatalf("settingsNotices() = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0].Msg, c.want) || !strings.Contains(got[0].Msg, "held to that when a release is made") {
				t.Fatalf("settingsNotices() = %v, want one that has %q and says a release holds the checks to it", got, c.want)
			}
		})
	}
}
