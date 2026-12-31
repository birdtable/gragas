package store

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/birdtable/go-sql/query"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// suffix ends the name of every copy: <key>.duckdb, the key the digest of
// what the copy was built from. sumSuffix ends the name of the digest of the
// copy's own bytes, kept beside it.
const (
	suffix    = ".duckdb"
	sumSuffix = ".sha256"
)

// keptCopies is how many copies a sweep leaves, the newest first: enough for
// the rulebooks one account works on, and a bound on what the cache takes.
const keptCopies = 8

// errNoCopy is a cache that holds no whole copy of this load: none was built,
// or it was swept.
var errNoCopy = errors.New("no copy")

// versionName is a version folder's name: a letter or digit, then letters,
// digits, dots, dashes and underscores. No separator of any system, and
// neither "." nor "..", can be one.
var versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Cache keeps the speed copy of a load: the database file a Load writes, kept
// in the machine cache so a large rulebook is not loaded again while nothing
// it was made from changed. The copy is this adapter's own file, one folder
// for each version of its format, never inside a root and never committed or
// released; it can be made again from what the Load is handed at any time and
// is replaced whole (architecture 5.5). Its name is the digest of the program's
// own versions and of the tables, checks, definitions and files handed in, so
// a changed file or another gragas names another copy.
//
// A copy is a help and never a need: one that is gone, damaged or does not
// open is passed over, the files are loaded, and the copy is replaced. A cache
// that cannot be locked or written fails no Load either, and neither does a
// link or a folder at a copy's name, or a link at its version's: it is never
// read, and it stays, since a Writer replaces a plain file alone and follows no
// link, so each Load of that copy loads the files and tells Report until it is
// removed. Only a context that ended and a fault of the rulebook itself are
// errors.
type Cache struct {
	// Dir is the folder of the copies: the wiring sets it to a folder in
	// config's CacheDir, the cache folder go-files' appdirs places on this
	// system, so the place is the platform package's and no setting moves
	// it. Each version has a folder in it, and the lock its file. It is the
	// one root Writer is handed: the root the wiring's Tree answered when it
	// opened the folder, so the folder is there before the first Load.
	//
	// Two things are the wiring's to hold before that Load, since the store
	// judges neither. The folder's path and owner are judged, as host/trust's
	// Private does: a digest beside a copy is no defence against whoever can
	// write both. And no other account can read the folder: the Writer leaves
	// a copy readable by all, so the folder's own mode, 0700, is what keeps
	// the rulebook in it from them. Private makes a folder so, and leaves the
	// mode of one that is there, which the wiring then refuses when it is
	// wider.
	Dir model.Root
	// Version is the copy's format, the name of its folder. The versions of
	// the program are not the caller's to give: the store puts them in each
	// copy's name.
	Version string
	// Threshold answers, for one Load and the files it is handed, the number
	// of rows at which a copy starts: the lines of the files that are not
	// blank. Below it a Load writes its own private file and keeps no copy.
	// The caller sets it.
	Threshold func(ctx context.Context, files []model.StoreFile) int
	// QueryTime is the time each query and the opening of a file may take, in
	// place of maxTime and maxOpenTime. The wiring leaves it zero, which is
	// those two: it is for a test of the program that is not about time.
	QueryTime time.Duration
	// Lock is taken on the version's folder, waiting for another process
	// that builds there, so two never build at once. The wiring backs it
	// with internal/host/fs's Lock.
	Lock port.Lock
	// Writer puts a copy in place whole, so a reader sees no copy or all of
	// it, and removes the copies a sweep drops.
	Writer port.Writer
	// Mounts are config.Config's Mounts, as New takes them, for the private
	// folder of a Load from the files and of one that opens a copy.
	Mounts []string
	// Report is told of a fault of the cache, which fails no Load: a damaged
	// copy, a lock or a write refused, an old copy the sweep could not remove.
	// Nil is not told.
	Report func(msg string)
	// Folder, when not nil, answers Dir at each Load large enough to be
	// copied, so a run that loads none makes no folder. When it fails, that
	// Load keeps no copy and Report is told.
	Folder func() (model.Root, error)
	// reading, when a test of this package sets it, is called with a Load's
	// private folder before a copy is streamed there.
	reading func(dir string)
}

