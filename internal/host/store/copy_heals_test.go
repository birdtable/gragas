package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// besides is the name of the digest kept beside a copy, spelled out here: a
// copy an earlier gragas kept is found by it.
const besides = ".sha256"

// hooked is the lock and the writer with a step of the test's own before each
// call goes through, so a test puts another process's act between two steps
// of a Load and no order is left to the machine.
type hooked struct {
	port.Lock
	port.Writer
	waited    func() error       // before a Wait
	released  func()             // after a Release
	replacing func(string) error // before a copy or its digest is put in the cache
}

func (h hooked) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if h.waited != nil {
		if err := h.waited(); err != nil {
			return model.Hold{}, err
		}
	}
	return h.Lock.Wait(ctx, root, which)
}

func (h hooked) Release(hold model.Hold) error {
	err := h.Lock.Release(hold)
	if h.released != nil {
		h.released()
	}
	return err
}

func (h hooked) ReplaceFrom(root model.Root, path string, src io.Reader) error {
	if h.replacing != nil {
		if err := h.replacing(path); err != nil {
			return err
		}
	}
	return h.Writer.ReplaceFrom(root, path, src)
}

func (h hooked) Replace(root model.Root, path string, data []byte) error {
	if h.replacing != nil {
		if err := h.replacing(path); err != nil {
			return err
		}
	}
	return h.Writer.Replace(root, path, data)
}

// hook puts h around c's own lock and writer.
func hook(c *Cache, h hooked) {
	h.Lock, h.Writer = c.Lock, c.Writer
	c.Lock, c.Writer = h, h
}

// parentsOf are the parents rb holds, in order.
func parentsOf(t *testing.T, rb port.Rulebook) [][]any {
	t.Helper()
	got, err := rb.Select(t.Context(), "SELECT parent_id FROM parents ORDER BY parent_id")
	if err != nil {
		t.Fatalf("a Select of the loaded store: %v", err)
	}
	return got.Rows
}

// TestACopyThatIsGoneDamagedOrDoesNotOpenIsReplacedAndFailsNoLoad: each fault
// of a copy ends in the files' rows and one more build, and the Load after it
// reads the new copy. Risk: one damaged file in the cache fails every command
// until a person finds and removes it, or answers rows the files don't hold.
func TestACopyThatIsGoneDamagedOrDoesNotOpenIsReplacedAndFailsNoLoad(t *testing.T) {
	t.Parallel()
	garbage := []byte("not a database")
	write := func(path string, data []byte) error { return os.WriteFile(path, data, 0o600) }
	for name, harm := range map[string]func(path string, whole []byte) error{
		"empty":     func(path string, _ []byte) error { return write(path, nil) },
		"garbage":   func(path string, _ []byte) error { return write(path, garbage) },
		"cut short": func(path string, whole []byte) error { return write(path, whole[:len(whole)/2]) },
		"one byte changed": func(path string, whole []byte) error {
			whole[len(whole)-1] ^= 1
			return write(path, whole)
		},
		"gone, its digest left": func(path string, _ []byte) error { return os.Remove(path) },
		"its digest gone":       func(path string, _ []byte) error { return os.Remove(path + besides) },
		"its digest empty":      func(path string, _ []byte) error { return write(path+besides, nil) },
		"no database, and its digest right": func(path string, _ []byte) error {
			return errors.Join(write(path, garbage), write(path+besides, []byte(digest.Hex(garbage)+"\n")))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var builds atomic.Int32
			c := cacheOf(t, 1, &builds)
			loadWith(t, c, "p2")
			kept := copies(t, c)
			if len(kept) != 1 {
				t.Fatalf("copies %v; want one to harm", kept)
			}
			whole, err := os.ReadFile(kept[0])
			if err != nil {
				t.Fatal(err)
			}
			if err := harm(kept[0], whole); err != nil {
				t.Fatal(err)
			}
			want := [][]any{{"p1"}, {"p2"}}
			if got := parentsOf(t, loadWith(t, c, "p2")); !reflect.DeepEqual(got, want) || builds.Load() != 2 {
				t.Fatalf("over the harmed copy: rows %v after %d builds; want %v and the copy built again", got, builds.Load(), want)
			}
			if got := parentsOf(t, loadWith(t, c, "p2")); !reflect.DeepEqual(got, want) || builds.Load() != 2 {
				t.Fatalf("the Load after: rows %v after %d builds; want %v from the new copy", got, builds.Load(), want)
			}
		})
	}
}

