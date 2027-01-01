package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitSaysOnceWhatTheGatesMustRun: where a must rule of the parts binds a
// key that is judged by the test runs or the push hook, init says beside the
// push hook's line what has to run there, once; where none does, nothing.
// Risk: a person does all init prints and check still does not pass.
func TestInitSaysOnceWhatTheGatesMustRun(t *testing.T) {
	t.Parallel()
	const runs, scripts = "run the tests from a push hook in the repository or from a workflow step", "lint and test the project's scripts from a push hook in the repository"
	rule := func(id model.RuleID, strength model.Strength, key string) model.Rule {
		return model.Rule{ID: id, Statement: "A rule.", Strength: strength, Status: model.Active, Origin: model.Authored,
			Bindings: []model.Binding{{Tool: audit.Program, Key: key, Target: model.TargetSource, Value: true, Severity: "error", RunPoint: "land"}}}
	}
	for name, c := range map[string]struct {
		rules         []model.Rule
		runs, scripts int
	}{
		"no rule":                {nil, 0, 0},
		"a should rule":          {[]model.Rule{rule("base.t.1", model.Should, audit.KeyCached)}, 0, 0},
		"a part not followed":    {[]model.Rule{rule("std.t.1", model.Must, audit.KeyCached)}, 0, 0},
		"cached":                 {[]model.Rule{rule("base.t.1", model.Must, audit.KeyCached)}, 1, 0},
		"selected":               {[]model.Rule{rule("base.t.1", model.Must, audit.KeySelected)}, 1, 0},
		"golden":                 {[]model.Rule{rule("base.t.1", model.Must, audit.KeyGolden)}, 1, 0},
		"own scripts":            {[]model.Rule{rule("base.t.1", model.Must, audit.KeyOwnScripts)}, 0, 1},
		"the three and one more": {[]model.Rule{rule("base.t.1", model.Must, audit.KeyCached), rule("base.t.2", model.Must, audit.KeySelected), rule("base.t.3", model.Must, audit.KeyGolden), rule("base.t.4", model.Must, audit.KeyOwnScripts)}, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := followedBook(t)
			book.Rules = append(book.Rules, c.rules...)
			tag, _ := parentRelease(bookText(t, book))
			w, root, f := projectInitWorldOf(t, tag, "")
			f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			ask := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{Root: root, Line: markedLine})
			got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, ask))
			if err != nil {
				t.Fatal(err)
			}
			said := map[string]int{}
			for _, l := range got.Lines {
				for _, words := range []string{runs, scripts} {
					n := strings.Count(strings.ToLower(l.Where), words)
					said[words] += n
					if n > 0 && (l.Kind != model.WiringHook || l.Tier != model.TierPrePush) {
						t.Errorf("said beside %+v, want beside the push hook's line", l)
					}
				}
			}
			if said[runs] != c.runs || said[scripts] != c.scripts {
				t.Errorf("said %v, want the runs %d and the scripts %d times: %+v", said, c.runs, c.scripts, got.Lines)
			}
		})
	}
}
