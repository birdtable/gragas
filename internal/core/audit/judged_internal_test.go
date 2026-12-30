package audit

import "testing"

// TestARuleCalledWeakerOrUnjudgedIsNotHeld: what was said of a binding while
// it was judged is why it does not hold, though its reader names nothing
// missing. Planted failure: the rule counts as held in the run that calls it
// weaker.
func TestARuleCalledWeakerOrUnjudgedIsNotHeld(t *testing.T) {
	t.Parallel()
	b := Binding{Rule: "a.1", Tool: "linter", Key: "k"}
	mine := Finding{Rule: b.Rule, Tool: b.Tool, Key: b.Key}
	other := Finding{Rule: "a.2", Tool: b.Tool, Key: b.Key}
	for name, c := range map[string]struct {
		said Result
		want string
	}{
		"nothing":                    {Result{}, ""},
		"another rule":               {Result{Findings: []Finding{other}}, ""},
		"a weaker setting":           {Result{Findings: []Finding{mine}}, WhyNotHeld},
		"an unjudged setting":        {Result{Unjudged: []Finding{mine}}, whyNotJudged},
		"a waived exception":         {Result{Exempt: []Exempt{{mine, "2099-01-01"}}}, "waived until 2099-01-01"},
		"weaker beside a waived":     {Result{Findings: []Finding{mine}, Exempt: []Exempt{{mine, "2099-01-01"}}}, WhyNotHeld},
		"another's waived exception": {Result{Exempt: []Exempt{{other, "2099-01-01"}}}, ""},
	} {
		if got := judgedRow(Input{}, Source{}, b, rowRead{}, saidCounts{}, &c.said).Why; got != c.want {
			t.Errorf("%s: why %q, want %q", name, got, c.want)
		}
	}
}

// TestNothingAskedIsToldFromARowOfAFile: only the two rows that say a check
// found nothing to ask are that.
func TestNothingAskedIsToldFromARowOfAFile(t *testing.T) {
	t.Parallel()
	if !NothingAsked([]NotChecked{Unjudged(KeyRace, noGo)}) || !NothingAsked([]NotChecked{Unjudged(KeyNodeMajor, fewNode+" (1)")}) {
		t.Error("a row that nothing was found to ask about is not told")
	}
	if NothingAsked([]NotChecked{Unjudged(KeyRace, "x.go cannot be parsed")}) {
		t.Error("a row of one file is told as nothing to ask")
	}
}
