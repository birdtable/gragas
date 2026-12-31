package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-sql/ddl"
	testenv "github.com/birdtable/go-testkit"

	configtest "github.com/birdtable/gragas/internal/config/testing"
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

// writer is a port.Writer whose ReplaceFrom, Replace and Remove work on the disk, as
// the wiring's do: ReplaceFrom streams src into the file, and Remove takes one
// plain file and refuses anything else. It counts each copy it puts in place,
// and replacing, when set, hears each ReplaceFrom and holds it until release
// closes. Replace writes a copy's digest. A Cache calls nothing else, so the
// rest is left nil and would panic.
type writer struct {
	port.Writer
	root      model.Root // the one root its Tree opened
	builds    *atomic.Int32
	replacing chan struct{}
	release   chan struct{}
}

// folders are the private folders a copy was streamed to (Cache.reading).
type folders struct {
	mu   sync.Mutex
	dirs []string
}

func (f *folders) add(dir string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dirs = append(f.dirs, dir)
}

func (f *folders) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.dirs...)
}

// ReplaceFrom counts, and holds when asked, a copy put in the cache. As the
// disk's Writer does, it replaces a plain file alone, in the root it opened.
func (w writer) ReplaceFrom(root model.Root, path string, src io.Reader) (err error) {
	if w.replacing != nil {
		w.replacing <- struct{}{}
		<-w.release
	}
	w.builds.Add(1)
	full, err := w.placeOf(root, path)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	_, err = io.Copy(f, src)
	return err
}

// placeOf is where a file is written, its folder made, or the refusal of a
// root w did not open, of a link where the folder is, and of a name that
// something other than a plain file has.
func (w writer) placeOf(root model.Root, path string) (string, error) {
	if root != w.root {
		return "", fmt.Errorf("root %q was not opened, only %q was", root, w.root)
	}
	full := filepath.Join(string(root), path)
	if info, err := os.Lstat(filepath.Dir(full)); err == nil && !info.IsDir() {
		return "", fmt.Errorf("replace %s: its folder is a link or a file", path)
	}
	if info, err := os.Lstat(full); err == nil && !info.Mode().IsRegular() {
		return "", fmt.Errorf("replace %s: not a plain file", path)
	}
	return full, os.MkdirAll(filepath.Dir(full), 0o700)
}

// Replace writes the digest of a copy, which is no copy and isn't counted.
func (w writer) Replace(root model.Root, path string, data []byte) error {
	full, err := w.placeOf(root, path)
	if err != nil {
		return err
	}
	return os.WriteFile(full, data, 0o600)
}

func (w writer) Remove(root model.Root, path string) error {
	if root != w.root {
		return fmt.Errorf("root %q was not opened, only %q was", root, w.root)
	}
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

// cacheOf is a Cache in a fresh folder whose copies are counted in builds.
func cacheOf(t *testing.T, threshold int, builds *atomic.Int32) *Cache {
	t.Helper()
	configtest.NoOpenFiles(t)
	dir := model.Root(testenv.TempDir(t))
	return &Cache{Dir: dir, Version: "v1", Threshold: func(context.Context, []model.StoreFile) int { return threshold }, Lock: &lock{}, Writer: writer{root: dir, builds: builds}}
}

// threeRows are the files of three rows; second is the second parent.
func threeRows(second string) []model.StoreFile {
	return []model.StoreFile{
		file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+`{"parent_id":"`+second+`"}`+"\n"),
		file("children.jsonl", `{"child_id":"c1","parent_id":"p1","kind":"a"}`+"\n"),
	}
}

// loadWith loads threeRows(second) through c, closed when the test ends.
func loadWith(t *testing.T, c *Cache, second string) port.Rulebook {
	t.Helper()
	rb, err := WithCache(fileOf(), c).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows(second))
	if err != nil {
		t.Fatalf("Load through the cache: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	return rb
}

// copies are the copies in c's version folder.
func copies(t *testing.T, c *Cache) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(string(c.Dir), c.Version, "*"+suffix))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestBelowTheThresholdTheFilesAreLoadedAndNoCopyIsBuilt(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 4, &builds)
	rb := loadWith(t, c, "p2")
	if n := countOf(t, rb, "parents"); n != 2 {
		t.Fatalf("below the threshold the store holds %d parents; want the 2 of the files", n)
	}
	if n := builds.Load(); n != 0 {
		t.Fatalf("below the threshold %d copies were built; want none", n)
	}
	if entries, _ := os.ReadDir(string(c.Dir)); len(entries) != 0 {
		t.Fatalf("below the threshold the cache holds %d entries; want none", len(entries))
	}
}

