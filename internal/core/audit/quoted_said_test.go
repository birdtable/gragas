package audit

import (
	"strings"
	"testing"
)

// TestAQuotedCommandIsSaidBeforeItIsCut: a finding quotes a command said
// first and cut after, says so where it is not quoted, and two commands that
// read alike once said stay two findings. A waiver goes by the rule alone, so
// it holds whatever the command is said as. With a names list that cannot be
// read, the finding shows no word of the command.
// Risk: a listed name is shown in part, or two findings fold into one.
func TestAQuotedCommandIsSaidBeforeItIsCut(t *testing.T) {
	t.Parallel()
	pad := strings.Repeat("x", 52) + " "
	hide := func(s string) string {
		return strings.NewReplacer("zorb quux", "<name>", "plim dax", "<name>", "secret", "").Replace(s)
	}
	for _, waived := range []bool{false, true} {
		run := &tierRun{in: TierInput{Say: hide}, res: &Result{}}
		if waived {
			run.in.Exempt = func(string, string) (string, bool) { return "later", true }
		}
		for _, runs := range []string{pad + "zorb quux", pad + "plim dax"} {
			run.landRuns("rule.1", "land", runs, 1)
		}
		got := run.res.Findings
		if waived {
			got = nil
			for _, e := range run.res.Exempt {
				got = append(got, e.Finding)
			}
		}
		if len(got) != 2 || got[0].Key != "land "+pad+"<name>" || got[1].Key != got[0].Key {
			t.Errorf("waived %v: %d findings, %+v", waived, len(got), got)
		}
	}
	run := &tierRun{in: TierInput{Say: func(string) string { return "" }}, res: &Result{}}
	run.landRuns("rule.1", "land", "secret", 1)
	if want := "the landing runs (not shown: it may hold a login), which no tier names: put it in a tier"; len(run.res.Findings) != 1 || run.res.Findings[0].Missing != want {
		t.Errorf("got %+v", run.res.Findings)
	}
	if got := run.quoted(""); got != "" {
		t.Errorf("an empty text is said as %q", got)
	}
	const unread = "(not shown: the names list cannot be read)"
	run = &tierRun{in: TierInput{Say: func(string) string { return unread }}, res: &Result{}}
	run.landRuns("rule.1", "land", pad+"zorb quux", 1)
	if f := run.res.Findings; len(f) != 1 || !strings.Contains(f[0].Missing, unread) || strings.Contains(f[0].Missing+f[0].Key, "zorb") {
		t.Errorf("a list not read: %+v", f)
	}
}
