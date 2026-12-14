package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// affectedFiles is a module of a leaf and its importer, an unrelated package, a program and the library it
// is built from, a test helper that finds the root through git and a package whose tests read the tree
// through it with no ".." of their own, and a package whose tests build the program.
func affectedFiles() map[string]string {
	return map[string]string{
		"go.mod":           "module example.com/m\n\ngo 1.24\n",
		"leaf/leaf.go":     "package leaf\n\nconst L = 1\n",
		"user/user.go":     "package user\n\nimport \"example.com/m/leaf\"\n\nconst U = leaf.L\n",
		"other/other.go":   "package other\n\nconst O = 1\n",
		"lib/lib.go":       "package lib\n\nconst X = 1\n",
		"cmd/app/main.go":  "package main\n\nimport \"example.com/m/lib\"\n\nfunc main() { _ = lib.X }\n",
		"reader/reader.go": "package reader\n\nconst R = 1\n",
		"rootkit/rootkit.go": `package rootkit

import (
	"os/exec"
	"strings"
	"testing"
)

// Root is the top of the work tree, as git says it.
func Root(t testing.TB) string {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}
`,
		"reader/reader_test.go": `package reader

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/m/rootkit"
)

func TestReadsTheTree(t *testing.T) {
	if _, err := os.ReadFile(filepath.Join(rootkit.Root(t), "go.mod")); err != nil {
		t.Fatal(err)
	}
}
`,
		"journey/journey.go": "package journey\n\nconst J = 1\n",
		"journey/journey_test.go": `package journey

import (
	"os/exec"
	"testing"
)

func TestBuildsTheProgram(t *testing.T) {
	if out, err := exec.Command("go", "build", "-o", t.TempDir(), "example.com/m/cmd/app").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
}
`,
	}
}

// affectedAfter answers what affected prints against main for affectedModule's change, by pattern.
func affectedAfter(t *testing.T, change string) map[string]string {
	t.Helper()
	dir := affectedModule(t, change)
	var out, errs strings.Builder
	if code := runAffected(t.Context(), os.Environ(), []string{"-C", dir, "main"}, &out, &errs); code != exitDone || errs.String() != "" {
		t.Fatalf("a change to %s: exit %d, %q", change, code, errs.String())
	}
	chosen := map[string]string{}
	for l := range strings.Lines(out.String()) {
		pattern, why, ok := strings.Cut(strings.TrimRight(l, "\n"), "\t")
		if !ok {
			t.Fatalf("a line with no tab: %q", l)
		}
		chosen[pattern] = why
	}
	return chosen
}

// affectedModule writes the module on main, then on a branch appends to the file change, or makes it when
// it is not there, and answers the module's root.
func affectedModule(t *testing.T, change string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range affectedFiles() {
		put(t, dir, name, body)
	}
	git(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "work")
	was, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(change)))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	body := string(was) + "\n// changed\n"
	if len(was) == 0 && strings.HasSuffix(change, ".go") {
		body = "package " + filepath.Base(filepath.Dir(change)) + "\n"
	}
	put(t, dir, change, body)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "work")
	return dir
}

// TestTheGraphAloneMissesTheRootReaderAndTheBuilder is the control of plants (a) and (b): the same
// selection with no marks read, which is the changed packages and every package that depends on them,
// chooses neither the tree reader nor the builder for the changes that choose them, so those plants hold
// only because the marks are read.
func TestTheGraphAloneMissesTheRootReaderAndTheBuilder(t *testing.T) {
	t.Parallel()
	noMarks := func(map[string]*affectedPackage, func(string) ([]byte, error)) (map[string]testMarks, error) {
		return nil, nil
	}
	for change, plant := range map[string]string{"other/other.go": "./reader", "lib/lib.go": "./journey"} {
		lines, err := affectedIn(t.Context(), os.Environ(), affectedModule(t, change), "main", noMarks)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			if l.pattern == plant || l.pattern == "./..." {
				t.Errorf("a change to %s: the graph alone chooses %s (%s), so the plant proves nothing", change, l.pattern, l.why)
			}
		}
		if got := affectedAfter(t, change); got[plant] == "" {
			t.Errorf("a change to %s: the selection does not choose %s: %q", change, plant, got)
		}
	}
}

