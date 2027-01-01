package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAValueAPluginSendsQuotedIsQuotedOnce: a line of the project's own whose
// value comes from its plugin as a text that is already quoted is printed with
// one pair of quotes, as every other value is. Risk: a row that shows a person
// `"\"none\""` for the none their file says.
func TestAValueAPluginSendsQuotedIsQuotedOnce(t *testing.T) {
	t.Parallel()
	loosens := true
	line := plugin.CompareLine{Verdict: plugin.VerdictWeaker, Looser: &loosens, File: ownAt, Line: 1, EndLine: 1,
		Rule: "go.errors.9", Folders: []string{}, Theirs: canon.String(`"none"`)}
	got, _, err := placedProject{own: "b on {\"max\":2}\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := readsPlaced(w, root)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{Lines: []plugin.CompareLine{line}}, nil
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
	for _, e := range got.Own {
		said = append(said, e.Msg)
	}
	if !slices.ContainsFunc(said, func(m string) bool { return strings.HasSuffix(m, `, value "none"`) }) {
		t.Errorf("check says %q, want a line ending %q", said, `, value "none"`)
	}
}
