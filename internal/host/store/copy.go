// Package store is the adapter of the rule store. Its own file is the speed
// copy (D19): a DuckDB file in the machine cache, one folder for each version
// of its format, never inside a root and never committed or released. It can
// be rebuilt from the rule files at any time, and it is replaced whole
// (architecture 5.5).
package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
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

// File is one rule file a copy is built from: its slash-separated path and
// its bytes. Each line of it that is not blank is one rule.
type File struct {
	Path string
	Data []byte
}

// Copy finds the speed copy of a set of rule files, and builds it when it is
// missing or stale. A copy is stale when a rule file changed: its name is the
// digest of the files, so a change names another copy, and the one it
// replaces is removed when that one is built.
type Copy struct {
	// Dir is the folder of the copies: the wiring sets it to "copy" in
	// config's CacheDir, the cache folder go-files' appdirs places on this
	// system, so the place is the platform package's and no setting moves
	// it. Each version has a folder in it, and the lock its file.
	Dir string
	// Version is the copy's format. Building a copy removes the folders of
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
	// Writer puts a copy in place whole: a reader sees no copy or all of it.
	Writer port.Writer
	// Build answers the bytes of the copy of files: the file DuckDB writes.
	Build func(ctx context.Context, files []File) ([]byte, error)
}

// Path answers the path of the copy of files, built first when it is missing
// or stale, and true; or "" and false below the threshold, with nothing built.
func (c *Copy) Path(ctx context.Context, files []File) (path string, ok bool, err error) {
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
		data, err := c.Build(ctx, files)
		if err != nil {
			return "", false, fmt.Errorf("build the speed copy: %w", err)
		}
		if err := c.Writer.Replace(model.Root(folder), name, data); err != nil {
			return "", false, fmt.Errorf("write the speed copy: %w", err)
		}
	}
	if err := c.sweep(name); err != nil {
		return "", false, fmt.Errorf("clean the speed copies: %w", err)
	}
	return path, true, nil
}

// rules is the number of rules in files: their lines that are not blank.
func rules(files []File) int {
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

// key is the digest of files, in the order of their paths: each path, its
// length in bytes and its bytes, so no two sets of files share a key.
func key(files []File) string {
	sorted := slices.SortedFunc(slices.Values(files), func(a, b File) int { return strings.Compare(a.Path, b.Path) })
	h := digest.New()
	for _, f := range sorted {
		h.Write([]byte(f.Path + "\x00" + strconv.Itoa(len(f.Data)) + "\x00"))
		h.Write(f.Data)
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
func (c *Copy) sweep(keep string) error {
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