func TestAtTheThresholdTheCopyIsBuiltOnceAndFoundAfter(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 3, &builds)
	first := loadWith(t, c, "p2")
	if n := countOf(t, first, "parents"); n != 2 {
		t.Fatalf("the copy holds %d parents; want the 2 of the files", n)
	}
	built := copies(t, c)
	if len(built) != 1 || builds.Load() != 1 {
		t.Fatalf("at the threshold: copies %v after %d builds; want one copy in the version's folder", built, builds.Load())
	}
	loadWith(t, c, "p2")
	if again := copies(t, c); !reflect.DeepEqual(again, built) || builds.Load() != 1 {
		t.Fatalf("a second Load: copies %v after %d builds; want %v and one build", again, builds.Load(), built)
	}
}

func TestACallerPassingAnotherThresholdMovesTheLine(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		threshold int
		want      bool
	}{{1, true}, {3, true}, {4, false}, {10, false}} {
		var builds atomic.Int32
		loadWith(t, cacheOf(t, tc.threshold, &builds), "p2")
		if got := builds.Load() == 1; got != tc.want {
			t.Errorf("three rows at threshold %d: copy %v; want %v", tc.threshold, got, tc.want)
		}
	}
}

func TestAChangedFileNamesAnotherCopy(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	old := copies(t, c)
	rb := loadWith(t, c, "p3")
	fresh := copies(t, c)
	if len(old) != 1 || len(fresh) != 2 || builds.Load() != 2 {
		t.Fatalf("after a file changed: copies %v (were %v), %d builds; want another copy beside the first", fresh, old, builds.Load())
	}
	got, err := rb.Select(t.Context(), "SELECT parent_id FROM parents ORDER BY parent_id")
	if err != nil || !reflect.DeepEqual(got.Rows, [][]any{{"p1"}, {"p3"}}) {
		t.Fatalf("the other copy answers %v, %v; want the changed file's rows p1 and p3", got.Rows, err)
	}
}

// TestEveryInputNamesItsOwnCopy: a change to the program, the tables, a
// statement that fills one, a check, a definition or the file of a table may write another
// database, so it names another copy. Risk: a stale copy served for a load it was not built from.
func TestEveryInputNamesItsOwnCopy(t *testing.T) {
	t.Parallel()
	tables, checks, files := testTables(), []port.TableCheck{onePlaceless()}, threeRows("p2")
	defs := []port.Definition{{Name: "kinds", Query: "SELECT kind FROM children"}}
	key := func(program string, tb []ddl.Table, fill []string, ch []port.TableCheck, df []port.Definition, tf map[string]string, f []model.StoreFile) string {
		t.Helper()
		stmts, err := ddl.Render(ddl.DuckDB, tb)
		if err != nil {
			t.Fatal(err)
		}
		return written{program, stmts, fill, ch, df, tf, f}.key()
	}
	base := key("a", tables, []string{tally}, checks, defs, fileOf(), files)
	otherTables := testTables()
	otherTables[0].Columns[0].Check = "parent_id <> 'x'"
	otherFiles := map[string]string{"parents": "children.jsonl", "children": "parents.jsonl"}
	for name, k := range map[string]string{
		"the program":            key("b", tables, []string{tally}, checks, defs, fileOf(), files),
		"the tables":             key("a", otherTables, []string{tally}, checks, defs, fileOf(), files),
		"a statement that fills": key("a", tables, []string{"INSERT INTO tally VALUES ('p1', 1)"}, checks, defs, fileOf(), files),
		"nothing that fills":     key("a", tables, nil, checks, defs, fileOf(), files),
		"a check":                key("a", tables, []string{tally}, []port.TableCheck{{Name: onePlaceless().Name, Query: "SELECT 1 WHERE false"}}, defs, fileOf(), files),
		"no check":               key("a", tables, []string{tally}, nil, defs, fileOf(), files),
		"a definition":           key("a", tables, []string{tally}, checks, []port.Definition{{Name: "kinds", Query: "SELECT place FROM children"}}, fileOf(), files),
		"the file of a table":    key("a", tables, []string{tally}, checks, defs, otherFiles, files),
		"a file's bytes":         key("a", tables, []string{tally}, checks, defs, fileOf(), threeRows("p3")),
		"bytes moved by a name":  key("a", tables, []string{tally}, checks, defs, fileOf(), []model.StoreFile{file("parents.jsonl", ""), file("children.jsonl", string(bytes.Join([][]byte{files[0].Data, files[1].Data}, nil)))}),
	} {
		if k == base {
			t.Errorf("a change to %s keeps the key %s; want another", name, k)
		}
	}
	if again := key("a", tables, []string{tally}, checks, defs, fileOf(), []model.StoreFile{files[1], files[0]}); again != base {
		t.Errorf("the same files in another order: key %s; want %s", again, base)
	}
}

