package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPlacedFilesRowSendsAPersonToTheProjectsOwnFile: a row on a placed file of
// a tool that takes the project's own lines says to make the change in that
// file. Risk: a fix that sends a person into a file that says never to change
// it.
func TestAPlacedFilesRowSendsAPersonToTheProjectsOwnFile(t *testing.T) {
	t.Parallel()
	for name, folder := range map[string]string{"at the root": "", "in a folder": "apps/web"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			loosens := true
			line := plugin.CompareLine{Verdict: plugin.VerdictWeaker, Looser: &loosens, File: ownAt, Line: 1, EndLine: 1,
				Rule: "go.errors.9", Folders: []string{}}
			got, _, err := placedProject{own: "b on {\"max\":2}\n", install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				p := readsPlaced(w, root)
				p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
					return plugin.CompareResponse{Lines: []plugin.CompareLine{line}}, nil
				}
				w.Seed("/cache/scratch/run-1", nil) // scriptedSandbox's folder
				return p
			}, manifest: ownConfig(), wrap: readsScratch, bundle: func(book string) string {
				return strings.Replace(boundStandin(t)(book), `"key": "a"`, `"key": "b"`, 1)
			}, folder: folder}.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, f := range got.Findings {
				said = append(said, f.Fix)
			}
			if want := "set b in " + path.Join(folder, ownAt) + " as the rule says"; !slices.Contains(said, want) {
				t.Errorf("check's fixes are %q, want %q", said, want)
			}
		})
	}
}