// WithCache is New with the speed copy: a Load handed at least the
// rows c.Threshold answers opens c's copy of what it is handed, built first when it is missing
// or damaged, and a Load handed fewer is New's. The cache keeps the 8 newest
// copies (keptCopies), whichever rulebook or version they are of, and a build
// removes the rest.
//
// A gate (check in CI, release, prove) loads the files, by New, and never a
// copy: the digest kept beside a copy shows damage, not a change made on
// purpose, since whoever can write the copy can write its digest. The change
// that first calls WithCache holds that by a test.
func WithCache(files map[string]string, c *Cache, fill ...string) port.Store {
	l := limits()
	if c.QueryTime > 0 {
		l.Timeout, l.OpenTimeout = c.QueryTime, c.QueryTime
	}
	return adapter{files: maps.Clone(files), mounts: slices.Clone(c.Mounts), fill: slices.Clone(fill), limits: l, cache: c}
}

// loadFresh loads the files into a private folder and opens the store there.
// keep, when not nil, is called with the folder once the file is written and
// closed, before it is opened.
type loadFresh func(ctx context.Context, keep func(dir string)) (port.Rulebook, error)

// load answers the load named key from its copy, or by fresh, which leaves a
// copy for the next one. A ready copy is read without the lock, so no command
// waits for another over it. The lock is held while a copy is built and put in
// place, and let go before the store is opened.
func (c *Cache) load(ctx context.Context, key string, l query.Limits, fresh loadFresh) (port.Rulebook, error) {
	if !versionName.MatchString(c.Version) {
		return nil, fmt.Errorf("store: the speed copy: %q is not a version folder's name", c.Version)
	}
	if c.Folder != nil {
		dir, err := c.Folder()
		if err != nil {
			c.report("no speed copy is kept", err)
			return fresh(ctx, nil)
		}
		placed := *c
		placed.Dir, placed.Folder = dir, nil
		c = &placed
	}
	folder, name := filepath.Join(string(c.Dir), c.Version), key+suffix
	seen, rb, err := c.open(ctx, folder, name, l)
	if err == nil {
		return rb, nil
	}
	if ended := ctx.Err(); ended != nil {
		return nil, errors.Join(fmt.Errorf("store: load: %w", ended), err)
	}
	if notTheCopys(err) {
		return nil, err
	}
	if !errors.Is(err, errNoCopy) {
		c.report("a speed copy is passed over and built again", err)
	}
	hold, err := c.Lock.Wait(ctx, model.Root(folder), model.RootLock)
	if err != nil {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("store: the speed copy: %w", err)
		}
		c.report("no speed copy is kept", err)
		return fresh(ctx, nil)
	}
	release := sync.OnceFunc(func() {
		if err := c.Lock.Release(hold); err != nil {
			c.report("the speed copy's lock is not put back", err)
		}
	})
	defer release()
	if now := sumOf(folder, name); now != "" && now != seen {
		release()
		return c.openOr(ctx, folder, name, l, fresh)
	}
	return fresh(ctx, func(dir string) {
		defer release()
		c.put(dir, name)
	})
}

// openOr opens the copy another process put in place while this one waited for
// the lock, or answers by fresh when that copy is gone or damaged already: this
// Load waits no second time, and the next one builds the copy.
func (c *Cache) openOr(ctx context.Context, folder, name string, l query.Limits, fresh loadFresh) (port.Rulebook, error) {
	_, rb, err := c.open(ctx, folder, name, l)
	if err == nil {
		return rb, nil
	}
	if ended := ctx.Err(); ended != nil {
		return nil, errors.Join(fmt.Errorf("store: load: %w", ended), err)
	}
	if notTheCopys(err) {
		return nil, err
	}
	c.report("a speed copy is passed over", err)
	return fresh(ctx, nil)
}

// notTheCopys is whether err, which opening a copy answered, is not the copy's
// fault: this machine is not set up to open a store, or an opening outlived its
// time. A file built afresh would meet the same, and a second opening would
// only cost the time again.
func notTheCopys(err error) bool {
	var late *tooLate
	return errors.Is(err, port.ErrNotReady) || errors.As(err, &late)
}

func (c *Cache) report(what string, err error) {
	if c.Report != nil {
		c.Report(fmt.Sprintf("store: %s: %v", what, err))
	}
}

// put puts the database file written in dir in the cache, then its digest, so
// a copy counts as whole only once both are there, and sweeps. The Load has
// its own file whatever happens here, so a fault is reported and fails nothing.
func (c *Cache) put(dir, name string) {
	place := c.Version + "/" + name
	sum, err := stream(dir, privateName, func(src io.Reader) error {
		return c.Writer.ReplaceFrom(c.Dir, place, src)
	})
	if err == nil {
		err = c.Writer.Replace(c.Dir, place+sumSuffix, []byte(sum+"\n"))
	}
	if err != nil {
		c.report("no speed copy is kept", err)
		return
	}
	if err := c.sweep(name); err != nil {
		c.report("an old speed copy is left for a later sweep", err)
	}
}

