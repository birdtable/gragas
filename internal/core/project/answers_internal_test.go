package project

import "testing"

func TestEveryVerdictInScopeOfTheProjectHasARow(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name           string
		verdict        Verdict
		answer, reason string
	}{
		{"left out", LeftOut, "left_out", "too slow here"},
		{"not taken", NotTaken, "not_taken", ""},
		{"an equal tie", Tie, "tie", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var rows Rows
			a := Applied{Verdict: c.verdict}
			a.By.Reason = "too slow here"
			rows.answer(1, "go.errors.1", a, map[string]bool{})
			want := AnswerRow{Package: 1, Rule: "go.errors.1", Verdict: c.answer, Reason: c.reason}
			if len(rows.Answers) != 1 || rows.Answers[0] != want {
				t.Errorf("answers %+v, want %+v", rows.Answers, want)
			}
		})
	}
}
