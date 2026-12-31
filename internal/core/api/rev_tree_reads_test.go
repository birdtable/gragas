package coreapi_test

import (
	"errors"
	"io/fs"
	"math"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// noDisk is a Tree with no disk behind it: every call of it panics with
// diskReached, so a rev tree's call that reaches the Tree it wraps is seen. It
// names each method of port.Tree and embeds none, so a method Tree gains
// stops the build here.
type noDisk struct{}

var _ port.Tree = noDisk{}

const diskReached = "the rev tree reached the disk"

func (noDisk) Open(string) (model.Root, error)           { panic(diskReached) }
func (noDisk) Locate(string, string) (model.Root, error) { panic(diskReached) }
func (noDisk) Read(model.Root, string) ([]byte, error)   { panic(diskReached) }
func (noDisk) ReadWithin(model.Root, string, int64, port.Names) ([]byte, error) {
	panic(diskReached)
}
func (noDisk) Stat(model.Root, string) (model.Entry, error) { panic(diskReached) }
func (noDisk) List(model.Root, string, model.Scope) ([]model.Entry, error) {
	panic(diskReached)
}
func (noDisk) Within(model.Root, string) (string, error)     { panic(diskReached) }
func (noDisk) Written(model.Root, string) (string, error)    { panic(diskReached) }
func (noDisk) OpenIn(model.Root, string) (model.Root, error) { panic(diskReached) }
func (noDisk) FS(model.Root) (fs.FS, error)                  { panic(diskReached) }

// reachesTheDisk calls the method name of tree with args, and answers whether
// it reached noDisk. Any other panic is a fault and goes on.
func reachesTheDisk(tree port.Tree, name string, args []reflect.Value) (reached bool) {
	defer func() {
		switch v := recover(); v {
		case nil:
		case diskReached:
			reached = true
		default:
			panic(v)
		}
	}()
	reflect.ValueOf(tree).MethodByName(name).Call(args)
	return false
}

// TestARevTreeAnswersEveryReadOfItsRootWithoutTheDisk: every method of
// port.Tree that names a root, called on a replay's tree for its own root, is
// answered there or refused there, and never reaches the Tree it wraps; the
// same call for another root does reach it, the control that the wrapped Tree
// sees a call. A method Tree gains is called here as it is added: one that
// names a root and is passed to the disk is red, and one that names no root is
// red until this test says whether a rev tree passes it on, as it does Open
// and Locate, which name a host folder, not a root.
// Risk: a replay that reads the working tree through a method the rev tree
// does not answer, as rule pair's ReadWithin of SoleName did.
func TestARevTreeAnswersEveryReadOfItsRootWithoutTheDisk(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"x": "x\n"})
	w.SeedRepo(root, porttest.Repo{Tags: map[string]porttest.Rev{"v1": {Commit: "c1", Files: map[string]string{"a.go": "package a\n", "d/b.go": "package d\n"}}}})
	rt, err := coreapi.RevTreeOver(t.Context(), noDisk{}, w.Ports().History, root, "v1")
	if err != nil {
		t.Fatal(err)
	}
	passed := map[string]bool{"Open": true, "Locate": true}
	rootType := reflect.TypeFor[model.Root]()
	tree := reflect.TypeFor[port.Tree]()
	named := 0
	for m := range tree.Methods() {
		if m.Type.NumIn() == 0 || m.Type.In(0) != rootType {
			if !passed[m.Name] {
				t.Errorf("port.Tree has %s, which names no root: say here whether a rev tree answers it or passes it to the disk", m.Name)
			}
			continue
		}
		named++
		for _, at := range []model.Root{root, "elsewhere"} {
			args := []reflect.Value{reflect.ValueOf(at)}
			for j := 1; j < m.Type.NumIn(); j++ {
				in := m.Type.In(j)
				switch in.Kind() {
				case reflect.String:
					args = append(args, reflect.ValueOf("a.go").Convert(in))
				case reflect.Int64:
					args = append(args, reflect.ValueOf(int64(64)).Convert(in))
				default:
					args = append(args, reflect.Zero(in))
				}
			}
			got := reachesTheDisk(rt, m.Name, args)
			switch {
			case at == root && got:
				t.Errorf("%s of the rev tree's own root was passed to the disk", m.Name)
			case at != root && !got:
				t.Errorf("%s of another root did not reach the wrapped Tree: the control sees nothing", m.Name)
			}
		}
	}
	if named < 8 {
		t.Errorf("only %d methods of port.Tree name a root, want 8 or more: the test reads nothing", named)
	}
}

