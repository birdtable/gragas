package proof_test

import (
	"errors"
	"io/fs"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

var errDisk = errors.New("the disk did not answer")

// failingTree is a Tree that fails in one call for one path, "" for the root itself.
type failingTree struct {
	port.Tree
	call, path string
}

func (f failingTree) fails(call, path string) error {
	if f.call == call && f.path == path {
		return errDisk
	}
	return nil
}

func (f failingTree) FS(root model.Root) (fs.FS, error) {
	if err := f.fails("open", ""); err != nil {
		return nil, err
	}
	view, err := f.Tree.FS(root)
	return failingFS{view, f}, err
}

func (f failingTree) Stat(root model.Root, path string) (model.Entry, error) {
	if err := f.fails("stat", path); err != nil {
		return model.Entry{}, err
	}
	return f.Tree.Stat(root, path)
}

func (f failingTree) ReadWithin(root model.Root, path string, most int64, names port.Names) ([]byte, error) {
	if err := f.fails("read", path); err != nil {
		return nil, err
	}
	return f.Tree.ReadWithin(root, path, most, names)
}

type failingFS struct {
	fs.FS
	tree failingTree
}

func (f failingFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if err := f.tree.fails("list", name); err != nil {
		return nil, err
	}
	return fs.ReadDir(f.FS, name)
}

// openedFailing opens two runs, list and more, where one call fails.
func openedFailing(t *testing.T, call, path string) ([]proof.OpenedRun, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/project", joined(
		runFolder(t, "list", map[string]string{"list.out": "notes  3\n"}),
		runFolder(t, "more", map[string]string{"more.out": "notes  4\n"}),
	))
	return proof.OpenRecordedRuns(failingTree{w.Ports().Tree, call, path}, root)
}

// TestARecordedRunFolderTheSystemDoesNotList is an error, and never "none".
func TestARecordedRunFolderTheSystemDoesNotList(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ call, path string }{
		"root not opened":     {"open", ""},
		"root not listed":     {"list", "."},
		".gragas not listed":  {"list", ".gragas"},
		"the runs not listed": {"list", proof.RunsDir},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if runs, err := openedFailing(t, c.call, c.path); !errors.Is(err, errDisk) || runs != nil {
				t.Errorf("got %d runs and %v, want the system's own error", len(runs), err)
			}
		})
	}
}

// TestARecordedRunTheSystemDoesNotRead refuses that run by its name, says nothing of the system, and stops no other.
func TestARecordedRunTheSystemDoesNotRead(t *testing.T) {
	t.Parallel()
	const dir = proof.RunsDir + "/list"
	for name, c := range map[string]struct{ call, path, output, why string }{
		"not listed":         {"list", dir, "", "the folder could not be listed"},
		"no size":            {"stat", dir + "/list.out", "list.out", "could not be read"},
		"run.json not read":  {"read", dir + "/run.json", "run.json", "could not be read"},
		"an output not read": {"read", dir + "/list.out", "list.out", "could not be read"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runs, err := openedFailing(t, c.call, c.path)
			if err != nil || len(runs) != 2 {
				t.Fatalf("got %d runs and %v, want two", len(runs), err)
			}
			r, ok := errors.AsType[*proof.RecordRefusal](runs[0].Err)
			if !ok || runs[0].Run != nil || r.Name != "list" || r.Output != c.output || !strings.Contains(r.Why, c.why) {
				t.Errorf("got %+v, want list refused at %q: %s", runs[0], c.output, c.why)
			}
			if errors.Is(runs[0].Err, errDisk) {
				t.Error("the refusal carries the system's own words")
			}
			if runs[1].Err != nil || runs[1].Run == nil {
				t.Errorf("the other run is stopped too: %+v", runs[1])
			}
		})
	}
}
