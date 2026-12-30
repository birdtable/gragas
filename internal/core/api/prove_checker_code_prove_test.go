package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// builtChecker is the checker wrap-plugin of the prove world, built.
const builtChecker = "checkers/wrap-plugin/dist/plugin/index.js"

// selfLink is the folder a run resolves the rulebook's own package from.
func selfLink() string { return "node_modules/" + testedIdentity("0.1.0").Name }

// checkerProveWorld is the prove world served by eslint, its binding naming the
// checker wrap-plugin, built below the root, whose package.json names it after
// the rulebook. link, when not "", is where the self link leads. It answers the
// checker each entry of a build was told of, by the binding's key.
func checkerProveWorld(t *testing.T, link string, more map[string]string, edit ...func(*model.Book)) (proveWorld, *[]plugin.BuildChecker) {
	t.Helper()
	files := map[string]string{
		"book/checkers.jsonl":              `{"name":"wrap-plugin","tool":"eslint","publisher":"team-a"}` + "\n",
		builtChecker:                       "export default {}\n",
		"node_modules/eslint/package.json": `{"name":"eslint","version":"2.5.0"}`,
		"package.json":                     `{"name":"` + testedIdentity("0.1.0").Name + `"}`,
	}
	maps.Copy(files, more)
	// an empty text takes a file out
	maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
	book := proveBookValue(append([]func(*model.Book){
		boundAs(func(x *model.Binding) { x.Tool, x.Checker = "eslint", "wrap-plugin" }),
		testedAs(model.Version{Name: "eslint", Version: "2.5.0"}),
	}, edit...)...)
	pw := newProveWorldServingOf(t, "eslint", book, files)
	pw.standin.Facts.ResolveFrom = new("node_modules")
	pw.standin.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", "--save-exact", "eslint@2.5.0"}}
	pw.standin.Facts.Needs = []string{plugin.FeatureEntryChecker}
	if link != "" {
		pw.w.Link(pw.root, selfLink(), link)
	}
	told := &[]plugin.BuildChecker{}
	build := pw.standin.OnBuild
	pw.standin.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
		for _, p := range in.Packages {
			for _, e := range p.Entries {
				if e.Checker != nil {
					*told = append(*told, *e.Checker)
				}
			}
		}
		return importing(build, in)
	}
	return pw, told
}

// importing is build's answer with the import a plugin writes for each checker
// it is told of, so a preset differs by what was told.
func importing(build func(plugin.BuildRequest) (plugin.BuildResponse, error), in plugin.BuildRequest) (plugin.BuildResponse, error) {
	out, err := build(in)
	for _, p := range in.Packages {
		for _, e := range p.Entries {
			if e.Checker != nil && len(out.Files) > 0 {
				out.Files[0].Text += "import " + e.Checker.Package + "/" + e.Checker.Folder + "\n"
			}
		}
	}
	return out, err
}

// proveNoCell proves and wants no cell, and a line that holds why.
func proveNoCell(t *testing.T, pw proveWorld, why string) {
	t.Helper()
	got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(got.Unconfigured, "\n")
	if len(got.Cells) != 0 || got.Word == model.Done || !strings.Contains(said, why) {
		t.Errorf("word %s, cells %+v, said %q; want no cell and %q", got.Word, got.Cells, said, why)
	}
}

// TestProveTellsThePluginWhereTheRulebooksOwnCheckerStands: the built checker
// is loaded through the self link.
func TestProveTellsThePluginWhereTheRulebooksOwnCheckerStands(t *testing.T) {
	t.Parallel()
	pw, told := checkerProveWorld(t, "..", nil)
	got, err := coreapi.Prove(t.Context(), pw.ports, named(pw.root, true))
	if err != nil {
		t.Fatal(err)
	}
	if got.Word != model.Done || len(got.Cells) != 1 || got.Cells[0].Result != model.TruthPass {
		t.Fatalf("got %+v, want done with one passing cell", got)
	}
	want := plugin.BuildChecker{Package: testedIdentity("0.1.0").Name, Folder: "checkers/wrap-plugin"}
	if len(*told) == 0 || (*told)[0] != want {
		t.Errorf("the builds were told %+v, want %+v", *told, want)
	}
}

