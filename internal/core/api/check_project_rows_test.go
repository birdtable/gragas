package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	rowsFile   = "gate/exemptions.yaml"
	rowStands  = "go.errors.9 is not judged, and a row of gate/exemptions.yaml stands for it"
	folderRow  = "exemptions:\n  - rule: go.errors.9\n    path: tools\n    expires: \"2099-01-01\"\n"
	projectRow = "exemptions:\n  - rule: go.errors.9\n    path: .\n    expires: \"2099-01-01\"\n"
)

// withMust serves the books of w with one more must rule, which tool holds.
func withMust(w *porttest.World, tool string) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Rules = append(book.Rules, model.Rule{ID: "go.errors.9", Status: model.Active, Strength: model.Must,
			Bindings: []model.Binding{{Tool: tool, Key: "a", Rung: 1, RunPoint: model.RunCommit, Value: map[string]any{}, Options: map[string]any{}}}})
		return book, ok
	})
}

// TestTheCheckAsksACIStepOverARowOfAFolder holds the lookup the whole check
// gives the CI steps.
//
// Risk: a row for one folder turns the step off for the whole project.
func TestTheCheckAsksACIStepOverARowOfAFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		row     string
		cleared bool
	}{"a row of a folder": {row: folderRow}, "a row of the project": {row: projectRow, cleared: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n", rowsFile: c.row, ".github/workflows/ci.yml": "jobs:\n  a:\n    steps:\n      - run: echo\n"}
			got, _, err := (placedProject{
				bare: true, gone: true, files: maps.Clone(files), manifest: ownConfig(),
				install: func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
					withMust(w, "standin")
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
			asked := slices.ContainsFunc(ofKind(got, model.GateWiringMissing), func(f model.GateFinding) bool {
				return strings.Contains(f.Msg, `no CI step runs "standin run"`)
			})
			if asked == c.cleared || slices.Contains(got.Exempt, rowStands) != c.cleared {
				t.Errorf("asked %v, exempt %q: %+v", asked, got.Exempt, got.Findings)
			}
		})
	}
}

// TestTheCheckCountsAnUnreadRuleOverARowOfAFolder holds the list of the rules
// whose build was not read.
//
// Risk: a row for one folder takes the rule out of the count.
func TestTheCheckCountsAnUnreadRuleOverARowOfAFolder(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		row     string
		cleared bool
	}{"a row of a folder": {row: folderRow}, "a row of the project": {row: projectRow, cleared: true}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := installedWorld(t, true, map[string]string{rowsFile: c.row})
			servedAs(w, l.Root, true, false)
			book := releaseBook(testedAt("0.1.0"), "k")
			book["package.json"] = installedFiles("1.0.0")["package.json"]
			book["language/go/rules/errors.yaml"] = goRules(rule("go.errors.1", "active", "lint-a", "k"), rule("go.errors.9", "active", "lint-b", "k"))
			w.Seed(string(w.book), book)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			unread := slices.Contains(got.Unread, "go.errors.9")
			if unread == c.cleared || slices.Contains(got.Exempt, rowStands) != c.cleared {
				t.Errorf("unread %v, exempt %q: %+v", got.Unread, got.Exempt, got.Findings)
			}
		})
	}
}