// TestALinkAtACopysNameIsNeverRead: the copy's name, or its digest's, is a link
// to another rulebook's, whole and in the same folder, so no root refuses it.
// The Load answers from its files, Report is told that no copy is kept, and the link stays: a Writer
// replaces only a plain file. Risk: a link in the cache answers the rows of a
// rulebook nobody asked for.
func TestALinkAtACopysNameIsNeverRead(t *testing.T) {
	t.Parallel()
	for name, linked := range map[string]string{"the copy": "", "the digest": besides} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var builds atomic.Int32
			c := cacheOf(t, 1, &builds)
			loadWith(t, c, "p2")
			own := copies(t, c)[0]
			loadWith(t, c, "p3")
			other := slices.DeleteFunc(copies(t, c), func(path string) bool { return path == own })[0]
			for _, end := range []string{"", besides} {
				if err := os.Remove(own + end); err != nil {
					t.Fatal(err)
				}
				if end == linked {
					testenv.Link(t, filepath.Base(other+end), own+end)
					continue
				}
				data, err := os.ReadFile(other + end)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(own+end, data, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var told []string
			c.Report = func(msg string) { told = append(told, msg) }
			if got, want := parentsOf(t, loadWith(t, c, "p2")), [][]any{{"p1"}, {"p2"}}; !reflect.DeepEqual(got, want) {
				t.Errorf("rows %v; want the files' %v", got, want)
			}
			if len(told) != 1 || !strings.Contains(told[0], "no speed copy is kept") {
				t.Errorf("Report was told %q; want that no copy is kept", told)
			}
			if got, want := parentsOf(t, loadWith(t, c, "p3")), [][]any{{"p1"}, {"p3"}}; !reflect.DeepEqual(got, want) || len(told) != 1 {
				t.Errorf("the other rulebook's copy: rows %v, Report %q; want %v and nothing more told", got, told, want)
			}
		})
	}
}

// TestACopySweptBeforeItIsReadFailsNoLoad: another process builds the copy
// while this one waits for the lock, and a third sweeps it before this one
// reads it. The Load answers from the files. Risk: a command fails because
// two others ran beside it.
func TestACopySweptBeforeItIsReadFailsNoLoad(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	plain := *c
	swept := 0
	hook(c, hooked{
		waited: func() error { loadWith(t, &plain, "p2"); return nil },
		released: func() {
			for _, path := range copies(t, c) {
				if err := os.Remove(path); err != nil {
					t.Error(err)
				}
				swept++
			}
		},
	})
	if got, want := parentsOf(t, loadWith(t, c, "p2")), [][]any{{"p1"}, {"p2"}}; !reflect.DeepEqual(got, want) || swept != 1 {
		t.Fatalf("rows %v after %d copies were swept; want %v after one", got, swept, want)
	}
	if n := builds.Load(); n != 1 {
		t.Fatalf("%d builds; want the other process's one", n)
	}
}

// TestASweepBetweenACopysLookupAndItsOpenFailsNoLoad: this Load has found its
// copy, and before it opens it the loads of other rulebooks fill the cache and
// their sweep removes it. The Load answers its own rows and builds the copy
// again. Risk: a query fails because others filled the cache beside it.
func TestASweepBetweenACopysLookupAndItsOpenFailsNoLoad(t *testing.T) {
	t.Parallel()
	var builds, others atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	own := copies(t, c)[0]
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(own, old, old); err != nil {
		t.Fatal(err)
	}
	beside := *c
	beside.Writer = writer{root: c.Dir, builds: &others}
	var told []string
	c.Report = func(msg string) { told = append(told, msg) }
	swept := false
	c.reading = func(string) {
		if swept {
			return
		}
		for i := range keptCopies {
			loadWith(t, &beside, fmt.Sprintf("q%d", i))
		}
		_, err := os.Lstat(own)
		swept = errors.Is(err, fs.ErrNotExist)
	}
	if got, want := parentsOf(t, loadWith(t, c, "p2")), [][]any{{"p1"}, {"p2"}}; !swept || !reflect.DeepEqual(got, want) {
		t.Fatalf("rows %v, the copy swept %t; want %v over a swept copy", got, swept, want)
	}
	if n := builds.Load(); n != 2 || len(told) != 1 {
		t.Errorf("%d builds and Report was told %q; want the copy built again and said once", n, told)
	}
}

// TestAReadyCopyIsReadWithoutTheLock: neither a Load that finds its copy nor
// one that waited for another's build holds the lock while it reads. Risk:
// commands on one rulebook wait for each other.
func TestAReadyCopyIsReadWithoutTheLock(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	plain, l := *c, c.Lock.(*lock)
	read := 0
	hook(c, hooked{waited: func() error { loadWith(t, &plain, "p2"); return nil }})
	c.reading = func(string) {
		read++
		if !l.mu.TryLock() {
			t.Error("the copy is read with the lock held; want it let go")
			return
		}
		l.mu.Unlock()
	}
	loadWith(t, c, "p2")
	waits := l.waits.Load()
	loadWith(t, c, "p2")
	if n := l.waits.Load(); n != waits || read != 2 || builds.Load() != 1 {
		t.Fatalf("%d waits (were %d), %d reads, %d builds; want no wait for a ready copy, both Loads reading the one build", n, waits, read, builds.Load())
	}
}