// TestALeafChangeSelectsTheLeafAndItsImportersAndNotAnUnrelatedPackage is the plant of the dispatch: a
// change to a leaf runs the leaf's tests and its importer's, and not those of a package that imports
// neither, nor those that build a program the leaf is not part of.
func TestALeafChangeSelectsTheLeafAndItsImportersAndNotAnUnrelatedPackage(t *testing.T) {
	t.Parallel()
	got := affectedAfter(t, "leaf/leaf.go")
	if !strings.Contains(got["./leaf"], "leaf/leaf.go") || !strings.Contains(got["./user"], "example.com/m/leaf") {
		t.Errorf("the leaf and its importer are not chosen for the change, with why: %q", got)
	}
	for _, not := range []string{"./other", "./lib", "./cmd/app", "./journey", "./..."} {
		if why, ok := got[not]; ok {
			t.Errorf("%s is chosen for a change it is no part of: %s", not, why)
		}
	}
}

// TestATestFileChangeSelectsItsOwnPackageAlone: a test file is part of no importer's build.
func TestATestFileChangeSelectsItsOwnPackageAlone(t *testing.T) {
	t.Parallel()
	got := affectedAfter(t, "leaf/leaf_test.go")
	if !strings.Contains(got["./leaf"], "test file") {
		t.Errorf("the package of the changed test file is not chosen for it: %q", got)
	}
	if why, ok := got["./user"]; ok {
		t.Errorf("the leaf's importer is chosen for a change to the leaf's test file: %s", why)
	}
}

// TestATreeReaderThroughARootHelperIsAlwaysSelected is plant (a): the reader's tests hold no "..", and
// reach the root through a test helper that asks git for it, so any change selects them, and the line
// names the helper.
func TestATreeReaderThroughARootHelperIsAlwaysSelected(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"other/other.go", "leaf/leaf_test.go"} {
		why := affectedAfter(t, change)["./reader"]
		if !strings.Contains(why, "example.com/m/rootkit") || !strings.Contains(why, "--show-toplevel") {
			t.Errorf("a change to %s: the tree reader is not chosen through its root helper: %q", change, why)
		}
	}
}

// TestABinaryBuilderIsSelectedWhenAProgramsImportGraphChanges is plant (b): a change to the library the
// program is built from selects the package whose tests go build it, and a change outside every program's
// graph does not.
func TestABinaryBuilderIsSelectedWhenAProgramsImportGraphChanges(t *testing.T) {
	t.Parallel()
	got := affectedAfter(t, "lib/lib.go")
	why := got["./journey"]
	if !strings.Contains(why, "build") || !strings.Contains(why, "example.com/m/cmd/app") || !strings.Contains(why, "journey_test.go") {
		t.Errorf("the builder is not chosen for a change to its program's graph, with why: %q", got)
	}
	if _, ok := got["./cmd/app"]; !ok {
		t.Errorf("the program that depends on the change is not chosen: %q", got)
	}
	if why, ok := affectedAfter(t, "other/other.go")["./journey"]; ok {
		t.Errorf("the builder is chosen for a change in no program's graph: %s", why)
	}
}

// TestAChangeThatIsNotGoSelectsTheWholeModule is plant (c): a yaml file alone selects ./..., and the line
// names the file. A Go file outside every listed package does too.
func TestAChangeThatIsNotGoSelectsTheWholeModule(t *testing.T) {
	t.Parallel()
	for _, change := range []string{"conf.yaml", "leaf/testdata/fixture.go"} {
		got := affectedAfter(t, change)
		if len(got) != 1 || !strings.Contains(got["./..."], change) {
			t.Errorf("a change to %s does not select the whole module alone, naming it: %q", change, got)
		}
	}
	var out, errs strings.Builder
	if code := runAffected(t.Context(), os.Environ(), nil, &out, &errs); code != exitUsage {
		t.Errorf("no base: exit %d, want usage", code)
	}
}

