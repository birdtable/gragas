package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// moving is a Tree under which the rulebook moves as its folder is opened.
type moving struct {
	port.Tree
	move func()
}

func (m moving) OpenIn(root model.Root, dir string) (model.Root, error) {
	at, err := m.Tree.OpenIn(root, dir)
	m.move()
	return at, err
}

// TestACheckOfARulebookThatMovedIsNeverAnAnswer: the folder looked at again
// is the one the rulebook was read in.
//
// Risk: a second look at a folder nothing was read from.
func TestACheckOfARulebookThatMovedIsNeverAnAnswer(t *testing.T) {
	t.Parallel()
	w, root := checkWorld(t, checkRepo(checkFiles(""), nil))
	moved := map[string]string{}
	for p, data := range checkFiles("") {
		moved[strings.TrimPrefix(p, "book/")] = data
	}
	p := w.Ports()
	p.Tree = moving{p.Tree, func() { w.Seed(checkRepoRoot, moved) }}
	out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root,
		OpenHistory: func() (port.History, error) { return p.History, nil }})
	if err == nil || !strings.Contains(err.Error(), "moved while it was checked") {
		t.Fatalf("check ended %s, refusal %v, error %v", out.Word(), ref, err)
	}
}

// vanishing is a Tree under which the grid of folder reads as never written, and
// the view of folder numbered last does not open: the folder was gone by then.
// Views are counted, so that no earlier one can answer for the second look.
type vanishing struct {
	port.Tree
	folder model.Root
	last   int
	views  *int
}

func (v vanishing) Read(root model.Root, p string) ([]byte, error) {
	if strings.HasSuffix(p, proof.Path) {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return v.Tree.Read(root, p)
}

func (v vanishing) FS(root model.Root) (fs.FS, error) {
	if root == v.folder {
		if *v.views++; *v.views == v.last {
			return nil, errors.New("the folder is gone")
		}
	}
	return v.Tree.FS(root)
}

// TestACheckOfARulebookThatGoesAwayIsNeverAnAnswer: the grid of a folder that
// went after validate read it is not the empty grid of a rulebook that proved
// nothing, so the run ends on an error.
//
// Risk: a failing cell that is no longer read, and a check that ends done.
// Planted: no second look at the folder.
func TestACheckOfARulebookThatGoesAwayIsNeverAnAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ dir, base string }{
		"a subfolder":                  {"book", "origin/main"},
		"a subfolder with no base ref": {"book", ""},
		"the root":                     {"", "origin/main"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{}
			for p, data := range checkFiles("") {
				files[path.Join(c.dir, strings.TrimPrefix(p, "book/"))] = data
			}
			w, _ := checkWorld(t, checkRepo(files, nil))
			root := w.Seed(checkRepoRoot, files)
			w.SeedRepo(root, checkRepo(files, nil))
			run := func(last int) (model.RulebookCheck, *model.Refusal, int, error) {
				p := w.Ports()
				views := new(int)
				p.Tree = vanishing{p.Tree, model.Root(path.Join(string(root), c.dir)), last, views}
				out, ref, err := coreapi.CheckRulebook(context.Background(), p, coreapi.CheckAsk{Root: root, BaseRef: c.base,
					OpenHistory: func() (port.History, error) { return p.History, nil }})
				return out, ref, *views, err
			}
			_, _, views, err := run(0)
			if err != nil {
				t.Fatalf("with the folder there: %v", err)
			}
			out, ref, _, err := run(views)
			if err == nil || !strings.Contains(err.Error(), "went away or was replaced while it was checked") {
				t.Fatalf("check ended %s, refusal %v, error %v; want the second look's", out.Word(), ref, err)
			}
		})
	}
}

// atState is a Tree under which the project goes away as the state file is
// read, after every look the check takes on its way.
type atState struct {
	port.Tree
	folder model.Root
	gone   *bool
}

func (v atState) Read(root model.Root, p string) ([]byte, error) {
	if strings.HasSuffix(p, "state.json") {
		*v.gone = true
	}
	if *v.gone {
		return nil, &fs.PathError{Op: "open", Path: p, Err: fs.ErrNotExist}
	}
	return v.Tree.Read(root, p)
}

func (v atState) FS(root model.Root) (fs.FS, error) {
	if *v.gone && root == v.folder {
		return nil, errors.New("the folder is gone")
	}
	return v.Tree.FS(root)
}

// TestACheckOfAProjectThatGoesAwayIsNeverAnAnswer: the records of a project
// that went away read as never written, so the run ends on an error; with the
// project still there the same findings are the answer's.
//
// Risk: a finding lost after the last look, and a check that ends green.
// Planted: no look at the end.
func TestACheckOfAProjectThatGoesAwayIsNeverAnAnswer(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file, data string
		kind       model.GateKind
	}{
		"an unread record": {".gragas/waivers.yaml", "format: 1\nwaivers: []\n", model.GateUnreadRecord},
		"an expired exemption": {"gate/exemptions.json", jsonLine("exemptions:\n  - rule: go.errors.1\n    path: a.go\n    reason: r\n" +
			"    exit: a.go\n    owner: o\n    expires: 2020-01-01\n"), model.GateExemption},
		"exemptions of the old name": {"gate/exemptions.yaml", "exemptions: []\n", model.GateUnreadRecord},
	} {
		for _, goes := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, gone %t", name, goes), func(t *testing.T) {
				t.Parallel()
				files := map[string]string{"a.go": "package p\n", c.file: c.data}
				w, l, a := releaseWorldOn(t, releaseStated(testedIdentity("0.1.0"), "k"), "2.5.0", "v1.0.0", files)
				w.Seed("/book", releaseStated(testedIdentity("0.1.0"), "k"))
				a.Files.Waivers, a.Files.State = ".gragas/waivers.jsonl", ".gragas/state.json"
				p := w.Ports()
				if goes {
					p.Tree = atState{p.Tree, l.Root, new(bool)}
				}
				got, err := coreapi.CheckProjectLoaded(context.Background(), p, l, a)
				switch {
				case goes && (err == nil || !strings.Contains(err.Error(), "went away or was replaced while it was checked")):
					t.Fatalf("check ended %s, error %v; want the last look's", got.Word(), err)
				case !goes && (err != nil || len(ofKind(got, c.kind)) == 0):
					t.Fatalf("findings %+v, error %v", got.Findings, err)
				}
			})
		}
	}
}

// TestACheckOfAProjectWhoseRulebookGoesAwayIsNeverAnAnswer: a file of the
// rulebook's folder that went away reads as one it does not ship.
//
// Risk: the project's folder looked at again and the rulebook's not.
func TestACheckOfAProjectWhoseRulebookGoesAwayIsNeverAnAnswer(t *testing.T) {
	t.Parallel()
	w, l, a := releaseWorldOn(t, releaseStated(testedIdentity("0.1.0"), "k"), "2.5.0", "v1.0.0", map[string]string{"a.go": "package p\n"})
	w.Seed("/book", releaseStated(testedIdentity("0.1.0"), "k"))
	a.Files.State = ".gragas/state.json"
	p := w.Ports()
	p.Tree = atState{p.Tree, l.Rulebook, new(bool)}
	got, err := coreapi.CheckProjectLoaded(context.Background(), p, l, a)
	if err == nil || !strings.Contains(err.Error(), "went away or was replaced while it was checked") {
		t.Fatalf("check ended %s, error %v; want the last look's", got.Word(), err)
	}
}