// stream hands the file name in from, opened as a root so a name that is a
// link out of the folder is refused and not read (G304), to write as a reader,
// so a copy of any size is never held in memory whole, and answers the digest
// of the bytes it moved: the one way a copy's bytes move, into the cache and
// out of it.
func stream(from, name string, write func(src io.Reader) error) (sum string, err error) {
	root, err := os.OpenRoot(from)
	if err != nil {
		return "", fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(name)
	if err != nil {
		return "", fmt.Errorf("root open: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	h := digest.New()
	if err := write(io.TeeReader(f, h)); err != nil {
		return "", fmt.Errorf("write: %w", err)
	}
	return digest.HexOf(h), nil
}

// private writes src as the database file of dir, a Load's own fresh folder,
// where nothing has that name yet. It is no work of the Writer's, which writes
// in the cache alone: this folder goes when the rulebook is closed.
func private(dir string, src io.Reader) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.OpenFile(privateName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("root open file: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if _, err := io.Copy(f, src); err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	return nil
}

// open copies the copy name in folder into a private folder of its own, holds
// its bytes to the digest beside it, and opens it with go-sql's guarded
// runner, so each rulebook holds a database and a lockdown of its own: DuckDB
// keeps one database per file in a process, and a second open of the shared
// copy would meet the first's locked settings. Close removes the private
// folder; the cache's copy stays. It answers the digest it found beside the
// copy, whatever came after. The error matches errNoCopy when there is no whole
// copy, and a cancelled ctx is answered before a folder is made or a byte
// streamed.
func (c *Cache) open(ctx context.Context, folder, name string, l query.Limits) (want string, rb port.Rulebook, err error) {
	if err := ctx.Err(); err != nil {
		return "", nil, fmt.Errorf("store: load: %w", err)
	}
	want = sumOf(folder, name)
	if want == "" || !plain(folder, name) {
		return want, nil, errNoCopy
	}
	dir, remove, err := trust.FreshFolder(nil, c.Mounts, "store-")
	if err != nil {
		return want, nil, fmt.Errorf("store: load: the private folder: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, remove())
		}
	}()
	if err := openable(dir); err != nil {
		return want, nil, err
	}
	if c.reading != nil {
		c.reading(dir)
	}
	got, err := stream(folder, name, func(src io.Reader) error { return private(dir, src) })
	if err != nil {
		return want, nil, fmt.Errorf("store: load: the speed copy: %w", err)
	}
	if got != want {
		return want, nil, fmt.Errorf("store: load: the speed copy %s is damaged: its bytes have the digest %s, not the %q kept beside it", name, got, want)
	}
	run, err := query.Open(ctx, filepath.Join(dir, privateName), l)
	if err != nil {
		return want, nil, fmt.Errorf("store: load: the speed copy: %w", opening(ctx, err, l.OpenTimeout))
	}
	return want, &rulebook{run: run, limit: l.Timeout, dir: dir, remove: remove}, nil
}

// sumOf is the digest kept beside the copy name in folder, or "" when there is
// none to read: the hex of one digest and a line end, and no more is read.
func sumOf(folder, name string) (sum string) {
	if !plain(folder, name+sumSuffix) {
		return ""
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return ""
	}
	defer func() {
		if root.Close() != nil {
			sum = ""
		}
	}()
	f, err := root.Open(name + sumSuffix)
	if err != nil {
		return ""
	}
	defer func() {
		if f.Close() != nil {
			sum = ""
		}
	}()
	line := make([]byte, 2*digest.Size+1)
	if _, err := io.ReadFull(f, line); err != nil {
		return ""
	}
	return strings.TrimSuffix(string(line), "\n")
}

// rowsIn is the number of rows handed in: the lines of the files that are not
// blank, counted before anything is built.
func rowsIn(files []model.StoreFile) int {
	n := 0
	for _, f := range files {
		for line := range bytes.Lines(f.Data) {
			if len(bytes.TrimSpace(line)) > 0 {
				n++
			}
		}
	}
	return n
}

// versions names what this program was built from, as the Go toolchain wrote it
// into the program: gragas's own version and commit, and every module with its
// sum, go-sql, DuckDB's driver and its library among them. It is "" when the
// program carries none. Two builds of one commit with changes not committed
// read alike; no release is such a build.
func versions() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.String()
}

// written is everything a Load writes a store from: the versions of the
// program that writes, the tables as the statements DuckDB is given, the
// statements that fill the derived ones in order, each check, each definition,
// the file of each table, and each file handed in.
type written struct {
	program     string
	tables      []string
	fill        []string
	checks      []port.TableCheck
	definitions []port.Definition
	tableFiles  map[string]string
	files       []model.StoreFile
}

// key is the digest of w, its files in name order. Every field is written
// after its length, so no two loads share a key unless they write the same
// database.
func (w written) key() string {
	h := digest.New()
	field := func(kind string, parts ...string) {
		for _, p := range append([]string{kind}, parts...) {
			h.Write([]byte(strconv.Itoa(len(p)) + ":" + p))
		}
	}
	field("program", w.program)
	for _, s := range w.tables {
		field("table", s)
	}
	for _, s := range w.fill {
		field("fill", s)
	}
	for _, c := range w.checks {
		field("check", c.Name, c.Query)
	}
	for _, d := range w.definitions {
		field("definition", d.Name, d.Query)
	}
	for _, t := range slices.Sorted(maps.Keys(w.tableFiles)) {
		field("file of", t, w.tableFiles[t])
	}
	sorted := slices.SortedFunc(slices.Values(w.files), func(a, b model.StoreFile) int { return strings.Compare(a.Name, b.Name) })
	for _, f := range sorted {
		field("file", f.Name, string(f.Data))
	}
	return digest.HexOf(h)
}

// plain says a plain file stands at name in folder: no link, folder or pipe,
// and folder itself no link, as a sweep takes one.
func plain(folder, name string) bool {
	in, err := os.Lstat(folder)
	if err != nil || !in.IsDir() {
		return false
	}
	info, err := os.Lstat(filepath.Join(folder, name))
	return err == nil && info.Mode().IsRegular()
}

// aCopy is one copy a sweep found, in the folder of its version.
type aCopy struct {
	version, name string
	built         time.Time
}

// sweep leaves the newest keptCopies copies, keep always one of them, and
// removes the others with their digests, over the folders of every version:
// another rulebook's copy, or another gragas's, stays until newer ones push it
// out. Each file goes through the Writer, which removes one plain file and
// refuses a link or a folder; no port removes a folder, so a version's folder
// stays. A link in Dir where a version's folder would be is not a folder, and
// is passed over; so is an entry named like a copy that is not a plain file (a
// folder or a link). Nothing but a copy and its digest is removed.
func (c *Cache) sweep(keep string) error {
	found, err := c.copies()
	found = slices.DeleteFunc(found, func(f aCopy) bool { return f.version == c.Version && f.name == keep })
	slices.SortFunc(found, func(a, b aCopy) int {
		return cmp.Or(b.built.Compare(a.built), strings.Compare(a.name, b.name), strings.Compare(a.version, b.version))
	})
	errs := []error{err}
	for _, old := range found[min(keptCopies-1, len(found)):] {
		// The digest goes first: a copy without one is no copy, so no reader
		// takes half of the pair for a whole one.
		place := old.version + "/" + old.name
		errs = append(errs, c.Writer.Remove(c.Dir, place+sumSuffix), c.Writer.Remove(c.Dir, place))
	}
	return errors.Join(errs...)
}

// copies are the copies in the folders of every version, and what could not
// be read.
func (c *Cache) copies() ([]aCopy, error) {
	folders, err := os.ReadDir(string(c.Dir))
	if err != nil {
		return nil, fmt.Errorf("read the versions: %w", err)
	}
	var found []aCopy
	var errs []error
	for _, v := range folders {
		if !v.IsDir() {
			continue
		}
		folder := filepath.Join(string(c.Dir), v.Name())
		entries, err := os.ReadDir(folder)
		if err != nil {
			errs = append(errs, fmt.Errorf("read version %s: %w", v.Name(), err))
			continue
		}
		for _, f := range entries {
			if !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), suffix) {
				continue
			}
			info, err := f.Info()
			if errors.Is(err, fs.ErrNotExist) {
				continue // another process's sweep took it
			}
			if err != nil {
				errs = append(errs, fmt.Errorf("read the copy %s: %w", f.Name(), err))
				continue
			}
			found = append(found, aCopy{version: v.Name(), name: f.Name(), built: info.ModTime()})
		}
	}
	return found, errors.Join(errs...)
}
