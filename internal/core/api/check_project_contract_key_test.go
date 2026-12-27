package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// The key tiers is held by no reader: the tier contract judges it. Its rules
// are checked where the contract was judged, and said by name where not.
func TestCheckCountsTheTiersKeyAsTheContractJudgedIt(t *testing.T) {
	t.Parallel()
	tt := coreapi.LoadTiers(embedded(t).Ports().Assets)
	if tt.Refused != "" {
		t.Fatalf("the embedded tier table is refused: %q", tt.Refused)
	}
	rules := goRules(rule("go.errors.1", "active", "gragas", "tiers"), rule("go.errors.2", "active", "gragas", "tiers"))
	named := func(got model.ProjectCheck) (out []string) {
		for _, n := range got.NotChecked {
			if n.Tool == "gragas" || strings.Contains(n.Msg, "go.errors.") {
				out = append(out, n.Msg)
			}
		}
		return out
	}
	for name, c := range map[string]struct {
		files  map[string]string
		tiers  coreapi.TierTable
		judged bool
	}{
		"judged":        {map[string]string{"a.txt": "x\n"}, tt, true},
		"no table held": {map[string]string{"a.txt": "x\n"}, coreapi.TierTable{}, false},
		"not read":      {map[string]string{"go.mod": "module example.org/p\n", "Taskfile.yml": "- not a mapping\n"}, tt, false},
	} {
		for _, reader := range []bool{false, true} {
			w, l := projectOf(t, rules, c.files, "go")
			a := asked()
			a.Tiers = c.tiers
			if reader {
				a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "gragas", Files: []string{"go.mod"}, Kind: audit.KindOSFiles})
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			rows := named(got)
			if c.judged {
				if len(rows) != 0 || got.Word() == model.NotReady {
					t.Errorf("%s: word %v, rows %q, want the two rules checked", name, got.Word(), rows)
				}
				continue
			}
			both := slices.ContainsFunc(rows, func(m string) bool { return strings.Contains(m, "go.errors.1") }) &&
				slices.ContainsFunc(rows, func(m string) bool { return strings.Contains(m, "go.errors.2") })
			if !both || got.Word() != model.NotReady {
				t.Errorf("%s: word %v, rows %q, want not ready naming both rules", name, got.Word(), rows)
			}
		}
	}
}