// TestTheProgramsVersionsAreInEachCopysName: the versions the key is made over
// name gragas and the modules that write and read a copy. Risk: an upgrade of
// one of them reads a copy the old one wrote.
func TestTheProgramsVersionsAreInEachCopysName(t *testing.T) {
	t.Parallel()
	got := versions()
	for _, module := range []string{"github.com/birdtable/gragas\t", "github.com/birdtable/go-sql\tv", "github.com/duckdb/duckdb-go/v2\tv", "go.duckdb.org/libduckdb/"} {
		if !strings.Contains(got, module) {
			t.Errorf("the versions name no %q:\n%s", module, got)
		}
	}
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	stmts, err := ddl.Render(ddl.DuckDB, testTables())
	if err != nil {
		t.Fatal(err)
	}
	want := written{got, stmts, nil, []port.TableCheck{onePlaceless()}, nil, fileOf(), threeRows("p2")}.key() + suffix
	if built := copies(t, c); len(built) != 1 || filepath.Base(built[0]) != want {
		t.Fatalf("copies %v; want one named %s, the key over the versions", built, want)
	}
}

// TestASweepLeavesTheNewestCopiesAndNothingButCopiesGo plants more copies than
// a sweep leaves, each a minute older than the last, over two versions'
// folders, and files that are no copy.
func TestASweepLeavesTheNewestCopiesAndNothingButCopiesGo(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	later := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	var planted []string
	for i := range keptCopies + 2 {
		path := filepath.Join(string(c.Dir), []string{c.Version, "v0"}[i%2], fmt.Sprintf("%02d%s", i, suffix))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{path, path + sumSuffix} {
			if err := os.WriteFile(f, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// Newer than the copy this Load builds, which stays all the same.
		if err := os.Chtimes(path, later, later.Add(-time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
		planted = append(planted, path)
	}
	others := []string{filepath.Join(string(c.Dir), "v0", "notes.txt"), filepath.Join(string(c.Dir), "lockfile")}
	for _, f := range others {
		if err := os.WriteFile(f, []byte("no copy"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	loadWith(t, c, "p2")
	for i, path := range planted {
		for _, f := range []string{path, path + sumSuffix} {
			_, err := os.Lstat(f)
			if there := err == nil; there != (i < keptCopies-1) {
				t.Errorf("%s, number %d from the newest: there %v; want the newest %d and the one built", f, i, there, keptCopies-1)
			}
		}
	}
	for _, f := range others {
		if _, err := os.Lstat(f); err != nil {
			t.Errorf("%s, no copy, was removed (%v); want it kept", f, err)
		}
	}
	loadWith(t, c, "p2")
	if n := builds.Load(); n != 1 {
		t.Fatalf("%d builds; want the copy built last kept and read", n)
	}
}

func TestTwoBuildersAtOnceTakeTheLockAndBuildOnce(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	l := &lock{waiting: make(chan struct{}, 2)}
	w := writer{root: c.Dir, builds: &builds, replacing: make(chan struct{}, 2), release: make(chan struct{})}
	c.Lock, c.Writer = l, w
	s := WithCache(fileOf(), c)
	rbs := make([]port.Rulebook, 2)
	errs := make([]error, 2)
	returned := make(chan struct{}, 2)
	var wg sync.WaitGroup
	for i := range 2 {
		wg.Go(func() {
			rbs[i], errs[i] = s.Load(t.Context(), testTables(), nil, nil, threeRows("p2"))
			returned <- struct{}{}
		})
	}
	// One builder puts its copy in place while the other reaches the lock.
	// With no lock both replace at once, and a builder that fails returns,
	// either of which ends the wait too, so the test is red, not hung.
	replacing, waits, done := 0, 0, 0
	for (replacing != 1 || waits != 2) && replacing+done < 2 {
		select {
		case <-w.replacing:
			replacing++
		case <-l.waiting:
			waits++
		case <-returned:
			done++
		}
	}
	close(w.release)
	wg.Wait()
	for i, rb := range rbs {
		if errs[i] != nil {
			t.Fatalf("builder %d: %v", i, errs[i])
		}
		t.Cleanup(func() { _ = rb.Close() })
	}
	if l.waits.Load() != 2 || builds.Load() != 1 || len(copies(t, c)) != 1 {
		t.Fatalf("%d waits on the lock, %d builds, copies %v; want both builders at the lock and one build", l.waits.Load(), builds.Load(), copies(t, c))
	}
}

func TestAVersionThatIsNotAFolderNameIsRefused(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"", ".", "..", "../v1", ".v1", "v 1"} {
		var builds atomic.Int32
		c := cacheOf(t, 1, &builds)
		c.Version = v
		if rb, err := WithCache(fileOf(), c).Load(t.Context(), testTables(), nil, nil, threeRows("p2")); err == nil || builds.Load() != 0 {
			if rb != nil {
				_ = rb.Close()
			}
			t.Errorf("version %q: %v after %d builds; want a refusal and no build", v, err, builds.Load())
		}
	}
}

// TestACloseLeavesTheCopy: the copy is the cache's, opened for reading alone,
// so a Close of the store that read it leaves it, byte for byte, for the
// next Load. Risk: a Close that removes the folder it read from, which for a
// copy is the cache's version folder.
func TestACloseLeavesTheCopy(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	rb := loadWith(t, c, "p2")
	built := copies(t, c)
	if len(built) != 1 {
		t.Fatalf("copies %v; want one", built)
	}
	before, err := os.ReadFile(built[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := rb.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	after, err := os.ReadFile(built[0])
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("after Close the copy reads %d bytes, %v; want the %d it held", len(after), err, len(before))
	}
	if _, err := rb.Select(t.Context(), "SELECT 1"); err == nil {
		t.Fatal("a Select after Close answered; want the store closed")
	}
}

func TestTwoLoadsOfOneCopyAtOnceBothQueryAndCloseRemovesOnlyItsOwnFolder(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loaded := make([]port.Rulebook, 2)
	var wg sync.WaitGroup
	for i := range loaded {
		wg.Go(func() {
			rb, err := WithCache(fileOf(), c).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
			if err != nil {
				t.Errorf("Load %d of the one copy: %v", i, err)
				return
			}
			t.Cleanup(func() { _ = rb.Close() })
			loaded[i] = rb
		})
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	if built := copies(t, c); len(built) != 1 || builds.Load() != 1 {
		t.Fatalf("copies %v after %d builds; want the one copy both Loads read", built, builds.Load())
	}
	for i, rb := range loaded {
		if n := countOf(t, rb, "parents"); n != 2 {
			t.Fatalf("Load %d holds %d parents with both open; want the 2 of the files", i, n)
		}
	}
	first, second := loaded[0].(*rulebook).dir, loaded[1].(*rulebook).dir
	if first == "" || first == second {
		t.Fatalf("the two Loads' folders are %q and %q; want one private folder each", first, second)
	}
	if err := loaded[0].Close(); err != nil {
		t.Fatalf("Close of the first: %v", err)
	}
	if _, err := os.Stat(first); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("after its Close the first folder stats %v; want it removed", err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("after the first Close the second folder stats %v; want it kept", err)
	}
	if built := copies(t, c); len(built) != 1 {
		t.Fatalf("after the first Close the cache holds copies %v; want its one copy kept", built)
	}
	if n := countOf(t, loaded[1], "parents"); n != 2 {
		t.Fatalf("after the first Close the second holds %d parents; want 2", n)
	}
}

func TestACancelledLoadOfTheCopyStreamsNothingAndLeavesNoFolderBehind(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	built := copies(t, c)
	if len(built) != 1 {
		t.Fatalf("copies %v; want the one copy to open", built)
	}
	var streamed folders
	c.reading = streamed.add
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, rb, err := c.open(ctx, filepath.Dir(built[0]), filepath.Base(built[0]), limits())
	if rb != nil {
		t.Cleanup(func() { _ = rb.Close() })
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("open with a cancelled context = %v, %v; want context.Canceled", rb, err)
	}
	for _, dir := range streamed.all() {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the private folder %s stats %v after the cancelled open; want it removed", dir, err)
		}
	}
	if dirs := streamed.all(); len(dirs) != 0 {
		t.Errorf("a private copy was streamed into %v after the context was cancelled; want none", dirs)
	}
}

func TestAQueryOnTheCopyAndOnTheFilesReturnsEqualRows(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	files := threeRows("p2")
	defs := []port.Definition{{Name: "kinds", Query: "SELECT parent_id, kind FROM children"}}
	direct, err := New(fileOf(), nil).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, defs, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = direct.Close() })
	c := cacheOf(t, 1, &builds)
	copied, err := WithCache(fileOf(), c).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, defs, files)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = copied.Close() })
	if builds.Load() != 1 {
		t.Fatalf("%d copies built; want the copy read", builds.Load())
	}
	seen := 0
	for _, q := range []string{
		"SELECT parent_id FROM parents ORDER BY parent_id",
		"SELECT child_id, parent_id, kind, place FROM children ORDER BY child_id",
		"SELECT * FROM kinds ORDER BY parent_id",
	} {
		want, err := direct.Select(t.Context(), q)
		if err != nil {
			t.Fatal(err)
		}
		got, err := copied.Select(t.Context(), q)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("Select(%q): the copy answers %v, %v; the files %v; want equal rows", q, got, err, want)
		}
		seen += len(want.Rows)
	}
	if seen == 0 {
		t.Fatal("no query answered a row, so equal rows prove nothing")
	}
}

// TestAFolderOrALinkNamedLikeACopyIsPassedOverAndFailsNoLoad plants, in this
// version's folder and another's, a folder and a link named like a copy:
// the sweep passes both over, the Load at the threshold opens its copy, and
// the folder, the link and the link's target stay.
func TestAFolderOrALinkNamedLikeACopyIsPassedOverAndFailsNoLoad(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	target := filepath.Join(testenv.TempDir(t), "target.duckdb")
	if err := os.WriteFile(target, []byte("not the cache's"), 0o600); err != nil {
		t.Fatal(err)
	}
	var planted []string
	for _, version := range []string{c.Version, "v0"} {
		folder := filepath.Join(string(c.Dir), version, "folder"+suffix)
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(string(c.Dir), version, "link"+suffix)
		testenv.Link(t, target, link)
		planted = append(planted, folder, link)
	}
	loadWith(t, c, "p2")
	if n := builds.Load(); n != 1 {
		t.Fatalf("%d builds; want the one copy built", n)
	}
	for _, kept := range append(planted, target) {
		if _, err := os.Lstat(kept); err != nil {
			t.Errorf("%s, no copy, was removed (%v); want it kept", kept, err)
		}
	}
}

// refusing is the writer whose Remove refuses every copy, as a system does a
// file another process holds open.
type refusing struct{ writer }

func (refusing) Remove(_ model.Root, path string) error {
	return fmt.Errorf("remove %s: held open", path)
}

// TestASweepThatCannotRemoveAStaleCopyFailsNoLoad: once the copy is in place,
// an old copy the sweep cannot remove stays, and the Load answers.
func TestASweepThatCannotRemoveAStaleCopyFailsNoLoad(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	c.Writer = refusing{writer{root: c.Dir, builds: &builds}}
	var told []string
	c.Report = func(msg string) { told = append(told, msg) }
	stale := filepath.Join(string(c.Dir), "v0", "x"+suffix)
	if err := os.MkdirAll(filepath.Dir(stale), 0o700); err != nil {
		t.Fatal(err)
	}
	old := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range keptCopies {
		path := stale
		if i > 0 {
			path = filepath.Join(string(c.Dir), "v0", fmt.Sprintf("newer%d%s", i, suffix))
		}
		if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	rb := loadWith(t, c, "p2")
	if n := countOf(t, rb, "parents"); n != 2 {
		t.Fatalf("the copy holds %d parents; want 2", n)
	}
	if got := copies(t, c); len(got) != 1 {
		t.Fatalf("copies %v; want the one built", got)
	}
	if _, err := os.Lstat(stale); err != nil {
		t.Fatalf("the stale copy the writer refused is gone (%v); want it kept", err)
	}
	if len(told) != 1 || !strings.Contains(told[0], "x"+suffix) {
		t.Fatalf("Report was told %q; want the one stale copy named", told)
	}
}

// TestAPrivateCopyIsThisAccountsAlone: no other account reads or writes the
// file a Load opens.
func TestAPrivateCopyIsThisAccountsAlone(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	if err := private(dir, strings.NewReader("whole")); err != nil {
		t.Fatal(err)
	}
	trusttest.Perm(t, filepath.Join(dir, privateName), 0o600)
}

// TestAPrivateCopyIsWrittenWhereNothingIs: a file or a link at the private
// copy's name is refused and nothing is written through it.
func TestAPrivateCopyIsWrittenWhereNothingIs(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	if err := private(dir, strings.NewReader("whole")); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, privateName)); err != nil || string(got) != "whole" {
		t.Errorf("the private copy holds %q, %v; want it whole", got, err)
	}
	if err := private(dir, strings.NewReader("second")); !errors.Is(err, fs.ErrExist) {
		t.Errorf("a file at the name: %v; want it refused", err)
	}
	linked := testenv.TempDir(t)
	for _, target := range []string{"kept", "missing"} {
		if target == "kept" {
			if err := os.WriteFile(filepath.Join(linked, target), []byte("kept"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		link := filepath.Join(linked, privateName)
		testenv.Link(t, target, link)
		if err := private(linked, strings.NewReader("through")); !errors.Is(err, fs.ErrExist) {
			t.Errorf("a link to a file %s: %v; want it refused", target, err)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(linked, "kept")); err != nil || string(got) != "kept" {
		t.Errorf("the link's target holds %q, %v; want it untouched", got, err)
	}
	if _, err := os.Lstat(filepath.Join(linked, "missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file was made through a link: %v", err)
	}
}

// TestALinkAtTheVersionsFolderIsNoCopy: a whole copy behind a link at the
// version's name is not read, and nothing is written there.
// Risk: a rulebook is answered from a folder that is not the cache's.
func TestALinkAtTheVersionsFolderIsNoCopy(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	var streamed folders
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	version, elsewhere := filepath.Join(string(c.Dir), c.Version), filepath.Join(testenv.TempDir(t), "elsewhere")
	if err := os.Rename(version, elsewhere); err != nil {
		t.Fatal(err)
	}
	testenv.Link(t, elsewhere, version)
	before, err := os.ReadDir(elsewhere)
	if err != nil || len(before) != 2 {
		t.Fatalf("%d entries, %v; want a copy and its digest", len(before), err)
	}
	var said []string
	c.reading, c.Report = streamed.add, func(msg string) { said = append(said, msg) }
	loadWith(t, c, "p2")
	if n := len(streamed.all()); n != 0 || len(said) != 1 || !strings.Contains(said[0], "no speed copy is kept") {
		t.Errorf("%d copies were read behind the link, and the reports are %q; want none read and one that none is kept", n, said)
	}
	if after, err := os.ReadDir(elsewhere); err != nil || len(after) != len(before) {
		t.Errorf("%d entries behind the link, %v; want the %d of before", len(after), err, len(before))
	}
}

// TestTheCopyingStoreHasNewsLimitsButForATimeItIsGiven: a store with a speed
// copy loads with New's limits, and a QueryTime replaces the two times alone.
// Planted failure: QueryTime is not read.
func TestTheCopyingStoreHasNewsLimitsButForATimeItIsGiven(t *testing.T) {
	t.Parallel()
	want := limits()
	if got := WithCache(nil, &Cache{}).(adapter).limits; got != want {
		t.Errorf("with no time of its own = %+v, want %+v", got, want)
	}
	want.Timeout, want.OpenTimeout = 2*time.Minute, 2*time.Minute
	if got := WithCache(nil, &Cache{QueryTime: want.Timeout}).(adapter).limits; got != want {
		t.Errorf("with a time of its own = %+v, want %+v", got, want)
	}
}

// openedLate fails the test when err is not the refusal of a store whose
// opening outlived a time of one nanosecond, in gragas's words.
func openedLate(t *testing.T, err error) {
	t.Helper()
	const words = "gragas could not open its store in the time that may take (1ns); the machine may be very busy, so run the command again"
	if !errors.Is(err, context.DeadlineExceeded) || !strings.HasSuffix(err.Error(), words) || strings.Contains(err.Error(), "query") {
		t.Errorf("a load of a store that opens too late = %v; want context.DeadlineExceeded, ending %q and naming no query", err, words)
	}
}

// lateStore is a store whose opening has a time of one nanosecond, through c's
// speed copy when c is not nil.
func lateStore(c *Cache) port.Store {
	l := limits()
	l.OpenTimeout = time.Nanosecond
	return adapter{files: fileOf(), limits: l, cache: c}
}

// TestAStoreNotOpenedInItsTimeSaysSoInGragasWords: a load from the files whose
// opening outlives its time says what took too long and what to do.
// Planted failure: the opening's error is answered as go-sql gives it.
func TestAStoreNotOpenedInItsTimeSaysSoInGragasWords(t *testing.T) {
	t.Parallel()
	_, err := lateStore(nil).Load(t.Context(), testTables(), nil, nil, threeRows("p2"))
	openedLate(t, err)
}

// TestACopyNotOpenedInItsTimeIsNotBuiltAgain: a copy whose opening outlives its
// time is not at fault, so the load answers the error at once: nothing is
// reported and nothing is built.
// Planted failure: the copy is passed over and built again.
func TestACopyNotOpenedInItsTimeIsNotBuiltAgain(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	loadWith(t, c, "p2")
	var said []string
	c.Report = func(msg string) { said = append(said, msg) }
	_, err := lateStore(c).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
	openedLate(t, err)
	if n := builds.Load(); n != 1 || len(said) != 0 {
		t.Errorf("%d copies were built and the reports are %q; want the 1 of before and none", n, said)
	}
}

// builtMeanwhile is a lock at which another process has put its copy in place
// by the time the wait ends.
type builtMeanwhile struct {
	lock
	build func()
}

func (l *builtMeanwhile) Wait(ctx context.Context, root model.Root, which model.Lock) (model.Hold, error) {
	l.build()
	return l.lock.Wait(ctx, root, which)
}

// TestAnotherProcesssCopyNotOpenedInItsTimeIsNotLoadedAgain: the copy another
// process put in place during the wait for the lock is not at fault either, when
// its opening outlives its time.
// Planted failure: the files are loaded in the copy's place.
func TestAnotherProcesssCopyNotOpenedInItsTimeIsNotLoadedAgain(t *testing.T) {
	t.Parallel()
	var builds atomic.Int32
	c := cacheOf(t, 1, &builds)
	other := *c
	var said []string
	c.Report = func(msg string) { said = append(said, msg) }
	c.Lock = &builtMeanwhile{build: func() { loadWith(t, &other, "p2") }}
	_, err := lateStore(c).Load(t.Context(), testTables(), []port.TableCheck{onePlaceless()}, nil, threeRows("p2"))
	openedLate(t, err)
	if n := builds.Load(); n != 1 || len(said) != 0 {
		t.Errorf("%d copies were built and the reports are %q; want the other's 1 and none", n, said)
	}
}

// TestTheCallersEndOfAnOpeningKeepsItsOwnWords: an opening the caller ended is
// the caller's, and says nothing of the time the store may take.
// Planted failure: every deadline is worded as the opening's.
func TestTheCallersEndOfAnOpeningKeepsItsOwnWords(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithDeadline(t.Context(), time.Unix(0, 0))
	defer cancel()
	err := opening(ctx, context.DeadlineExceeded, time.Minute)
	var late *tooLate
	if errors.As(err, &late) || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("an opening the caller ended = %v, want the error as it was", err)
	}
}
