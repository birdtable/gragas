package contract

import "testing"

// TestAReportRowWithoutAProjectIsRefusedAtLoad: a reports row names its project,
// once, and a row with none is refused.
// Risk: a report is loaded under no name, or two reports share one, and a query
// over many projects merges two projects into one.
func TestAReportRowWithoutAProjectIsRefusedAtLoad(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "reports")
	body := `{"contract":"3.0"}`
	if got := loaded(tb, []row{{"project": "alpha", "body": body}, {"project": "beta", "body": body}}); got != "" {
		t.Fatalf("two named reports were refused: %s", got)
	}
	for name, rows := range map[string][]row{
		"no project":    {{"body": body}},
		"empty project": {{"project": "", "body": body}},
		"repeated":      {{"project": "alpha", "body": body}, {"project": "alpha", "body": body}},
	} {
		if got := loaded(tb, rows); got == "" {
			t.Errorf("%s: the rows were loaded", name)
		}
	}
}