// TestFileMarksReadEachWayATestReachesTheRootOrBuilds holds each mark to the source that makes it, and a
// file that does not parse to the root mark, so the selection fails toward more.
func TestFileMarksReadEachWayATestReachesTheRootOrBuilds(t *testing.T) {
	t.Parallel()
	head := "package p\n\nimport (\n\t\"path/filepath\"\n\t\"runtime\"\n\ttestenv \"" + testkitModule + "\"\n)\n\n"
	for name, c := range map[string]struct {
		body               string
		root, build, every bool
	}{
		"a climbing path":      {body: `var _ = filepath.Join("..", "docs")`, root: true},
		"a climbing prefix":    {body: `var _ = "../../go.mod"`, root: true},
		"go's GOMOD":           {body: `var _ = []string{"env", "GOMOD"}`, root: true},
		"runtime.Caller":       {body: `var _, _, _, _ = runtime.Caller(0)`, root: true},
		"the kit's Build":      {body: `var _ = testenv.Build("cmd/gragas")`, build: true},
		"the kit's Build, all": {body: "var _ = testenv.Build(\"cmd/gragas\")\nvar _ = \"./...\"", build: true, every: true},
		"a go build call":      {body: `var _ = cmd("go", "install", "./cmd/x")`, build: true},
		"a go build line":      {body: `var _ = "CGO_ENABLED=0 go build -o bin ./cmd/x"`, build: true},
		"neither":              {body: `var _ = filepath.Join("a", "b..c", "./x")`},
		"does not parse":       {body: `func {`, root: true},
	} {
		m := fileMarks("p/p_test.go", []byte(head+c.body+"\n"))
		if (m.root != "") != c.root || (m.build != "") != c.build || m.every != c.every {
			t.Errorf("%s: marks %+v, want root %v, build %v, every %v", name, m, c.root, c.build, c.every)
		}
	}
}

// FuzzAffectedPackages reads any bytes as the stream go list -json prints. A stream it cannot read answers no
// packages and an error, so the selection is never made from part of one; a stream it reads answers the same
// packages when read again; and the selection over what it reads, for a Go change and for one that is not Go,
// names at least one pattern and never panics.
func FuzzAffectedPackages(f *testing.F) {
	for _, seed := range []string{
		`{"ImportPath": "example.com/m/leaf", "Name": "leaf", "GoFiles": ["leaf.go"]}` + "\n" + `{"ImportPath": "example.com/m/top", "Name": "top", "GoFiles": ["top.go"], "Imports": ["example.com/m/leaf"], "Deps": ["example.com/m/leaf"]}`,
		`{"ImportPath": "example.com/m/bad", "Error": {"Err": "no Go files\nmore"}}`,
		`{"ImportPath": "example.org/other"}`, `{"ImportPath": "example.com/m", "TestImports": ["example.com/m/leaf"]}`,
		"", "{", "null", "[]", `{"GoFiles": 5}`, "{}{}", `{"Error": null}`,
	} {
		f.Add([]byte(seed))
	}
	none := func(map[string]*affectedPackage, func(string) ([]byte, error)) (map[string]testMarks, error) {
		return nil, nil
	}
	read := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	f.Fuzz(func(t *testing.T, listed []byte) {
		pkgs, err := affectedPackages(listed)
		if err != nil {
			if pkgs != nil {
				t.Fatalf("affectedPackages(%q) answered %d packages with the error %v", listed, len(pkgs), err)
			}
			return
		}
		again, err := affectedPackages(listed)
		if err != nil || len(again) != len(pkgs) {
			t.Fatalf("affectedPackages(%q) answered %d packages and then %d, %v", listed, len(pkgs), len(again), err)
		}
		for i := range pkgs {
			if again[i].ImportPath != pkgs[i].ImportPath || len(again[i].Deps) != len(pkgs[i].Deps) || (again[i].Error == nil) != (pkgs[i].Error == nil) {
				t.Fatalf("affectedPackages(%q) package %d read %+v and then %+v", listed, i, pkgs[i], again[i])
			}
		}
		for _, changed := range [][]string{{"leaf/leaf.go"}, {"go.mod"}} {
			if lines := affectedSelect("example.com/m", slices.Clone(pkgs), changed, read, none); len(lines) == 0 {
				t.Fatalf("affectedPackages(%q) and a change of %v selected nothing", listed, changed)
			}
		}
	})
}