// TestACacheThatCannotBeWrittenFailsNoLoad: with the lock refused, or the copy
// or its digest not put in place, the Load answers from the files and Report
// is told.
func TestACacheThatCannotBeWrittenFailsNoLoad(t *testing.T) {
	t.Parallel()
	refused := errors.New("no room")
	for name, h := range map[string]hooked{
		"the lock": {waited: func() error { return refused }},
		"the copy": {replacing: func(string) error { return refused }},
		"the digest": {replacing: func(path string) error {
			if strings.HasSuffix(path, besides) {
				return refused
			}
			return nil
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var builds atomic.Int32
			c := cacheOf(t, 1, &builds)
			var told []string
			c.Report = func(msg string) { told = append(told, msg) }
			hook(c, h)
			if got, want := parentsOf(t, loadWith(t, c, "p2")), [][]any{{"p1"}, {"p2"}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("rows %v; want %v from the files", got, want)
			}
			if len(told) != 1 || !strings.Contains(told[0], refused.Error()) {
				t.Fatalf("Report was told %q; want the one fault", told)
			}
		})
	}
}

// TestACancelledContextAndARefusedRulebookStayErrors: only the copy's own
// faults fall back to the files.
func TestACancelledContextAndARefusedRulebookStayErrors(t *testing.T) {
	t.Parallel()
	t.Run("cancelled while the copy is read", func(t *testing.T) {
		t.Parallel()
		var builds atomic.Int32
		c := cacheOf(t, 1, &builds)
		loadWith(t, c, "p2")
		var streamed folders
		c.Report = func(msg string) { t.Errorf("Report was told %q; want nothing, since the copy is whole", msg) }
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		c.reading = func(dir string) { streamed.add(dir); cancel() }
		rb, err := WithCache(fileOf(), c).Load(ctx, testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
		if rb != nil {
			t.Cleanup(func() { _ = rb.Close() })
		}
		if !errors.Is(err, context.Canceled) || builds.Load() != 1 {
			t.Errorf("Load = %v, %v after %d builds; want context.Canceled and no build", rb, err, builds.Load())
		}
		if n := len(streamed.all()); n != 1 {
			t.Fatalf("%d private folders were made; want the one whose read was cancelled", n)
		}
		for _, dir := range streamed.all() {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("the private folder %s stats %v; want it removed", dir, err)
			}
		}
	})
	t.Run("cancelled while waiting for the lock", func(t *testing.T) {
		t.Parallel()
		var builds atomic.Int32
		c := cacheOf(t, 1, &builds)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		hook(c, hooked{waited: func() error { cancel(); return nil }})
		if rb, err := WithCache(fileOf(), c).Load(ctx, testTables(), nil, nil, threeRows("p2")); !errors.Is(err, context.Canceled) || builds.Load() != 0 {
			t.Errorf("Load = %v, %v after %d builds; want context.Canceled and no build", rb, err, builds.Load())
		}
	})
	t.Run("a rulebook that breaks a check", func(t *testing.T) {
		t.Parallel()
		var builds atomic.Int32
		c := cacheOf(t, 1, &builds)
		always := []port.TableCheck{{Name: "always", Query: "SELECT 1"}}
		for range 2 {
			if rb, err := WithCache(fileOf(), c).Load(t.Context(), testTables(), always, nil, threeRows("p2")); !errors.Is(err, port.ErrRulebookRefused) {
				t.Fatalf("Load = %v, %v; want port.ErrRulebookRefused", rb, err)
			}
		}
		if n := len(copies(t, c)); n != 0 || builds.Load() != 0 {
			t.Fatalf("%d copies after %d builds of a refused rulebook; want none", n, builds.Load())
		}
	})
}

// TestTwoRulebooksKeepACopyEach: Loads of two rulebooks in turn build one copy
// each. Risk: every command on one removes the other's, and both load their
// files each time.
func TestTwoRulebooksKeepACopyEach(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	for range 2 {
		for _, second := range []string{"p2", "p3"} {
			if got, want := parentsOf(t, loadWith(t, c, second)), [][]any{{"p1"}, {second}}; !reflect.DeepEqual(got, want) {
				t.Fatalf("rows %v; want %v", got, want)
			}
		}
	}
	if n := len(copies(t, c)); n != 2 || builds.Load() != 2 {
		t.Fatalf("%d copies after %d builds; want one for each rulebook, built once", n, builds.Load())
	}
}
