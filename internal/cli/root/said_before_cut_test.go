package root

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// provingOver is a run over the released rulebook with more among its files,
// with a stand-in for golangci-lint, which is on the machine.
func provingOver(t *testing.T, more map[string]string, args ...string) *typedRun {
	t.Helper()
	r := releasingOver(t, "/out/r", more, args...)
	w := r.sc.out
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends, p.Facts.Version, p.Facts.ToolVersions = "golangci-lint", true, "1.0.0", ">=2.0.0 <3.0.0"
	p.Facts.CodeConfigs = []string{}
	if err := json.Unmarshal([]byte(`{"path":"standin.conf","mark":true}`), &p.Facts.Preset); err != nil {
		t.Fatal(err)
	}
	programs := `[{"found":{"id":"golangci-lint","versions":">=2.0.0 <3.0.0","versionArgv":["--version"]}}]`
	if err := json.Unmarshal([]byte(programs), &p.Facts.Programs); err != nil {
		t.Fatal(err)
	}
	ref, sum := model.PluginRef{Name: "standin", Version: "1.0.0"}, "sha256:"+model.Digest(strings.Repeat("c2", 32))
	w.PluginsOf().Install(string(r.root), ref, p)
	w.SeedBundles(string(r.root), map[model.PluginRef]model.PluginBundle{ref: {Locked: sum, Read: sum}})
	w.SeedTool("golangci-lint", model.Found{Path: "/tools/golangci-lint", Version: "2.1.0"})
	w.Seed("/owner/w", map[string]string{"index.js": "export default {}\n"})
	return r
}

// cellDigest is the digest of go.errors.3's one binding in the released
// rulebook, and cellBinding the binding as a grid's cell names it.
const (
	cellDigest  = "#42342ad43a034c64fef743eb01e874fd125acc98fea60d504e45fdb4fa3ee209"
	cellBinding = "go.errors.3" + cellDigest
)

// oneCellGrid is a grid that holds a result of go.errors.3's one binding, so
// that explain compares its inputs with today's.
const oneCellGrid = `{"contract":"2.6","cells":[{"adapter_version":"1.0.0","binding":"` + cellBinding + `","inputs":"sha256:0000000000000000000000000000000000000000000000000000000000000000",` +
	`"reached_level":"isolated","result":"pass","run_level":"pair","tool":"golangci-lint","tool_version":"2.1.0"}],` +
	`"tested_set":{"adapters":[{"adapter":"golangci-lint","version":"1.0.0"}],"minimum_engine":"0.6.0","tools":[{"tool":"golangci-lint","version":"2.1.0"}]}}`

// TestTheOneCellGridHoldsABindingOfTheRulebook: prove --show names the cell by
// the entry of the rulebook's own binding. A cell of a binding the rulebook does
// not have is named by its digest.
//
// Risk: the rows over this grid judge a cell that no rule has.
func TestTheOneCellGridHoldsABindingOfTheRulebook(t *testing.T) {
	t.Parallel()
	r := provingOver(t, map[string]string{"proof/grid.json": oneCellGrid}, "prove", "--show", "--json")
	r.run()
	said := strings.Join(strings.Fields(r.sc.output()+sayOf(r.journalProcess)+r.out.String()), "")
	if want := `"rule":"go.errors.3","entry":"golangci-lintsource:staticcheck.SA4006"`; !strings.Contains(said, want) {
		t.Errorf("want %s:\n%s", want, said)
	}
}

// overAChecker is one byte more than a checker's file may hold.
const overAChecker = 8<<20 + 1

// What prove, explain and a release say of a path too long to say whole hides
// a listed name that stands across the cut. With no names list the part of the
// name before the cut is shown, which holds the row to its place, and
// with a list that cannot be read nothing of the path is.
// Risk: a listed name is shown in part.
func TestProveExplainAndReleaseCommandsHideAListedNameBeforeTheCut(t *testing.T) {
	t.Parallel()
	// The cut falls between the two words of the made-up name.
	const big = "checkers/wrapcheck-plugin/aaaaaaaa zorb quux.js"
	for _, args := range [][]string{
		{"prove", "go.errors.3"},
		{"explain", "go.errors.3"},
		{"release", "--releases", "/out/r", "--checker", "wrapcheck-plugin=/owner/w"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			for name, list := range map[string]string{"no list": "", "a list": "zorb quux\n", "a list that cannot be read": "re:(\n"} {
				r := provingOver(t, map[string]string{"proof/grid.json": oneCellGrid, big: strings.Repeat("a", overAChecker)}, args...)
				if list != "" {
					names := filepath.Join(t.TempDir(), "names")
					r.sc.out.SeedOutside(names, list)
					r.p.Config.NamesFile = names
				}
				r.run()
				said := r.sc.output() + strings.Join(r.sc.diag.Said, "\n")
				if strings.Contains(said, "checkers/wrapcheck-plugin/aaaaaaaa") == strings.HasPrefix(list, "re:") {
					t.Fatalf("%s: the path is said or left out against the list:\n%s", name, said)
				}
				if strings.Contains(said, "zorb") != (list == "") {
					t.Errorf("%s:\n%s", name, said)
				}
			}
		})
	}
}
