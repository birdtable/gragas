package coreapi_test

import (
	"context"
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

// noDisk is a Tree with no disk behind it: every call of it panics, so a rev
// tree's call that reaches the Tree it wraps is seen.
type noDisk struct{ port.Tree }

// reachesTheDisk calls the method name of tree with args, and answers whether
// it reached noDisk.
func reachesTheDisk(tree port.Tree, name string, args []reflect.Value) (reached bool) {
	defer func() {
		if recover() != nil {
			reached = true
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
	for _, dir := range []string{"", "."} {
		if got, err := rt.OpenIn(root, dir); err != nil || got != root {
			t.Errorf("OpenIn %q = %q, %v; want the root itself", dir, got, err)
		}
	}
	notAtRev := map[string]func() error{
		"OpenIn d": func() error { _, err := rt.OpenIn(root, "d"); return err },
		"Within":   func() error { _, err := rt.Within(root, "/repo/a.go"); return err },
		"Written":  func() error { _, err := rt.Written(root, "/repo/a.go"); return err },
		"FS":       func() error { _, err := rt.FS(root); return err },
	}
	for name, call := range notAtRev {
		if err := call(); !errors.Is(err, coreapi.ErrNotAtRev) {
			t.Errorf("%s of the rev tree's root = %v, want it refused there", name, err)
		}
	}
}

// TestAReplayReadsItsInputAtTheRevAndNeverFromTheWorkingTree: a replayed
// command that reads a file by ReadWithin of SoleName, as rule pair reads its
// examples, reads the commit's file when the working tree has none, and is
// refused when only the working tree has it.
// Risk: a commit that records pairs and removes their sources refused though
// history holds every byte, and a pair recorded from an untracked file passing.
func TestAReplayReadsItsInputAtTheRevAndNeverFromTheWorkingTree(t *testing.T) {
	t.Parallel()
	const src = "pairs-src/go.logging.1/1/good.go"
	reading := func(root model.Root, promote func(context.Context, port.Ports) (*coreapi.Change, *model.Refusal, error)) func(context.Context, port.Ports, string) (*coreapi.Change, *model.Refusal, error) {
		return func(ctx context.Context, p port.Ports, _ string) (*coreapi.Change, *model.Refusal, error) {
			if _, err := p.Tree.ReadWithin(root, src, 1<<10, port.SoleName); err != nil {
				return nil, nil, err
			}
			return promote(ctx, p)
		}
	}
	t.Run("at the rev only", func(t *testing.T) {
		t.Parallel()
		w, root, promote := promoteStagedWith(t, testWho, map[string]string{src: "package good\n"})
		if _, err := w.Ports().Tree.Stat(root, src); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("the working tree holds %s (%v), want it only at the rev", src, err)
		}
		_, ref, err := coreapi.GuardStaged(t.Context(), w.Ports(), coreapi.StagedAsk{Root: root, Replay: reading(root, promote), Run: "guard-1", Engine: "v0.0.0-test"})
		if err != nil || ref != nil {
			t.Fatalf("a replay whose input the commit holds: ref = %v, err = %v; want it allowed", ref, err)
		}
	})
	t.Run("on disk only", func(t *testing.T) {
		t.Parallel()
		w, root, promote := promoteStaged(t)
		if err := w.Ports().Writer.Replace(root, src, []byte("package good\n")); err != nil {
			t.Fatal(err)
		}
		_, ref, err := coreapi.GuardStaged(t.Context(), w.Ports(), coreapi.StagedAsk{Root: root, Replay: reading(root, promote), Run: "guard-1", Engine: "v0.0.0-test"})
		if err != nil {
			t.Fatal(err)
		}
		if ref == nil || !strings.Contains(ref.Observed(), src) {
			t.Fatalf("a replay whose input only the working tree holds: ref = %v; want it refused naming %s", ref, src)
		}
	})
}
