package coreapi

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheReleaseHoldsACheckerForEachRowAndNoOther: --checkers names a folder
// with one folder for each row of checkers.jsonl. A rulebook that holds
// checkers and is given none, a row with no folder, a folder with no row and a
// loose file are each refused. The row go-analyzers is the folder
// --go-analyzers names, and each of the two is refused without the other.
// Risk: a release that names a checker it does not hold, or holds code nobody
// named.
func TestTheReleaseHoldsACheckerForEachRowAndNoOther(t *testing.T) {
	t.Parallel()
	const row = `{"name":"house","publisher":"team"}` + "\n"
	const ga = `{"name":"go-analyzers","publisher":"team"}` + "\n"
	for how, c := range map[string]struct {
		book, built map[string]string
		given       bool
		analyzers   bool
		says        string // "" for one that holds
	}{
		"a folder for the row":        {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x"}, true, false, ""},
		"no checkers at all":          {map[string]string{"rulebook.json": "{}\n"}, nil, false, false, ""},
		"rows and no folder given":    {map[string]string{"checkers.jsonl": row}, nil, false, false, "no --checkers folder"},
		"code and no folder given":    {map[string]string{"checkers/house/main.go": "x"}, nil, false, false, "no --checkers folder"},
		"a row with no folder":        {map[string]string{"checkers.jsonl": row}, map[string]string{"other/run.wasm": "x"}, true, false, "holds no files of it"},
		"a folder with no row":        {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x", "other/run.wasm": "x"}, true, false, "which no row"},
		"a file beside the folders":   {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x", "run.wasm": "x"}, true, false, "holds the file run.wasm"},
		"a row that names no folder":  {map[string]string{"checkers.jsonl": `{"name":"../x"}` + "\n"}, map[string]string{"house/run.wasm": "x"}, true, false, "names no checker"},
		"the analyzers beside a row":  {map[string]string{"checkers.jsonl": row + ga}, map[string]string{"house/run.wasm": "x"}, true, true, ""},
		"the analyzers alone":         {map[string]string{"checkers.jsonl": ga, "checkers/go-analyzers/go.mod": "m"}, nil, false, true, ""},
		"their row and no folder":     {map[string]string{"checkers.jsonl": ga, "checkers/go-analyzers/go.mod": "m"}, nil, false, false, "no --go-analyzers folder"},
		"their folder and no row":     {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x"}, true, true, "no row of checkers.jsonl is named"},
		"their folder below checkers": {map[string]string{"checkers.jsonl": row + ga}, map[string]string{"house/run.wasm": "x", "go-analyzers/a.go": "x"}, true, true, "not here"},
	} {
		w := porttest.NewWorld(t)
		// the checkout holds the files given in the checker's folder
		book := maps.Clone(c.book)
		if built := c.built["house/run.wasm"]; built != "" {
			book["checkers/house/run.wasm"] = built
		}
		root := w.Seed("/book", book)
		dir := ""
		if c.given {
			dir = string(w.Seed("/built", c.built))
			// the fake opens a folder it was seeded with and no other
			for at, data := range c.built {
				if name, file, below := strings.Cut(at, "/"); below {
					w.Seed(dir+"/"+name, map[string]string{file: data})
				}
			}
		}
		analyzers := ""
		if c.analyzers {
			analyzers = string(w.Seed("/analyzers", map[string]string{"a.go": "package a\n"}))
		}
		folders, code, err := compiledCheckers(context.Background(), w.Ports(), root, "", checkerDirs{built: dir, analyzers: analyzers})
		if c.says != "" {
			refused, ok := errors.AsType[*release.Refusal](err)
			if !ok || !strings.Contains(refused.Msg, c.says) {
				t.Errorf("%s: %v, want it refused saying %q", how, err, c.says)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", how, err)
			continue
		}
		// each checker is listed once with a digest, and the analyzers are no
		// folder of the answer, which the owner's inputs write
		var listed []string
		for _, r := range code {
			if !release.IsDigest(r.Digest) {
				t.Errorf("%s: %s has the digest %q", how, r.Name, r.Digest)
			}
			listed = append(listed, r.Name)
		}
		var want, built []string
		if c.analyzers {
			want = []string{release.GoAnalyzers}
		}
		if c.given {
			want, built = append(want, "house"), []string{dir + "/house"}
		}
		var got []string
		for _, f := range folders {
			got = append(got, f.Dir)
		}
		if !slices.Equal(listed, want) || !slices.Equal(got, built) {
			t.Errorf("%s: lists %v and writes %v, want %v and %v", how, listed, got, want, built)
		}
	}
}

// TestARowsTestsAreACommittedFileWithSomethingInIt: the tests a row of
// checkers.jsonl names are there when the path holds a committed file with more
// than white space, one that is only staged being none; a path that is not below the checker's folder is refused.
func TestARowsTestsAreACommittedFileWithSomethingInIt(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	committed := map[string]string{
		"checkers/house/test/a.test.mjs": "test()\n",
		"checkers/house/blank/b.test.ts": " \n\n",
	}
	files := maps.Clone(committed)
	files["checkers/house/staged/c.test.mjs"] = "test()\n"
	root := w.Seed("/book", files)
	w.SeedRepo(root, porttest.Repo{Index: files, Heads: map[string]porttest.Rev{"HEAD": {Files: committed}}})
	for how, c := range map[string]struct {
		tests string
		want  bool
	}{
		"a folder with a committed file":    {"test", true},
		"a committed file by its own path":  {"test/a.test.mjs", true},
		"a folder written with a slash":     {"test/", true},
		"a row that names no tests":         {"", false},
		"a file of white space":             {"blank", false},
		"the start of a folder's name":      {"tes", false},
		"a path that holds no file":         {"none", false},
		"a file that is staged and no more": {"staged", false},
	} {
		if got, err := rowTested(t.Context(), w.Ports().History, root, "house", c.tests); err != nil || got != c.want {
			t.Errorf("%s: tests %q: %v, %v; want %v", how, c.tests, got, err, c.want)
		}
	}
	for _, tests := range []string{".", "..", "../other/a", "/a", "test/../.."} {
		_, err := rowTested(t.Context(), w.Ports().History, root, "house", tests)
		if _, ok := errors.AsType[*release.Refusal](err); !ok {
			t.Errorf("tests %q: %v, want it refused", tests, err)
		}
	}
}

// TestARowDeclaresItsFolderForARulebookAtTheRoot: a folder of checkers/ with
// a row and no checker.yaml is declared where the rulebook is at the
// repository's root; one with neither is a finding, and a rulebook a folder
// below is not excused by a row for its own checkers/.
func TestARowDeclaresItsFolderForARulebookAtTheRoot(t *testing.T) {
	t.Parallel()
	const row = `{"name":"house","publisher":"team"}` + "\n"
	for how, c := range map[string]struct {
		dir   string
		files map[string]string
		found bool
	}{
		"a row at the root":    {"", map[string]string{"checkers.jsonl": row, "checkers/house/a.go": "x"}, false},
		"no row":               {"", map[string]string{"checkers/house/a.go": "x"}, true},
		"a row for another":    {"", map[string]string{"checkers.jsonl": row, "checkers/other/a.go": "x"}, true},
		"a book a folder down": {"rulebook", map[string]string{"checkers.jsonl": row, "rulebook/checkers.jsonl": row, "rulebook/checkers/house/a.go": "x"}, true},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("/book", c.files)
		in, _, err := checkerCode(w.Ports(), root, c.dir, model.Book{})
		if err != nil {
			t.Errorf("%s: %v", how, err)
			continue
		}
		in.Table = release.CheckerTable
		_, found := link.Checkers(in)
		if (len(found) > 0) != c.found {
			t.Errorf("%s: found %v; want a finding %v", how, found, c.found)
		}
	}
}

// TestACheckerWithNoRowIsToldToGiveItOne: a rulebook that holds checkers/ and
// no row is refused, and told to add the row and then give --checkers.
func TestACheckerWithNoRowIsToldToGiveItOne(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/book", map[string]string{"checkers/house/checker.yaml": "name: house\n"})
	_, _, err := compiledCheckers(context.Background(), w.Ports(), root, "", checkerDirs{built: "", analyzers: ""})
	refused, ok := errors.AsType[*release.Refusal](err)
	if !ok || !strings.Contains(refused.Hint, "a row in checkers.jsonl") || !strings.Contains(refused.Hint, "--checkers") {
		t.Errorf("no row: %v; want it refused, saying to add the row and give --checkers", err)
	}
}

// TestARulebookBelowTheTopReleasesItsBuiltCheckers: the rulebook in rulebook/,
// its row there, the checker and its committed tests in checkers/ at the
// repository's root: the release holds it and refuses nothing of it.
func TestARulebookBelowTheTopReleasesItsBuiltCheckers(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := map[string]string{
		"rulebook/checkers.jsonl":   `{"name":"house","publisher":"team","tests":"a.test.mjs"}` + "\n",
		"checkers/house/a.test.mjs": "test()\n",
		"checkers/house/run.wasm":   "x",
	}
	root := w.Seed("/book", files)
	w.SeedRepo(root, porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: files}}})
	dir := string(w.Seed("/built", map[string]string{"house/run.wasm": "x"}))
	w.Seed(dir+"/house", map[string]string{"run.wasm": "x"})
	_, code, err := compiledCheckers(t.Context(), w.Ports(), root, "rulebook", checkerDirs{built: dir, analyzers: ""})
	if err != nil || len(code) != 1 {
		t.Fatalf("code %+v, %v; want the one checker", code, err)
	}
	if _, refused := release.RowCode(code, model.Governance{CheckerPublishers: []string{"team"}}, nil, nil); len(refused) != 0 {
		t.Errorf("refused %+v; want nothing", refused)
	}
}

// TestCheckersNobodyReleasesTakeAnEmptyFolder: the rulebook in rulebook/, a
// folder in checkers/ at the repository's root and no row: given an empty
// --checkers folder, the release holds no checker and finds nothing; given
// none, it is refused. Risk: a rulebook that releases none of its checkers
// cannot be released.
func TestCheckersNobodyReleasesTakeAnEmptyFolder(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/book", map[string]string{"checkers/house/README.md": "not released\n"})
	empty := string(w.Seed("/built", map[string]string{}))
	folders, code, err := compiledCheckers(t.Context(), w.Ports(), root, "rulebook", checkerDirs{built: empty, analyzers: ""})
	if err != nil || len(folders) != 0 || len(code) != 0 {
		t.Errorf("an empty folder: %v, %+v, %v; want no checker and no refusal", folders, code, err)
	}
	in, _, err := checkerCode(w.Ports(), root, "rulebook", model.Book{})
	if err != nil {
		t.Fatal(err)
	}
	in.Table = release.CheckerTable
	if _, found := link.Checkers(in); len(found) != 0 {
		t.Errorf("found %v; want nothing", found)
	}
	_, _, err = compiledCheckers(t.Context(), w.Ports(), root, "rulebook", checkerDirs{built: "", analyzers: ""})
	if refused, ok := errors.AsType[*release.Refusal](err); !ok || !strings.Contains(refused.Msg, "no --checkers folder") {
		t.Errorf("no folder: %v; want it refused saying no --checkers folder is given", err)
	}
}
