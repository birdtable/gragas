package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	packagesRoot = "tsc --noEmit"
	packagesLine = "tsc --noEmit -p "
	packageOwn   = ".gragas/manifest.json"
	packageText  = `{"format":1,"parts":["ts"]}` + "\n"
)

// withPackages is files with a package in each of dirs.
func withPackages(files map[string]string, dirs ...string) map[string]string {
	for _, dir := range dirs {
		files[dir+"/"+packageOwn] = packageText
	}
	return files
}

// projectOfPackages is the facts of a project of files, whose tsc gives a line for one
// config below the root, with the packages found as init finds them.
func projectOfPackages(t *testing.T, files map[string]string) *ciFacts {
	t.Helper()
	w := porttest.NewWorld(t)
	files[".git"] = ""
	root := w.Seed("proj", files)
	released := map[string]modelplugin.Tool{"tsc": {Tool: "tsc",
		Config: &modelplugin.ToolConfig{Files: []string{"tsconfig.json", "package.json"}},
		Locate: &modelplugin.Locate{Npm: &modelplugin.LocateNpm{Manifest: "package.json"}},
		Wiring: &modelplugin.Wiring{RunLine: new(packagesRoot), RunLineConfig: new("{tool} --noEmit -p {config}")}}}
	ask := ProjectAsk{}
	ask.Files.Manifest = packageOwn
	dirs, err := packageFolders(t.Context(), w.Ports(), root, model.Pin{Tags: model.DeclaredTags([]string{"ts"}, nil)}, released, ask)
	if err != nil {
		t.Fatal(err)
	}
	return &ciFacts{tree: w.Ports().Tree, root: root, workflow: shippedWorkflow(t), read: true, noPlugin: true,
		released: released,
		packages: packageLines{dirs: dirs, words: ShippedWords().read,
			places: []string{".github/workflows/*.yml", ".gitlab-ci.yml"}}}
}

func rootLine() model.ProjectWiring {
	return model.ProjectWiring{Lines: []model.WiringLine{
		atPlace(model.WiringLine{Kind: model.WiringCI, Tool: "tsc", Text: packagesRoot},
			model.WiringPlace{How: model.WiringAsCommand}, "one step of your CI"),
		{Kind: model.WiringRun, Tool: "tsc", Text: packagesRoot},
	}}
}

func textsOf(w model.ProjectWiring) []string {
	out := make([]string, len(w.Lines))
	for i, l := range w.Lines {
		out[i] = l.Text
	}
	return out
}

// TestEachPackagesConfigGetsALineAfterTheRoots: each package below the root
// whose config is there, or is asked for by a line of the same answer, gets the
// line, after the root's, for the same place, sorted by path; the whole workflow
// holds them all.
// Risk: a CI that follows every printed line never checks a package.
func TestEachPackagesConfigGetsALineAfterTheRoots(t *testing.T) {
	t.Parallel()
	f := projectOfPackages(t, withPackages(map[string]string{
		"tsconfig.json":       "{}",
		"c/tsconfig.json":     "{}",
		"a/tsconfig.json":     "{}",
		"held/package.json":   `{"tsc": {}}`,
		"other/package.json":  "{}",
		"tools/tsconfig.json": "{}",
	}, "b", "c", "a", "held", "other", "bare"))
	w := rootLine()
	w.Lines = append(w.Lines, model.WiringLine{Kind: model.WiringImport, Tool: "tsc", Text: "./x",
		Place: model.WiringPlace{File: "b/tsconfig.json"}})
	got := f.perPackage(w)
	want := []string{packagesRoot, packagesLine + "a/tsconfig.json", packagesLine + "b/tsconfig.json",
		packagesLine + "c/tsconfig.json", packagesLine + "held/package.json", packagesRoot, "./x"}
	if !slices.Equal(textsOf(got), want) {
		t.Fatalf("the lines are %q, want %q", textsOf(got), want)
	}
	for _, l := range got.Lines[1:5] {
		if l.Kind != model.WiringCI || l.Tool != "tsc" || l.Place != got.Lines[0].Place || l.Where != got.Lines[0].Where {
			t.Errorf("not at the root line's place: %+v", l)
		}
	}
	whole := f.whole(got)
	if len(whole.Files) != 1 {
		t.Fatalf("the whole workflow: %+v", whole.Files)
	}
	for _, line := range want[:5] {
		if !strings.Contains(whole.Files[0].Text, line+"\n") {
			t.Errorf("the whole workflow lacks %q:\n%s", line, whole.Files[0].Text)
		}
	}
}

// TestAPackageLineTheCIHasIsLeftOut: a line a CI step runs already is not
// printed, and one is printed where the CI file can't be read.
// Risk: a person adds a step twice, or a package goes unchecked.
func TestAPackageLineTheCIHasIsLeftOut(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		ci   string
		want []string
	}{
		"held": {"on: [push, pull_request]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + packagesLine + "a/tsconfig.json\n",
			[]string{packagesRoot, packagesLine + "b/tsconfig.json", packagesRoot}},
		"unreadable": {"{{{", []string{packagesRoot, packagesLine + "a/tsconfig.json", packagesLine + "b/tsconfig.json", packagesRoot}},
	} {
		f := projectOfPackages(t, map[string]string{".github/workflows/ci.yml": c.ci,
			"a/tsconfig.json": "{}", "b/tsconfig.json": "{}", "a/" + packageOwn: packageText, "b/" + packageOwn: packageText})
		if got := textsOf(f.perPackage(rootLine())); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestAPathALineCantHoldGetsNoLineAndIsNamed: a config whose path a shell would
// read as more than itself, or a tool as an option, gets no line and is named.
// Risk: a printed line runs another command than it shows.
func TestAPathALineCantHoldGetsNoLineAndIsNamed(t *testing.T) {
	t.Parallel()
	files := withPackages(map[string]string{"a/tsconfig.json": "{}"}, "a")
	for _, dir := range []string{"-x", "a b", "p$(id)"} {
		files[dir+"/tsconfig.json"] = "{}"
		files = withPackages(files, dir)
	}
	got := projectOfPackages(t, files).perPackage(rootLine())
	if want := []string{packagesRoot, packagesLine + "a/tsconfig.json", packagesRoot}; !slices.Equal(textsOf(got), want) {
		t.Errorf("the lines are %q, want %q", textsOf(got), want)
	}
	want := []string{"-x/tsconfig.json", "a b/tsconfig.json", "p$(id)/tsconfig.json"}
	if !slices.Equal(got.NoPackageLine, want) {
		t.Errorf("named %q, want %q", got.NoPackageLine, want)
	}
	said := SaidWiring(func(s string) string { return strings.ReplaceAll(s, "a b", "said") }, got)
	if !slices.Contains(said.NoPackageLine, "said/tsconfig.json") {
		t.Errorf("the names are not said through the mask: %q", said.NoPackageLine)
	}
}

// TestAnUpgradeComparesNoPackageLine: an upgrade prints no tool's root CI line,
// and so none for a package.
// Risk: an upgrade asks for lines as new that init never printed.
func TestAnUpgradeComparesNoPackageLine(t *testing.T) {
	t.Parallel()
	f := projectOfPackages(t, withPackages(map[string]string{"a/tsconfig.json": "{}"}, "a"))
	side, err := sideOf(ProjectWiringAsk{Tools: []string{"tsc"}, Released: f.released}, wiredAt(f.tree, f.root), map[string]bool{"tsc": true})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range side.lines {
		if l.Kind == model.WiringCI {
			t.Errorf("an upgrade holds a CI line: %+v", l)
		}
	}
}
