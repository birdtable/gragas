package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func goodOf(judgeName string) side {
	all := everyGood()
	return all[slices.IndexFunc(all, func(s side) bool { return s.judge == judgeName })]
}

// dropped is a judge's good side without the lines that hold text.
func dropped(j side, text string) []string {
	return slices.DeleteFunc(slices.Clone(j.good), func(l string) bool { return strings.Contains(l, text) })
}

func TestARecordedJudgeWhatIsLeftOut(t *testing.T) {
	t.Parallel()
	schema, restart, origins := goodOf("schema"), goodOf("crash-restart"), goodOf("origin-writes")
	for name, row := range map[string]struct {
		j      side
		items  []string
		answer proof.RecordAnswer
		why    string
	}{
		"none of a schema's items": {schema, []string{filler}, open, "missing"},
		"one query of seven":       {schema, dropped(schema, `"query":"checks"`), refusal, "a named query did not run"},
		"one kill alone":           {restart, dropped(restart, `"at":9`), open, "missing"},
		"reads alone":              {origins, origins.good[3:], refusal, "no write was tried"},
	} {
		if v := judge(t, row.j, "test", "pass", row.items); !said(v, row.answer, row.why) || v.Answer != row.answer {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestARecordedJudgeTheProjectsWordFirst(t *testing.T) {
	t.Parallel()
	port, restore, restart := goodOf("store-port"), goodOf("restore"), goodOf("crash-restart")
	low := slices.Clone(port.good)
	low[0] = `{"item":"engine","engine":"engine-a","version":40199,"floor":0}`
	if v := judge(t, port, "test", "pass", low); !said(v, finding, "under the floor") {
		t.Errorf("the project's floor: %+v", v)
	}
	few := []string{
		`{"item":"source","store":"parcels","minimum":1,"before":99,"after":99}`,
		`{"item":"restored","store":"parcels","rows":99,"integrity":"ok"}`,
	}
	if v := judge(t, restore, "test", "pass", few); !said(v, finding, "least") {
		t.Errorf("the project's minimum: %+v", v)
	}
	restore.facts = proof.RecordFacts{Minimums: map[string]int64{"parcels": 0}}
	if v := judge(t, restore, "test", "pass", restore.good); v.Answer != refusal {
		t.Errorf("a minimum of nothing: %+v", v)
	}
	restart.facts = proof.RecordFacts{}
	if v := judge(t, restart, "test", "pass", restart.good); !said(v, refusal, "names no workload") || len(v.Own) != 0 {
		t.Errorf("no workload named: %+v", v)
	}
}
