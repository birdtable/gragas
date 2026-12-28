package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCIAsksNoStepOfAToolOfAnotherPart: check asks for a CI step only of a
// tool the project is asked for: one of its parts, of no part, or with a sign
// or a config there. Planted failures: a project with nothing of the tool's
// part is asked for its step, or one file of that part no longer brings it
// back.
func TestCIAsksNoStepOfAToolOfAnotherPart(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		of    []string
		files map[string]string
		asked bool
	}{
		"nothing of its part":   {of: []string{"ts"}},
		"a file of its part":    {of: []string{"ts"}, files: map[string]string{"app.ts": "x\n"}, asked: true},
		"its config is there":   {of: []string{"ts"}, files: map[string]string{"standin.yml": "a on\n"}, asked: true},
		"a tool of the part":    {of: []string{"go"}, asked: true},
		"a tool of no one part": {asked: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", ".github/workflows/ci.yml": "jobs:\n  a:\n    steps:\n      - run: echo\n"}
			maps.Copy(files, c.files)
			got, _, err := (placedProject{
				bare: true, gone: true, files: files, manifest: ownConfig(),
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
						book, ok := bookIn(data)
						if c.of != nil {
							book.ToolParts = map[string][]string{"standin": c.of}
						}
						book.Signs = []model.Sign{{Dimension: "part", Tag: "ts", Pattern: "*.ts"}}
						// one must rule of the pinned part that the tool holds
						book.Rules = append(book.Rules, model.Rule{ID: "go.errors.9", Status: model.Active, Strength: model.Must,
							Bindings: []model.Binding{{Tool: "standin", Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
						return book, ok
					})
					w.SeedRepo(root, porttest.Repo{Index: files})
					p := reads(w, root)
					line := "standin run"
					p.Facts.Config = &plugin.ToolConfig{Files: []string{"standin.yml"}, Beside: []string{}}
					p.Facts.Wiring = &plugin.Wiring{RunLine: &line}
					return p
				},
				wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) { a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets) },
			}).check(t)
			if err != nil {
				t.Fatal(err)
			}
			asked := false
			for _, f := range ofKind(got, model.GateNotJudged) {
				asked = asked || strings.Contains(f.Msg, `no CI step runs "standin run"`)
			}
			if asked != c.asked {
				t.Errorf("asked %v, want %v: %+v %+v", asked, c.asked, got.Findings, got.NotChecked)
			}
		})
	}
}
