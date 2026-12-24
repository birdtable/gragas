package contract

import "testing"

// TestAHoldsRowWithoutAProjectIsRefusedAtLoad: a project_holds row names its
// project, once, and a row with none is refused.
// Risk: a holds file is loaded under no name, or two share one, and a query
// over many projects merges two projects into one.
func TestAHoldsRowWithoutAProjectIsRefusedAtLoad(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "project_holds")
	body := `{"contract":"3.0"}`
	if got := loaded(tb, []row{{"project": "alpha", "body": body}, {"project": "beta", "body": body}}); got != "" {
		t.Fatalf("two named rows were refused: %s", got)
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
