package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-sql/query"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// suffix ends the name of every copy: <key>.duckdb, the key the digest of
// what the copy was built from.
const suffix = ".duckdb"

// versionName is a version folder's name: a letter or digit, then letters,
// digits, dots, dashes and underscores. No separator of any system, and
// neither "." nor "..", can be one.
var versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Cache keeps the speed copy of a load: the database file a Load writes, kept
// in the machine cache so a large rulebook is not loaded again while nothing
// it was made from changed. The copy is this adapter's own file, one folder
// for each version of its format, never inside a root and never committed or
// released; it can be made again from what the Load is handed at any time and
// is replaced whole (architecture 5.5). Its name is the digest of the tables,
// checks, definitions and files handed in, so a changed file names another
// copy, and the one it replaces is removed when that one is built.
type Cache struct {
	// Dir is the folder of the copies: the wiring sets it to a folder in
	// config's CacheDir, the cache folder go-files' appdirs places on this
	// system, so the place is the platform package's and no setting moves
	// it. Each version has a folder in it, and the lock its file.
	Dir string
	// Version is the copy's format. Building a copy removes the copies of
	// every other version.
	Version string
	// Threshold is the number of rows handed in at which a copy starts: the
	// lines of the files that are not blank. Below it a Load writes its own
	// private file and keeps no copy. The caller sets it.
	Threshold int
	// Lock is taken on the version's folder, waiting for another process
	// that builds there, so two never build at once. The wiring backs it
	// with internal/host/fs's Lock.
	Lock port.Lock
	// Writer puts a copy in place whole, so a reader sees no copy or all of
	// it, and removes the copies it replaces.
	Writer port.Writer
	// Report is told of a fault that fails no Load: a stale copy the sweep
	// could not remove once the new copy is in place. Nil is not told.
	Report func(msg string)
}

// WithCache is New with the speed copy: a Load handed at least c.Threshold
// rows opens c's copy of what it is handed, built first when it is missing
// or stale, and a Load handed fewer is New's.
func WithCache(files map[string]string, c *Cache) port.Store {
	return adapter{files: maps.Clone(files), limits: limits(), cache: c}
}

// copyOf answers the path of the copy named key, built by build when it is
// missing, and true; or "" and false below the threshold, with nothing built.
func (c *Cache) copyOf(ctx context.Context, rows int, key string, build func(ctx context.Context, file string) error) (path string, ok bool, err error) {
	if rows < c.Threshold {
		return "", false, nil
	}
	if !versionName.MatchString(c.Version) {
		return "", false, fmt.Errorf("store: the speed copy: %q is not a version folder's name", c.Version)
	}
	folder := filepath.Join(c.Dir, c.Version)
	name := key + suffix
	path = filepath.Join(folder, name)
	if built(folder, name) {
		return path, true, nil
	}
	hold, err := c.Lock.Wait(ctx, model.Root(folder), model.RootLock)
	if err != nil {
		return "", false, fmt.Errorf("store: the speed copy: %w", err)
	}
	defer func() {
		if rerr := c.Lock.Release(hold); rerr != nil {
			path, ok, err = "", false, errors.Join(err, fmt.Errorf("store: the speed copy: %w", rerr))
		}
	}()
	if !built(folder, name) {
		if err := c.build(ctx, folder, name, build); err != nil {
			return "", false, err
		}
	}
	// The copy is in place, so a copy the sweep cannot remove (one another
	// process holds open, on a system that refuses that) fails no Load: it
	// stays until a later build's sweep removes it, and Report is told.
	if err := c.sweep(name); err != nil && c.Report != nil {
		c.Report(fmt.Sprintf("store: a stale speed copy is left for a later sweep: %v", err))
	}
	return path, true, nil
}

// build runs build in a fresh private folder, from trust.FreshFolder as a
// Load's own folder is, so a half-built copy is never at the copy's name,
// and streams its bytes into place through the Writer.
func (c *Cache) build(ctx context.Context, folder, name string, build func(ctx context.Context, file string) error) (err error) {
	tmp, remove, err := trust.FreshFolder(nil, "copy-")
	if err != nil {
		return fmt.Errorf("store: build the speed copy: the private folder: %w", err)
	}
	defer func() {
		if rerr := remove(); rerr != nil {
			err = errors.Join(err, fmt.Errorf("store: build the speed copy: %w", rerr))
		}
	}()
	if err := build(ctx, filepath.Join(tmp, name)); err != nil {
		return err
	}
	return c.put(folder, tmp, name)
}

