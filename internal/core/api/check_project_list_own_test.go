package coreapi_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAListedRuleNamesTheOwnLineThatStandsAgainstIt: a line of the project's
// own settings that the plugin ranks weaker is a difference of its rule's row,
// with its file, and the document says the same. Risk: the list calls a rule
// checked and says nothing of the line that loosens it.
func TestAListedRuleNamesTheOwnLineThatStandsAgainstIt(t *testing.T) {
	t.Parallel()
	check := func(rule string) model.ProjectCheck {
		got, _, err := placedProject{own: "d on\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := reads(w, root)
			p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
				loose := true
				return plugin.CompareResponse{Lines: []plugin.CompareLine{{File: ownAt, Line: 1, EndLine: 1, Rule: rule,
					Folders: []string{}, Verdict: plugin.VerdictWeaker, Looser: &loose}}}, nil
			}
			return p
		}}.check(t)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	listed := check("a").Listed
	if len(listed) == 0 {
		t.Fatal("no rule is listed")
	}
	rule := listed[0].Rule
	got := check(string(rule))
	i := slices.IndexFunc(got.Listed, func(r model.ListedRule) bool { return r.Rule == rule })
	want := []model.RuleDifference{{Kind: model.DiffOwnLine, Path: ownAt, Word: model.OwnWeaker, Line: 1}}
	if i < 0 || !slices.Equal(got.Listed[i].Differences, want) {
		t.Fatalf("%s is listed as %+v, want the differences %+v", rule, got.Listed, want)
	}
}
