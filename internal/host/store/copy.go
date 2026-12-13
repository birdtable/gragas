package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// suffix ends the name of every copy: <key>.duckdb, the key the digest of the
// rule files it was built from.
const suffix = ".duckdb"

// versionName is a version folder's name: a letter or digit, then letters,
// digits, dots, dashes and underscores. No separator of any system, and
// neither "." nor "..", can be one.
var versionName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Cache finds the speed copy of the rule files under a folder, a DuckDB
// database a large rulebook is queried from in place of the files, and
// builds it when it is missing or stale. The copy is this adapter's own file
// in the machine cache, one folder for each version of its format, never
// inside a root and never committed or released; it can be rebuilt from the
// rule files at any time and is replaced whole (architecture 5.5). Its name
// is the digest of the rule files, so a changed rule file names another copy,
// and the one it replaces is removed when that one is built.
type Cache struct {
	// Dir is the folder of the copies: the wiring sets it to "copy" in
	// config's CacheDir, the cache folder go-files' appdirs places on this
	// system, so the place is the platform package's and no setting moves
	// it. Each version has a folder in it, and the lock its file.
	Dir string
	// Version is the copy's format. Building a copy removes the copies of
	// every other version.
	Version string
	// Threshold is the number of rules at which a copy starts. Below it Path
	// answers no copy, builds none, and the caller reads the files. The
	// caller sets it.
	Threshold int
	// Lock is taken on the version's folder, waiting for another process
	// that builds there, so two never build at once. The wiring backs it
	// with internal/host/fs's Lock, its state folder Dir.
	Lock port.Lock
	// Writer puts a copy in place whole, so a reader sees no copy or all of
	// it, and removes the copies it replaces.
	Writer port.Writer
	// Build writes the copy of the rule files under dir at file: Copy, in
	// the wiring.
	Build func(ctx context.Context, file, dir string) error
}

// Path answers the path of the copy of the rule files under dir
// (<part>/<concern>.jsonl), built first when it is missing or stale, and
// true; or "" and false below the threshold, with nothing built.
func (c *Cache) Path(ctx context.Context, dir string) (path string, ok bool, err error) {
	files, err := ruleFiles(dir)
	if err != nil {
		return "", false, err
	}
	if rules(files) < c.Threshold {
		return "", false, nil
	}
	if !versionName.MatchString(c.Version) {
		return "", false, fmt.Errorf("the speed copy: %q is not a version folder's name", c.Version)
	}
	folder := filepath.Join(c.Dir, c.Version)
	name := key(files) + suffix
	path = filepath.Join(folder, name)
	if built(folder, name) {
		return path, true, nil
	}
	hold, err := c.Lock.Wait(ctx, model.Root(folder), model.RootLock)
	if err != nil {
		return "", false, fmt.Errorf("the speed copy: %w", err)
	}
	defer func() {
		if rerr := c.Lock.Release(hold); rerr != nil {
			path, ok, err = "", false, errors.Join(err, fmt.Errorf("the speed copy: %w", rerr))
		}
	}()
	if !built(folder, name) {
		if err := c.build(ctx, folder, name, dir); err != nil {
			return "", false, err
		}
	}
	if err := c.sweep(name); err != nil {
		return "", false, fmt.Errorf("clean the speed copies: %w", err)
	}
	return path, true, nil
}

// build runs Build in a fresh temporary folder, so a half-built copy is never
// at the copy's name, and puts its bytes in place through the Writer.
func (c *Cache) build(ctx context.Context, folder, name, dir string) (err error) {
	tmp, err := os.MkdirTemp("", "gragas-copy-")
	if err != nil {
		return fmt.Errorf("build the speed copy: %w", err)
	}
	defer func() {
		if rerr := os.RemoveAll(tmp); rerr != nil {
			err = errors.Join(err, fmt.Errorf("build the speed copy: %w", rerr))
		}
	}()
	if err := c.Build(ctx, filepath.Join(tmp, name), dir); err != nil {
		return fmt.Errorf("build the speed copy: %w", err)
	}
	data, err := readIn(tmp, name)
	if err != nil {
		return fmt.Errorf("build the speed copy: %w", err)
	}
	if err := c.Writer.Replace(model.Root(folder), name, data); err != nil {
		return fmt.Errorf("write the speed copy: %w", err)
	}
	return nil
}

// readIn reads the file name in folder, opened as a root, so a name that is
// a link out of the folder is refused and not read (G304).
func readIn(folder, name string) (data []byte, err error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, fmt.Errorf("open root: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	data, err = root.ReadFile(name)
	if err != nil {
		return nil, fmt.Errorf("root read: %w", err)
	}
	return data, nil
}

// ruleFile is one rule file: its path below dir, slash-separated, and its
// bytes.
type ruleFile struct {
	path string
	data []byte
}

// ruleFiles reads the rule files under dir, <part>/<concern>.jsonl, every
// one that Copy's glob reads. dir is opened as a root, and a part folder or a
// rule file that cannot be read inside it, a link out of dir among them, fails
// the walk: Copy's glob follows such a link, so a file skipped here would be
// in the copy but in neither its key nor the count (G304). Each folder is
// walked with its error kept; fs.Glob drops them.
func ruleFiles(dir string) (files []ruleFile, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("the speed copy: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	parts, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, fmt.Errorf("the speed copy: %w", err)
	}
	for _, p := range parts {
		part, err := partFiles(root, p)
		if err != nil {
			return nil, fmt.Errorf("the speed copy: part %s: %w", p.Name(), err)
		}
		files = append(files, part...)
	}
	return files, nil
}

// partFiles reads the rule files of the part folder p in root: none when p
// is no folder. A link is followed inside root alone; one out of it fails.
func partFiles(root *os.Root, p fs.DirEntry) ([]ruleFile, error) {
	fsys := root.FS()
	if !p.IsDir() {
		info, err := fs.Stat(fsys, p.Name())
		if err != nil {
			return nil, fmt.Errorf("stat: %w", err)
		}
		if !info.IsDir() {
			return nil, nil
		}
	}
	concerns, err := fs.ReadDir(fsys, p.Name())
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	var files []ruleFile
	for _, c := range concerns {
		if !strings.HasSuffix(c.Name(), ".jsonl") {
			continue
		}
		name := path.Join(p.Name(), c.Name())
		data, err := root.ReadFile(name)
		if err != nil {
			return nil, fmt.Errorf("root read: %w", err)
		}
		files = append(files, ruleFile{path: name, data: data})
	}
	return files, nil
}

// rules is the number of rules in files: their lines that are not blank.
func rules(files []ruleFile) int {
	n := 0
	for _, f := range files {
		for line := range bytes.Lines(f.data) {
			if len(bytes.TrimSpace(line)) > 0 {
				n++
			}
		}
	}
	return n
}

// key is the digest of files, in the order of their paths: each path, its
// length in bytes and its bytes, so no two sets of files share a key.
func key(files []ruleFile) string {
	sorted := slices.SortedFunc(slices.Values(files), func(a, b ruleFile) int { return strings.Compare(a.path, b.path) })
	h := digest.New()
	for _, f := range sorted {
		h.Write([]byte(f.path + "\x00" + strconv.Itoa(len(f.data)) + "\x00"))
		h.Write(f.data)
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
// not a folder, and is passed over. Nothing but a copy is removed.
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
			stale := strings.HasSuffix(f.Name(), suffix) && (v.Name() != c.Version || f.Name() != keep)
			if stale {
				errs = append(errs, c.Writer.Remove(model.Root(folder), f.Name()))
			}
		}
	}
	return errors.Join(errs...)
}