// TestARevTreeReadsWithTheDisksBoundsAndRefusals: ReadWithin of SoleName of a rev
// tree's root answers the rev's bytes within its bound and refuses as the
// disk's Tree does: over the bound (no bytes), no bound, a path that leaves
// the root, a link. A file the working tree holds and the rev does not is not
// there. A root below it, a host path's place in it and its walk as an fs.FS
// are refused there; "" and "." open the root itself.
// boundary: maxBound
// Risk: a pair recorded from a file no commit holds passing check, or a
// replay's read with no bound.
func TestARevTreeReadsWithTheDisksBoundsAndRefusals(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"disk.go": "package disk\n", "a.go": "package other\n"})
	w.SeedRepo(root, porttest.Repo{Tags: map[string]porttest.Rev{"v1": {
		Commit: "c1",
		Files:  map[string]string{"a.go": "package a\n", "d/b.go": "package d\n"},
		Links:  map[string]string{"ln": "a.go"},
	}}})
	rt, err := coreapi.RevTreeOver(t.Context(), w.Ports().Tree, w.Ports().History, root, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := rt.ReadWithin(root, "a.go", 10, port.SoleName); err != nil || string(b) != "package a\n" {
		t.Errorf("a.go at its bound = %q, %v; want the rev's bytes, not the disk's", b, err)
	}
	refused := map[string]struct {
		p    string
		max  int64
		want error
	}{
		"over the bound": {"a.go", 9, pluginbundle.ErrOverBound},
		"only on disk":   {"disk.go", 64, fs.ErrNotExist},
		"outside":        {"../a.go", 64, port.ErrOutside},
		"a link":         {"ln", 64, port.ErrOutside},
		"no bound":       {"a.go", math.MaxInt64, nil},
		"a negative":     {"a.go", -1, nil},
	}
	for name, c := range refused {
		b, err := rt.ReadWithin(root, c.p, c.max, port.SoleName)
		if err == nil || b != nil || (c.want != nil && !errors.Is(err, c.want)) {
			t.Errorf("%s: %s within %d = %q, %v; want no bytes and an error matching %v", name, c.p, c.max, b, err, c.want)
		}
	}
	if _, err := rt.Read(root, "ln"); !errors.Is(err, port.ErrOutside) {
		t.Errorf("Read of a link at the rev = %v, want it refused as the disk refuses it", err)
	}
	if _, err := rt.Stat(root, "../a.go"); !errors.Is(err, port.ErrOutside) {
		t.Errorf("Stat of a path that leaves the root = %v, want port.ErrOutside", err)
	}
	for _, dir := range []string{"a.go", "a.go/x", "d/b.go/x/y"} {
		for _, scope := range []model.Scope{model.Every, model.Tracked, model.Untracked} {
			got, err := rt.List(root, dir, scope)
			if err == nil || errors.Is(err, fs.ErrNotExist) || !strings.Contains(err.Error(), "not a folder") {
				t.Errorf("List(%q, %s) = %+v, %v, want an error that says it is not a folder", dir, scope, got, err)
			}
		}
	}
	for _, dir := range []string{"", "."} {
		if got, err := rt.OpenIn(root, dir); err != nil || got != root {
			t.Errorf("OpenIn %q = %q, %v; want the root itself", dir, got, err)
		}
	}
	notAtRev := map[string]func() error{
		"OpenIn d":                 func() error { _, err := rt.OpenIn(root, "d"); return err },
		"ReadWithin of LinkedName": func() error { _, err := rt.ReadWithin(root, "a.go", 64, port.LinkedName); return err },
		"Within":                   func() error { _, err := rt.Within(root, "/repo/a.go"); return err },
		"Written":                  func() error { _, err := rt.Written(root, "/repo/a.go"); return err },
		"FS":                       func() error { _, err := rt.FS(root); return err },
	}
	for name, call := range notAtRev {
		if err := call(); !errors.Is(err, coreapi.ErrNotAtRev) {
			t.Errorf("%s of the rev tree's root = %v, want it refused there", name, err)
		}
	}
}

// TestAFolderOpenedBelowARevTreeIsReadFromTheRev: the folder's files, paths
// counted from it, and nothing of the disk; a path that leaves it, a file and
// a folder the rev does not hold are refused.
// Planted failure: a read of the folder reaches the working tree, or climbs out
// of it into the rest of the commit.
func TestAFolderOpenedBelowARevTreeIsReadFromTheRev(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"x": "x\n"})
	w.SeedRepo(root, porttest.Repo{Tags: map[string]porttest.Rev{"v1": {Commit: "c1", Files: map[string]string{"a.go": "package a\n", "own/r/b.go": "package b\n"}}}})
	rt, err := coreapi.RevFoldersOver(t.Context(), noDisk{}, w.Ports().History, root, "v1")
	if err != nil {
		t.Fatal(err)
	}
	own, err := rt.OpenIn(root, "own")
	if err != nil || own == root {
		t.Fatalf("own opens as %q, %v", own, err)
	}
	below, err := rt.OpenIn(own, "r")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := rt.Read(below, "b.go"); err != nil || string(b) != "package b\n" {
		t.Errorf("own/r/b.go = %q, %v", b, err)
	}
	if b, err := rt.ReadWithin(own, "r/b.go", 64, port.SoleName); err != nil || string(b) != "package b\n" {
		t.Errorf("r/b.go within = %q, %v", b, err)
	}
	if e, err := rt.Stat(own, "r/b.go"); err != nil || e.Path != "r/b.go" {
		t.Errorf("Stat = %+v, %v", e, err)
	}
	if got, err := rt.List(own, "r", model.Every); err != nil || len(got) != 1 || got[0].Path != "r/b.go" {
		t.Errorf("List = %+v, %v", got, err)
	}
	for _, p := range []string{"..", "../a.go", "/a.go"} {
		if b, err := rt.Read(own, p); !errors.Is(err, port.ErrOutside) || b != nil {
			t.Errorf("Read(%q) of the folder = %q, %v, want port.ErrOutside", p, b, err)
		}
	}
	if _, err := rt.OpenIn(root, "a.go"); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Errorf("a file opens as a folder: %v", err)
	}
	if _, err := rt.OpenIn(root, "gone"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder the rev does not hold: %v", err)
	}
}
