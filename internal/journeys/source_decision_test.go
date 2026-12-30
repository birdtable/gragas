package journeys

import (
	"slices"
	"testing"

	"github.com/birdtable/go-console/uitest"
)

// TestTheSourceAndDecisionGoldens: in a rulebook init made, source, decision,
// decision govern, rule new and rule edit with every flag that records a source or a decision,
// a source without its kind refused:
// each plan shown and each applied, and a slug that is there already refused.
// Each golden is read by a person in the diff before it lands
// (tests.generated.5).
// Risk: the plan of a record, or its report once written, changes shape
// unseen, or a flag of these words is never run.
func TestTheSourceAndDecisionGoldens(t *testing.T) {
	t.Parallel()
	dir := newFolder(t)
	if r := fixedClockRun(t, dir, "80", append([]string{"init"}, append(initFlags(), "--part", "go", "--apply")...)...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	source := []string{"source", "new", "--slug", "effective-go", "--source-kind", "guide", "--title", "Effective Go",
		"--locator", "https://go.dev/doc/effective_go", "--attribution", "The Go Authors"}
	decision := []string{"decision", "new", "--slug", "wrap", "--title", "Wrap errors", "--text", "The cause is kept.",
		"--rejected", "return it bare: the step is lost"}
	rule := []string{"rule", "new", "--concern", "go.errors", "--statement", "Wrap errors.", "--strength", "must", "--source", "effective-go"}
	edit := []string{"rule", "edit", "go.errors.1", "--source", "review-comments"}
	apply := func(args []string) []string { return append(slices.Clip(args), "--apply") }
	govern := []string{"decision", "govern", "--decision", "wrap", "--setting", "review_days", "--new-value", "180"}
	for _, tc := range []struct {
		name string
		code int
		args []string
	}{
		{"source-80", 0, []string{"source"}},
		{"source-new-no-kind-80", 2, []string{"source", "new", "--slug", "effective-go", "--title", "Effective Go",
			"--locator", "https://go.dev/doc/effective_go", "--apply"}},
		{"source-new-80", 6, source},
		{"source-new-apply-80", 0, apply(source)},
		{"source-new-there-80", 5, apply(source)},
		{"decision-80", 0, []string{"decision"}},
		{"decision-new-80", 6, decision},
		{"decision-new-apply-80", 0, apply(decision)},
		{"decision-govern-80", 6, govern},
		{"decision-govern-apply-80", 0, apply(govern)},
		{"rule-new-source-80", 6, rule},
		{"rule-new-source-apply-80", 0, apply(rule)},
		{"source-new-second-apply-80", 0, []string{"source", "new", "--slug", "review-comments", "--source-kind", "guide", "--title", "Code Review Comments",
			"--locator", "https://go.dev/wiki/CodeReviewComments", "--apply"}},
		{"rule-edit-source-80", 6, edit},
		{"rule-edit-source-apply-80", 0, apply(edit)},
	} {
		r := fixedClockRun(t, dir, "80", tc.args...)
		if r.code != tc.code {
			t.Errorf("%v: exit %d, want %d\n%s%s", tc.args, r.code, tc.code, r.stdout, r.stderr)
		}
		uitest.Golden(t, tc.name, scrub(transcript(tc.args, r), dir))
	}
}
