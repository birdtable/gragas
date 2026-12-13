package store_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// lock is a port.Lock for one process: Wait takes a mutex, and waiting, when
// set, hears each Wait before it blocks, so a test knows a second builder
// reached the lock.
type lock struct {
	mu      sync.Mutex
	waits   atomic.Int32
	waiting chan struct{}
}

func (l *lock) Take(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	return l.Wait(ctx, root, which)
}

func (l *lock) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	if err := ctx.Err(); err != nil {
		return model.Hold{}, err
	}
	l.waits.Add(1)
	if l.waiting != nil {
		l.waiting <- struct{}{}
	}
	l.mu.Lock()
	return model.Hold{Root: root, Which: which, Since: 1}, nil
}

func (l *lock) Release(model.Hold) error {
	l.mu.Unlock()
	return nil
}

// writer is a port.Writer whose Replace and Remove work on the disk, as the
// wiring's do: Remove takes one plain file and refuses anything else. A Copy
// calls nothing else, so the rest is left nil and would panic.
type writer struct{ port.Writer }

func (writer) Remove(root model.Root, path string) error {
	full := filepath.Join(string(root), path)
	info, err := os.Lstat(full)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		return err
	case !info.Mode().IsRegular():
		return fmt.Errorf("remove %s: not a plain file", path)
	}
	return os.Remove(full)
}

func (writer) Replace(root model.Root, path string, data []byte) error {
	full := filepath.Join(string(root), path)
	if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o600)
}

// copyOf is a Copy in a fresh folder whose Build answers "copy:" and the
// number of its calls so far, counted in builds.
func copyOf(t *testing.T, threshold int, builds *atomic.Int32) *store.Copy {
	t.Helper()
	return &store.Copy{
		Dir: t.TempDir(), Version: "v1", Threshold: threshold, Lock: &lock{}, Writer: writer{},
		Build: func(context.Context, []store.File) ([]byte, error) {
			return []byte("copy:" + string(rune('0'+builds.Add(1)))), nil
		},
	}
}

// twoRules is a rule file of two rules and a blank line, which is none.
func twoRules(second string) []store.File {
	return []store.File{{Path: "go/style.jsonl", Data: []byte("{\"id\":\"a\"}\n\n" + second + "\n")}}
}

func TestBelowTheThresholdTheFilesAreReadAndNoCopyIsBuilt(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := copyOf(t, 3, &builds)
	path, ok, err := c.Path(t.Context(), twoRules(`{"id":"b"}`))
	if err != nil || ok || path != "" {
		t.Fatalf("Path below the threshold = %q, %v, %v; want no copy", path, ok, err)
	}
	if n := builds.Load(); n != 0 {
		t.Fatalf("below the threshold %d copies were built; want none", n)
	}
	if entries, _ := os.ReadDir(c.Dir); len(entries) != 0 {
		t.Fatalf("below the threshold the cache holds %d entries; want none", len(entries))
	}
}

func TestAtTheThresholdTheCopyIsBuiltOnceAndFoundAfter(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := copyOf(t, 2, &builds)
	files := twoRules(`{"id":"b"}`)
	first, ok, err := c.Path(t.Context(), files)
	if err != nil || !ok {
		t.Fatalf("Path at the threshold = %q, %v, %v; want a copy", first, ok, err)
	}
	if got, _ := os.ReadFile(first); string(got) != "copy:1" {
		t.Fatalf("the copy holds %q; want what Build answered, %q", got, "copy:1")
	}
	if filepath.Dir(first) != filepath.Join(c.Dir, "v1") {
		t.Fatalf("the copy is at %s; want it in the version's folder %s", first, filepath.Join(c.Dir, "v1"))
	}
	again, _, err := c.Path(t.Context(), files)
	if err != nil || again != first || builds.Load() != 1 {
		t.Fatalf("a second Path = %q, %v after %d builds; want %q and one build", again, err, builds.Load(), first)
	}
}