// TestProveWritesNoCellOfACheckerItWouldNotLoad: Risk: a pass proven by code
// other than the bytes the cell is keyed by.
func TestProveWritesNoCellOfACheckerItWouldNotLoad(t *testing.T) {
	t.Parallel()
	name := testedIdentity("0.1.0").Name
	for _, c := range []struct {
		name, link, why string
		more            map[string]string
		set             func(proveWorld)
		edit            []func(*model.Book)
	}{
		{name: "no self link", why: "link the rulebook's repository to itself"},
		{name: "an installed copy that differs", why: "is not a link to the folder", more: map[string]string{selfLink() + "/" + builtChecker: "export default 1\n"}},
		{name: "a link to another folder", link: "../other", why: "is not a link to the folder", more: map[string]string{"other/x": "x\n"}},
		{name: "exports that lead elsewhere", link: "..", why: "has exports", more: map[string]string{"package.json": `{"name":"` + name + `","exports":{"./*":"./other/*"}}`}},
		{name: "a package.json of another name", link: "..", why: "does not name it", more: map[string]string{"package.json": `{"name":"other"}`}},
		{name: "a nearer package in a pair's files", link: "..", why: "in the place of", edit: []func(*model.Book){pairsAt("sub/node_modules/" + name + "/errors.js")}},
		{name: "an example's package.json that answers the import", link: "..", why: "places package.json", edit: []func(*model.Book){pairsAt("package.json")},
			more: map[string]string{"book/pairs/go.errors.1/1/good.go": `{"name":"` + strings.ToUpper(name) + `","exports":"./x.js"}`}},
		{name: "an example's package.json in a folder", link: "..", why: "places sub/package.json", edit: []func(*model.Book){pairsAt("sub/package.json")},
			more: map[string]string{"book/pairs/go.errors.1/1/bad.go": `{"name":"` + name + `","exports":"./x.js"}`, "book/pairs/go.errors.1/1/good.go": "{}\n"}},
		{name: "a package.json above a checker that has none", link: "..", why: "checkers/package.json is there", more: map[string]string{"checkers/package.json": `{"type":"commonjs"}`}},
		{name: "a link in dist", link: "..", why: "is a link or no file", set: func(pw proveWorld) { pw.w.Link(pw.root, "checkers/wrap-plugin/dist/other.js", "plugin/index.js") }},
		{name: "a node_modules left by the build", link: "..", why: "checkers/wrap-plugin/node_modules is there", more: map[string]string{"checkers/wrap-plugin/node_modules/typescript/bin/tsc": "x\n"},
			set: func(pw proveWorld) {
				pw.w.Link(pw.root, "checkers/wrap-plugin/node_modules/.bin/tsc", "../typescript/bin/tsc")
			}},
		{name: "not built", link: "..", why: "is not built", more: map[string]string{builtChecker: "", "checkers/wrap-plugin/src/index.ts": "x\n"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			pw, told := checkerProveWorld(t, c.link, c.more, c.edit...)
			if c.set != nil {
				c.set(pw)
			}
			proveNoCell(t, pw, c.why)
			if len(*told) != 0 {
				t.Errorf("a build was told %+v of a checker that is not loaded", *told)
			}
		})
	}
}

// TestProveSaysBeforeARunAtTheSandboxedLevelThatACheckerIsNotRun: Node reads
// a file of the root there, which the sandbox cannot grant alone. Risk: the run
// starts and fails in Node's own words.
func TestProveSaysBeforeARunAtTheSandboxedLevelThatACheckerIsNotRun(t *testing.T) {
	t.Parallel()
	for _, apply := range []bool{false, true} {
		pw, told := checkerProveWorld(t, "..", nil)
		ask := named(pw.root, apply)
		ask.Level = model.Sandboxed
		got, err := coreapi.Prove(t.Context(), pw.ports, ask)
		if err != nil {
			t.Fatal(err)
		}
		said := strings.Join(got.Unconfigured, "\n")
		if len(got.Cells) != 0 || len(got.Planned) != 0 || !strings.Contains(said, "--level isolated runs it") {
			t.Errorf("apply %v: cells %+v, planned %+v, said %q; want neither and --level isolated named", apply, got.Cells, got.Planned, said)
		}
		if len(*told) != 0 {
			t.Errorf("apply %v: a build was told %+v", apply, *told)
		}
	}
}

// TestProveLoadsNoCheckerOfAnotherRulebookAndNonePluginsCannotTake: the other
// two reasons the rules are not run.
func TestProveLoadsNoCheckerThatIsNotItsToLoad(t *testing.T) {
	t.Parallel()
	t.Run("another rulebook's", func(t *testing.T) {
		t.Parallel()
		pw, _ := checkerProveWorld(t, "..", map[string]string{"book/checkers.jsonl": `{"name":"wrap-plugin","tool":"eslint","publisher":"team-a","from":"other"}` + "\n"},
			func(b *model.Book) { b.Identity.Imports = []model.Import{{Rulebook: "other", Version: "1.0.0"}} })
		proveNoCell(t, pw, "another rulebook")
	})
	t.Run("a plugin without the feature", func(t *testing.T) {
		t.Parallel()
		pw, told := checkerProveWorld(t, "..", nil)
		pw.standin.Facts.Wiring = &plugin.Wiring{Install: []string{"npm", "install", "--save-exact", "eslint@2.5.0"}}
		pw.standin.Facts.Needs = nil
		proveNoCell(t, pw, "takes no checker code")
		if len(*told) != 0 {
			t.Errorf("a build was told %+v", *told)
		}
	})
}

// TestProveWritesNoCellOfACheckerThatChangedWhileItRan: Risk: the key taken
// before the run, and the code loaded in it another.
func TestProveWritesNoCellOfACheckerThatChangedWhileItRan(t *testing.T) {
	t.Parallel()
	pw, _ := checkerProveWorld(t, "..", nil)
	ask := named(pw.root, true)
	changed := false
	pw.ports.Tree = rebuiltTree{Tree: pw.ports.Tree, rebuilt: &changed}
	ask.Judged = func(int, int) { changed = true }
	got, err := coreapi.Prove(t.Context(), pw.ports, ask)
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(got.Unconfigured, "\n")
	if !changed || len(got.Cells) != 0 || !strings.Contains(said, "changed while the run went on") {
		t.Errorf("changed %v, cells %+v, said %q; want no cell", changed, got.Cells, said)
	}
}

// rebuiltTree reads the built checker as other bytes once rebuilt says so.
type rebuiltTree struct {
	port.Tree

	rebuilt *bool
}

func (x rebuiltTree) ReadWithin(root model.Root, p string, most int64, names port.Names) ([]byte, error) {
	if *x.rebuilt && p == builtChecker {
		return []byte("export default 2\n"), nil
	}
	return x.Tree.ReadWithin(root, p, most, names)
}
