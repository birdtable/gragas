package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAMissingShouldRuleIsListedAndFailsNoRun: a rule the project's config does
// not hold at all, with nothing recorded, ends check for a must rule and is only
// listed for a should one (S40).
// Risk: a should rule that ends a run, or a must rule that does not.
func TestAMissingShouldRuleIsListedAndFailsNoRun(t *testing.T) {
	t.Parallel()
	for name, should := range map[string]bool{"must": false, "should": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, _, err := placedProject{have: "other on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf("other on\n"), nil }
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) { return plugin.CompareResponse{}, nil }
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: readsScratch, bundle: func(book string) string {
				book = boundStandin(t)(book)
				if should {
					book = strings.Replace(book, `"strength": "must"`, `"strength": "should"`, 1)
				}
				return book
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var missing []model.GateFinding
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "a is not set") {
					missing = append(missing, f)
				}
			}
			word := model.Findings
			if should {
				word = model.Done
			}
			if len(missing) != 1 || missing[0].Fails() == should || got.Word() != word {
				t.Errorf("%s, with %+v; want one finding of the missing rule and %s; rows %+v", got.Word(), got.Findings, word, got.NotChecked)
			}
		})
	}
}