func TestACallerPassingAnotherThresholdMovesTheLine(t *testing.T) {
	t.Parallel()
	files := twoRules(`{"id":"b"}`)
	for _, tc := range []struct {
		threshold int
		want      bool
	}{{1, true}, {2, true}, {3, false}, {10, false}} {
		var builds atomic.Int32
		_, ok, err := copyOf(t, tc.threshold, &builds).Path(t.Context(), files)
		if err != nil || ok != tc.want {
			t.Errorf("two rules at threshold %d: copy %v, %v; want %v", tc.threshold, ok, err, tc.want)
		}
	}
}

func TestAChangedRuleFileMakesTheCopyStaleAndRebuilt(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := copyOf(t, 1, &builds)
	old, _, err := c.Path(t.Context(), twoRules(`{"id":"b"}`))
	if err != nil {
		t.Fatal(err)
	}
	fresh, _, err := c.Path(t.Context(), twoRules(`{"id":"c"}`))
	if err != nil {
		t.Fatal(err)
	}
	if fresh == old || builds.Load() != 2 {
		t.Fatalf("after a rule changed: %s (was %s), %d builds; want another copy, built again", fresh, old, builds.Load())
	}
	if _, err := os.Lstat(old); !os.IsNotExist(err) {
		t.Fatalf("the stale copy %s is still there (%v); want it removed", old, err)
	}
}

func TestBuildingACopyRemovesTheOtherVersionsCopiesAndNothingElse(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := copyOf(t, 1, &builds)
	oldVersion := filepath.Join(c.Dir, "v0")
	if err := os.MkdirAll(oldVersion, 0o700); err != nil {
		t.Fatal(err)
	}
	oldCopy := filepath.Join(oldVersion, "x.duckdb")
	if err := os.WriteFile(oldCopy, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	notACopy := filepath.Join(oldVersion, "notes.txt")
	if err := os.WriteFile(notACopy, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lockFile := filepath.Join(c.Dir, "lockfile")
	if err := os.WriteFile(lockFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Path(t.Context(), twoRules(`{"id":"b"}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(oldCopy); !os.IsNotExist(err) {
		t.Fatalf("the other version's copy is still there (%v); want it removed", err)
	}
	for _, kept := range []string{lockFile, notACopy} {
		if _, err := os.Lstat(kept); err != nil {
			t.Fatalf("%s, no copy, was removed (%v); want it kept", kept, err)
		}
	}
}

func TestTwoBuildersAtOnceTakeTheLockAndBuildOnce(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := copyOf(t, 1, &builds)
	l := &lock{waiting: make(chan struct{}, 2)}
	c.Lock = l
	second := make(chan struct{})
	build := c.Build
	c.Build = func(ctx context.Context, files []store.File) ([]byte, error) {
		<-second
		return build(ctx, files)
	}
	files := twoRules(`{"id":"b"}`)
	paths := make([]string, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() { paths[i], _, errs[i] = c.Path(t.Context(), files) })
	}
	<-l.waiting
	<-l.waiting
	close(second)
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || paths[0] != paths[1] {
		t.Fatalf("two builders answered %q, %v and %q, %v; want one copy", paths[0], errs[0], paths[1], errs[1])
	}
	if l.waits.Load() != 2 || builds.Load() != 1 {
		t.Fatalf("%d waits on the lock and %d builds; want both builders at the lock and one build", l.waits.Load(), builds.Load())
	}
}

func TestAVersionThatIsNotAFolderNameIsRefused(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"", ".", "..", "../v1", ".v1", "v 1"} {
		var builds atomic.Int32
		c := copyOf(t, 1, &builds)
		c.Version = v
		if _, _, err := c.Path(t.Context(), twoRules(`{"id":"b"}`)); err == nil || builds.Load() != 0 {
			t.Errorf("version %q: %v after %d builds; want a refusal and no build", v, err, builds.Load())
		}
	}
}
