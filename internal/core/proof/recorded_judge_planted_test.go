package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func childLine(variables string) string {
	return fmt.Sprintf(`{"item":"planted-child","variables":[%s]}`, variables)
}

func replyLine(reply string, taken bool) string {
	return fmt.Sprintf(`{"item":"child-reply","reply":%q,"taken":%t}`, reply, taken)
}

// childRuns is a planted child and its three replies, each taken or not.
func childRuns(variables string, good, long, version bool) []string {
	return []string{childLine(variables), replyLine("good", good), replyLine("too-long", long), replyLine("unknown-version", version)}
}

func stepLine(step string, ms int) string {
	return fmt.Sprintf(`{"item":"slow-step","step":%q,"ms":%d}`, step, ms)
}

func lineAt(step string, ms int) string {
	return fmt.Sprintf(`{"item":"step-line","step":%q,"at_ms":%d}`, step, ms)
}

func meterLine(meter string, decimals int, total, measured string) string {
	return fmt.Sprintf(`{"item":"meter","meter":%q,"decimals":%d,"total":%q,"measured":%q}`, meter, decimals, total, measured)
}

func rowLine(meter, kind, value string, marked bool) string {
	return fmt.Sprintf(`{"item":"meter-row","meter":%q,"row":%q,"kind":%q,"value":%q,"marked":%t}`,
		meter, kind, kind, value, marked)
}

// goodPlanted is the good side of each judge of a planted child, step or meter.
func goodPlanted() []side {
	return []side{
		{judge: "bad-event-rolled-back", good: goodEvents()},
		{judge: "bare-child", good: childRuns(`"PATH","LANG"`, true, false, false)},
		{judge: "progress", good: []string{stepLine("fetch", 5000), lineAt("fetch", 300), lineAt("fetch", 4000)}},
		{judge: "resolution", good: []string{
			meterLine("power", 1, "12.5", "10"), rowLine("power", "measured", "10", false),
			rowLine("power", "remainder", "2.5", false), rowLine("power", "estimate", "3.1", true),
		}},
	}
}

// TestAJudgeOfSomethingPlanted holds what a planted child saw, when a slow step spoke and what a meter showed.
//
// Risk: a child gets a secret, a person waits on a silent screen, or a number says more than was measured.
func TestAJudgeOfSomethingPlanted(t *testing.T) {
	t.Parallel()
	for _, s := range goodPlanted() {
		if v := judge(t, s, "test", "pass", s.good); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 {
			t.Errorf("%s: %+v", s.judge, v)
		}
	}
	power := func(rows ...string) []string { return append([]string{meterLine("power", 1, "12.5", "10")}, rows...) }
	measured := rowLine("power", "measured", "10", false)
	rest := rowLine("power", "remainder", "2.5", false)
	for name, c := range map[string]struct {
		judge  string
		items  []string
		answer proof.RecordAnswer
		why    string
	}{
		"a secret":           {"bare-child", childRuns(`"PATH","TOKEN"`, true, false, false), proof.RecordFinding, "another variable"},
		"a cap alone":        {"bare-child", childRuns(`"PATH"`, true, false, true), proof.RecordFinding, "unknown version was taken"},
		"a version alone":    {"bare-child", childRuns(`"PATH"`, true, true, false), proof.RecordFinding, "too long was taken"},
		"nothing taken":      {"bare-child", childRuns(`"PATH"`, false, false, false), proof.RecordRefused, "the good reply was not taken"},
		"a reply not tried":  {"bare-child", childRuns(`"PATH"`, true, false, false)[:3], proof.RecordNotChecked, "a needed item is missing"},
		"nothing printed":    {"bare-child", childRuns("", true, false, false), proof.RecordRefused, "printed no variable"},
		"no child":           {"bare-child", []string{filler}, proof.RecordNotChecked, "a needed item is missing"},
		"silent too long":    {"progress", []string{stepLine("fetch", 5000), lineAt("fetch", 2001)}, proof.RecordFinding, "nothing was printed"},
		"silent":             {"progress", []string{stepLine("fetch", 5000), lineAt("other", 1)}, proof.RecordFinding, "nothing was printed"},
		"a fast step":        {"progress", []string{stepLine("fetch", 2000), lineAt("fetch", 1)}, proof.RecordRefused, "was not slow"},
		"no step":            {"progress", []string{lineAt("fetch", 1)}, proof.RecordNotChecked, "a needed item is missing"},
		"finer total":        {"resolution", []string{meterLine("power", 0, "12.5", "12"), rowLine("power", "measured", "12", false), rowLine("power", "remainder", "0.5", false)}, proof.RecordFinding, "finer"},
		"finer row":          {"resolution", power(measured, rest, rowLine("power", "estimate", "3.14", true)), proof.RecordFinding, "finer"},
		"short":              {"resolution", power(measured), proof.RecordFinding, "are not the total"},
		"spread":             {"resolution", power(rowLine("power", "measured", "12.5", false)), proof.RecordFinding, "not the planted sum"},
		"spread in part":     {"resolution", power(rowLine("power", "measured", "11", false), rowLine("power", "remainder", "1.5", false)), proof.RecordFinding, "not the planted sum"},
		"nothing to explain": {"resolution", []string{meterLine("power", 1, "12.5", "12.5"), rowLine("power", "measured", "12.5", false)}, proof.RecordRefused, "nothing to explain"},
		"more than all":      {"resolution", []string{meterLine("power", 1, "12.5", "13"), rowLine("power", "measured", "13", false)}, proof.RecordRefused, "nothing to explain"},
		"a remainder over":   {"resolution", power(measured, rest, rest), proof.RecordFinding, "are not the total"},
		"no mark":            {"resolution", power(measured, rest, rowLine("power", "estimate", "3", false)), proof.RecordFinding, "not marked"},
		"no measured row":    {"resolution", power(rowLine("power", "remainder", "12.5", false)), proof.RecordRefused, "no measured row"},
		"no rows":            {"resolution", power(), proof.RecordNotChecked, "a needed item is missing"},
		"no meter":           {"resolution", []string{measured}, proof.RecordNotChecked, "a needed item is missing"},
	} {
		v := judge(t, side{judge: c.judge}, "test", "pass", c.items)
		if v.Answer != c.answer || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
			return p.Answer == c.answer && strings.Contains(p.Why, c.why)
		}) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}

// TestWhatWasPlantedIsRead refuses a record that says a value of a variable, or a number that is none.
func TestWhatWasPlantedIsRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ line, why string }{
		"a value":      {childLine(`"TOKEN=abc"`), "not the name of a variable"},
		"no number":    {meterLine("power", 0, "12W", "1"), "not a number"},
		"a sign":       {meterLine("power", 0, "-1", "1"), "not a number"},
		"a bare point": {meterLine("power", 0, "12.", "1"), "not a number"},
		"a long one":   {meterLine("power", 0, strings.Repeat("1", 13), "1"), "not a number"},
	} {
		text := recordText(side{good: []string{c.line}})
		if _, err := proof.ReadRecord("record.jsonl", []byte(text)); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: got %v, want %q", name, err, c.why)
		}
	}
}
