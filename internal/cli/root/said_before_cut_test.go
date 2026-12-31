package root

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// boundTool is the tool that go.errors.3's one binding names, read from the
// released rulebook's own file.
func boundTool(t *testing.T) string {
	t.Helper()
	const rules = "../../host/assets/fixture/base/language/go/rules/errors.jsonl"
	_, rule, _ := strings.Cut(readFile(t, rules), `{"id":"go.errors.3",`)
	_, tool, _ := strings.Cut(rule, `"bindings":[{"tool":"`)
	tool, _, _ = strings.Cut(tool, `"`)
	if tool == "" {
		t.Fatalf("%s binds go.errors.3 to no tool", rules)
	}
	return tool
}

// provingOver is a run over the released rulebook with more among its files,
// each with the bound tool where it says cellTool, and with a stand-in for
// that tool, which is on the machine.
func provingOver(t *testing.T, more map[string]string, args ...string) *typedRun {
	t.Helper()
	tool, files := boundTool(t), maps.Clone(more)
	for at, text := range files {
		files[at] = strings.ReplaceAll(text, cellTool, tool)
	}
	r := releasingOver(t, "/out/r", files, args...)
	w := r.sc.out
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends, p.Facts.Version, p.Facts.ToolVersions = tool, true, "1.0.0", ">=2.0.0 <3.0.0"
	p.Facts.CodeConfigs = []string{}
	programs := `[{"found":{"id":"` + tool + `","versions":">=2.0.0 <3.0.0","versionArgv":["--version"]}}]`
	if err := json.Unmarshal([]byte(programs), &p.Facts.Programs); err != nil {
		t.Fatal(err)
	}
	ref, sum := model.PluginRef{Name: tool, Version: "1.0.0"}, "sha256:"+model.Digest(strings.Repeat("c2", 32))
	w.PluginsOf().Install(string(r.root), ref, p)
	w.SeedBundles(string(r.root), map[model.PluginRef]model.PluginBundle{ref: {Locked: sum, Read: sum}})
	w.SeedTool(tool, model.Found{Path: "/tools/" + tool, Version: "2.1.0"})
	w.Seed("/owner/w", map[string]string{"index.js": "export default {}\n"})
	return r
}

// cellDigest is the digest of go.errors.3's one binding in the released
// rulebook, and cellBinding the binding as a grid's cell names it. cellTool
// stands in a grid for the binding's tool, which provingOver writes there.
const (
	cellTool    = "the-bound-tool"
	cellDigest  = "#42342ad43a034c64fef743eb01e874fd125acc98fea60d504e45fdb4fa3ee209"
	cellBinding = "go.errors.3" + cellDigest
)

// oneCellGrid is a grid that holds a result of go.errors.3's one binding, so
// that explain compares its inputs with today's.
const oneCellGrid = `{"contract":"3.0","cells":[{"adapter_version":"1.0.0","binding":"` + cellBinding + `","inputs":"sha256:0000000000000000000000000000000000000000000000000000000000000000",` +
	`"reached_level":"isolated","result":"pass","run_level":"pair","tool":"` + cellTool + `","tool_version":"2.1.0"}],` +
	`"tested_set":{"adapters":[{"adapter":"` + cellTool + `","version":"1.0.0"}],"minimum_engine":"0.13.0","tools":[{"tool":"` + cellTool + `","version":"2.1.0"}]}}`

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
	if want := `"rule":"go.errors.3","entry":"` + boundTool(t) + `source:staticcheck.SA4006"`; !strings.Contains(said, want) {
		t.Errorf("want %s:\n%s", want, said)
	}
}

// overAChecker is one byte more than a checker's file may hold.
const overAChecker = 8<<20 + 1

// What prove, explain and a release say of a path too long to say whole hides
// a listed name that stands across the cut. With no names list the part of the
// name before the cut is shown, which holds the row to its place, and
// with a list that cannot be read nothing of the path is. A release refuses a
// listed name in what it would write before it says any path.
// Risk: a listed name is shown in part.
func TestProveExplainAndReleaseCommandsHideAListedNameBeforeTheCut(t *testing.T) {
	t.Parallel()
	// The cut falls between the two words of the made-up name.
	const big = "checkers/wrapcheck-plugin/aaaaaaaa zorb quux.js"
	for _, args := range [][]string{
		{"prove", "go.errors.3"},
		{"explain", "go.errors.3"},
		{"release", "--releases", "/out/r"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			for name, list := range map[string]string{"no list": "", "a list": "zorb quux\n", "a list that cannot be read": "re:(\n"} {
				more := map[string]string{"proof/grid.json": oneCellGrid, big: strings.Repeat("a", overAChecker)}
				if args[0] == "release" {
					// with the binding that names the checker, so its folder is
					// read for the cell's age; the big file is not among those given
					const bound = "language/go/rules/errors.jsonl"
					more[bound] = below(t, "../../host/assets/fixture/base")[bound]
				}
				r := provingOver(t, more, args...)
				if list != "" {
					names := filepath.Join(testenv.TempDir(t), "names")
					r.sc.out.SeedOutside(names, list)
					r.p.Config.NamesFile = names
				}
				r.run()
				said := r.sc.output() + strings.Join(r.sc.diag.Said, "\n")
				hidden := strings.HasPrefix(list, "re:")
				if args[0] == "release" && list == "zorb quux\n" {
					hidden = true
					if !strings.Contains(said, "a name on the names list stands in what the release would write") {
						t.Fatalf("%s: the release is not refused for the name:\n%s", name, said)
					}
				}
				if strings.Contains(said, "checkers/wrapcheck-plugin/aaaaaaaa") == hidden {
					t.Fatalf("%s: the path is said or left out against the list:\n%s", name, said)
				}
				if strings.Contains(said, "zorb") != (list == "") {
					t.Errorf("%s:\n%s", name, said)
				}
			}
		})
	}
}