// put streams the built file name in tmp, opened as a root so a name that is
// a link out of the folder is refused and not read (G304), to the copy's name
// in folder through the Writer's ReplaceFrom, so a copy of any size is never
// held in memory whole.
func (c *Cache) put(folder, tmp, name string) error {
	if err := c.stream(tmp, name, folder, name); err != nil {
		return fmt.Errorf("store: build the speed copy: %w", err)
	}
	return nil
}

// stream puts the file name in from, opened as a root so a name that is a
// link out of the folder is refused and not read (G304), at toName in to
// through the Writer's ReplaceFrom: the one way a copy's bytes move, into the
// cache and out of it.
func (c *Cache) stream(from, name, to, toName string) (err error) {
	root, err := os.OpenRoot(from)
	if err != nil {
		return fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(name)
	if err != nil {
		return fmt.Errorf("root open: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if err := c.Writer.ReplaceFrom(model.Root(to), toName, f); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	return nil
}

// openPrivate copies the copy at path into a private folder of its own,
// through the Writer, and opens that with go-sql's guarded runner, so each
// rulebook holds a database and a lockdown of its own: DuckDB keeps one
// database per file in a process, and a second open of the shared copy would
// meet the first's locked settings. Close removes the private folder; the
// cache's copy stays. A cancelled ctx is answered before a folder is made or
// a byte streamed.
func (c *Cache) openPrivate(ctx context.Context, path string, l query.Limits) (rb port.Rulebook, err error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	dir, remove, err := trust.FreshFolder(nil, "store-")
	if err != nil {
		return nil, fmt.Errorf("store: load: the private folder: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, remove())
		}
	}()
	if err := c.stream(filepath.Dir(path), filepath.Base(path), dir, privateName); err != nil {
		return nil, fmt.Errorf("store: load: the speed copy: %w", err)
	}
	run, err := query.Open(ctx, filepath.Join(dir, privateName), l)
	if err != nil {
		return nil, fmt.Errorf("store: load: %w", err)
	}
	return &rulebook{run: run, dir: dir, remove: remove}, nil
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

// keyOf is the digest of everything a Load writes from: the tables as the
// statements DuckDB is given (tables), each check, each definition, the file
// of each table, and each file handed in, in name order. Every field is
// written after its length, so no two loads share a key unless they write
// the same database.
func keyOf(tables []string, checks []port.TableCheck, definitions []port.Definition, tableFiles map[string]string, files []model.StoreFile) string {
	h := digest.New()
	field := func(kind string, parts ...string) {
		for _, p := range append([]string{kind}, parts...) {
			h.Write([]byte(strconv.Itoa(len(p)) + ":" + p))
		}
	}
	for _, s := range tables {
		field("table", s)
	}
	for _, c := range checks {
		field("check", c.Name, c.Query)
	}
	for _, d := range definitions {
		field("definition", d.Name, d.Query)
	}
	for _, t := range slices.Sorted(maps.Keys(tableFiles)) {
		field("file of", t, tableFiles[t])
	}
	sorted := slices.SortedFunc(slices.Values(files), func(a, b model.StoreFile) int { return strings.Compare(a.Name, b.Name) })
	for _, f := range sorted {
		field("file", f.Name, string(f.Data))
	}
	return digest.HexOf(h)
}

// built says a copy stands at name in folder: a plain file, not a link.
func built(folder, name string) bool {
	info, err := os.Lstat(filepath.Join(folder, name))
	return err == nil && info.Mode().IsRegular()
}

// sweep removes every copy keep replaces: the stale copies in this
// version's folder, and the copies in the folder of every other version.
// Each goes through the Writer, which removes one plain file and refuses a
// link or a folder; no port removes a folder, so another version's folder
// stays, empty of copies. A link in Dir where a version's folder would be is
// not a folder, and is passed over; so is an entry named like a copy that is
// not a plain file (a folder or a link), which the Writer would refuse.
// Nothing but a copy is removed.
func (c *Cache) sweep(keep string) error {
	versions, err := os.ReadDir(c.Dir)
	if err != nil {
		return fmt.Errorf("read the versions: %w", err)
	}
	var errs []error
	for _, v := range versions {
		if !v.IsDir() {
			continue
		}
		folder := filepath.Join(c.Dir, v.Name())
		copies, err := os.ReadDir(folder)
		if err != nil {
			errs = append(errs, fmt.Errorf("read version %s: %w", v.Name(), err))
			continue
		}
		for _, f := range copies {
			stale := f.Type().IsRegular() && strings.HasSuffix(f.Name(), suffix) && (v.Name() != c.Version || f.Name() != keep)
			if stale {
				errs = append(errs, c.Writer.Remove(model.Root(folder), f.Name()))
			}
		}
	}
	return errors.Join(errs...)
}
