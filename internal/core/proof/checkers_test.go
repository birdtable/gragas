package proof_test

import (
	"io/fs"
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkerTree is a Tree of files by path that lists a folder's files below
// it, as the real one does, and reads one held to its bound.
type checkerTree struct {
	port.Tree
	files map[string]string
	big   map[string]int64 // a size listed in place of the file's own
}

func (s checkerTree) List(_ model.Root, dir string, _ model.Scope) ([]model.Entry, error) {
	out := []model.Entry{}
	for p, data := range s.files {
		if strings.HasPrefix(p, dir+"/") {
			size := int64(len(data))
			if n, ok := s.big[p]; ok {
				size = n
			}
			out = append(out, model.Entry{Path: p, Size: size})
		}
	}
	return out, nil
}

func (s checkerTree) ReadWithin(_ model.Root, p string, _ int64, _ port.Names) ([]byte, error) {
	data, ok := s.files[p]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return []byte(data), nil
}

// checkerRules is one rule whose two bindings name the checkers a and b.
func checkerRules() []model.Rule {
	return []model.Rule{{ID: "go.errors.1", Bindings: []model.Binding{
		{Tool: "lint", Key: "x", Checker: "a"}, {Tool: "lint", Key: "y", Checker: "b"}, {Tool: "lint", Key: "z"},
	}}}
}

func checkerFiles() map[string]string {
	return map[string]string{
		"checkers/a/checker.yaml":     "format: 3\nname: a\n",
		"checkers/a/rule.yml":         "id: a\n",
		"checkers/b/checker.yaml":     "format: 3\nname: b\n",
		"pairs/go.errors.1/1/good.go": "package x\n",
	}
}

// TestCheckerCodeChangesWithEveryFileOfItsFolderAndNoOther is the checker
// code a cell is keyed by (F2): a file of the checker's folder changed,
// added, taken out or renamed is another digest, and a file of another
// checker's folder or outside checkers/ changes nothing of it. Risk: a cell
// proven under one checker's code kept once the code under its name moved.
func TestCheckerCodeChangesWithEveryFileOfItsFolderAndNoOther(t *testing.T) {
	t.Parallel()
	code := func(files map[string]string) map[string]model.Digest {
		t.Helper()
		got, err := proof.CheckerCode(nil, checkerTree{files: files}, "r", checkerRules())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := code(checkerFiles())
	if len(before) != 2 || before["a"] == "" || before["b"] == "" || before["a"] == before["b"] {
		t.Fatalf("the code of the two checkers named: %v", before)
	}
	for name, change := range map[string]func(map[string]string){
		"a file's bytes":   func(f map[string]string) { f["checkers/a/rule.yml"] = "id: a2\n" },
		"a file added":     func(f map[string]string) { f["checkers/a/more/rule.yml"] = "" },
		"a file taken out": func(f map[string]string) { delete(f, "checkers/a/rule.yml") },
		"a file renamed": func(f map[string]string) {
			f["checkers/a/rule2.yml"] = f["checkers/a/rule.yml"]
			delete(f, "checkers/a/rule.yml")
		},
		"bytes moved along": func(f map[string]string) { f["checkers/a/checker.yaml"] += "id: a\n"; f["checkers/a/rule.yml"] = "" },
	} {
		files := checkerFiles()
		change(files)
		after := code(files)
		if after["a"] == before["a"] {
			t.Errorf("%s in a's folder, and a's code did not change: %s", name, after["a"])
		}
		if after["b"] != before["b"] {
			t.Errorf("%s in a's folder changed b's code", name)
		}
	}
	files := checkerFiles()
	files["checkers/c/rule.yml"] = "id: c\n"
	files["pairs/go.errors.1/1/bad.go"] = "package x // bad\n"
	if got := code(files); !maps.Equal(got, before) {
		t.Errorf("files of no named checker changed the code: %v, was %v", got, before)
	}
	empty := code(map[string]string{})
	if empty["a"] == "" || empty["a"] != empty["b"] {
		t.Errorf("a checker with no files has the digest of no files: %v", empty)
	}
}

// TestCheckerCodeRefusesAFileOverItsBoundAndANameThatIsNoFolder: checker
// code is a repository's data, so a file past MostCheckerFile ends the run
// naming it, unread, and a checker name that is not one folder of checkers/
// is never listed. Risk: a key taken over a file read whole whatever its
// size, or over a folder outside checkers/.
func TestCheckerCodeRefusesAFileOverItsBoundAndANameThatIsNoFolder(t *testing.T) {
	t.Parallel()
	big := checkerTree{files: checkerFiles(), big: map[string]int64{"checkers/a/rule.yml": proof.MostCheckerFile + 1}}
	if _, err := proof.CheckerCode(nil, big, "r", checkerRules()); err == nil || !strings.Contains(err.Error(), "checkers/a/rule.yml is over") {
		t.Errorf("a file over the bound: %v", err)
	}
	for _, name := range []string{"..", ".", "a/../../x", "a" + `\` + "b"} {
		rules := []model.Rule{{ID: "go.errors.1", Bindings: []model.Binding{{Tool: "lint", Checker: name}}}}
		if _, err := proof.CheckerCode(nil, checkerTree{files: checkerFiles()}, "r", rules); err == nil {
			t.Errorf("the checker %q was listed", name)
		}
	}
}
