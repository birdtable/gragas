package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAStricterOwnLineIsNoDifferenceFromTheRulebook: the placed file holds the
// project's own lines, so an entry they make stricter, or add to, differs from
// the release's preset. That ends nothing. A weaker or unranked line of the
// entry, a file seen in part and a placed file that is not as built keep the
// finding.
// Risk: a project that is stricter than the rulebook can never be green.
func TestAStricterOwnLineIsNoDifferenceFromTheRulebook(t *testing.T) {
	t.Parallel()
	const differs, own = "differs from the rulebook's rule", "b on {\"max\":2}\n"
	yes, no := true, false
	stricter := plugin.CompareLine{Verdict: plugin.VerdictStricter, Looser: &no}
	extra := plugin.CompareLine{Verdict: plugin.VerdictExtra}
	for name, c := range map[string]struct {
		lines  []plugin.CompareLine
		have   string
		unseen []plugin.Unread
		kept   bool
	}{
		"stricter":             {lines: []plugin.CompareLine{stricter}},
		"stricter and extra":   {lines: []plugin.CompareLine{stricter, extra}},
		"stricter and weaker":  {lines: []plugin.CompareLine{stricter, {Verdict: plugin.VerdictWeaker, Looser: &yes}}, kept: true},
		"not ranked":           {lines: []plugin.CompareLine{{Verdict: plugin.VerdictStricter}}, kept: true},
		"no line says it":      {kept: true},
		"a file seen in part":  {lines: []plugin.CompareLine{stricter}, unseen: []plugin.Unread{{File: ownAt, Why: "a part from a package"}}, kept: true},
		"a placed file edited": {lines: []plugin.CompareLine{stricter}, have: presetKeys + "b on {\"max\":9}\n", kept: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for i := range c.lines {
				c.lines[i].File, c.lines[i].Line, c.lines[i].EndLine = ownAt, i+1, i+1
				// a line names the rule, not the key of its entry
				c.lines[i].Rule, c.lines[i].Folders = "go.errors.9", []string{}
			}
			got, _, err := placedProject{own: own, have: c.have, install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.Facts.Needs = append(p.Facts.Needs, plugin.FeatureCompareUnseen)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: c.lines, Unseen: c.unseen}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: readsScratch, bundle: func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"key": "a"`, `"key": "b"`, 1)
			}}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, differs) {
					said = append(said, f.Msg)
				}
			}
			if (len(said) > 0) != c.kept {
				t.Errorf("check says %q, want the difference kept: %v; all of it: %+v rows %+v", said, c.kept, got.Findings, got.NotChecked)
			}
		})
	}
}
