package coreapi

// The explain index, the config cache and the plugins' kept answers as cache
// clear reaches them: the files of the first two past the keep age and every
// kept answer, counted and removed. The store itself is project.Cache's.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Kept is where this machine keeps the explain index and the config cache,
// as the settings place them.
type Kept struct {
	// Parent is the folder that holds the cache folder, and Name the cache
	// folder's name in it: config.Config.CacheParent. Parent is "" when the
	// machine has no cache folder. The cache folder is reached through its
	// parent so the first index written makes it.
	Parent, Name string
	// Version is the gragas version that reads and writes the files.
	Version string
	// Rel is a kind's file for a root digest, relative to the cache folder:
	// config.CachePath.
	Rel func(kind, rootDigest string) string
	// Abs is where a Rel path is on the machine: config.Config.CacheFile.
	Abs func(rel string) string
}

// cache is the store of k over ports, and false when the machine has no cache
// folder.
func (k Kept) cache(ports port.Ports) (project.Cache, bool, error) {
	if k.Parent == "" || k.Name == "" || k.Rel == nil || k.Abs == nil {
		return project.Cache{}, false, nil
	}
	root, err := ports.Tree.Open(k.Parent)
	if errors.Is(err, fs.ErrNotExist) {
		return project.Cache{}, false, nil
	}
	if err != nil {
		return project.Cache{}, false, fmt.Errorf("the cache folder's parent could not be opened: %w", err)
	}
	rel := func(kind, d string) string {
		if r := k.Rel(kind, d); r != "" {
			return path.Join(k.Name, r)
		}
		return ""
	}
	abs := func(r string) string { return k.Abs(strings.TrimPrefix(r, k.Name+"/")) }
	return project.Cache{Tree: ports.Tree, Owned: ports.Owned, Writer: ports.Writer, Folder: root,
		Rel: rel, Abs: abs, Version: k.Version, Clock: ports.Clock, Seals: ports.Seals}, true, nil
}

// KeptStale counts the files of the explain index and the config cache a clear
// at keepSeconds would remove. It writes nothing.
func KeptStale(ports port.Ports, k Kept, keepSeconds int64) (int, error) {
	c, ok, err := k.cache(ports)
	if !ok || err != nil {
		return 0, err
	}
	stale, err := c.Stale(keepSeconds)
	return len(stale), err
}

// KeptSweep removes the files of the explain index and the config cache past
// keepSeconds, and those that cannot be read whole, and answers how many.
func KeptSweep(ports port.Ports, k Kept, keepSeconds int64) (int, error) {
	c, ok, err := k.cache(ports)
	if !ok || err != nil {
		return 0, err
	}
	n, err := c.Sweep(keepSeconds)
	if err != nil {
		return 0, fmt.Errorf("sweep the cache: %w", err)
	}
	return n, nil
}

// CacheVersion is the version the cache files of a build are written for: the
// digest of what the build says it is (its version, commit and toolchain),
// one word with no space, so the first line of a file parses, and a build of
// another commit keeps its own.
func CacheVersion(build string) string { return digest.Hex([]byte(build)) }

// resolvedOf is the book's chain resolved through its parent, which an
// overlay reads from the releases cache of ask; a book with no parent is its
// own layer. released says the book is one a release's bundle gives. Such a
// parent with no source is read from the cache alone, under the rulebook's
// name, and nothing is fetched from that name; a rulebook folder's pin with no
// source is fetched from it, as its own commands do.
func resolvedOf(ctx context.Context, p port.Ports, ask ProjectAsk, book model.Book, released bool) (model.Resolved, error) {
	var parents []model.ChainLayer
	rs := ask.Releases
	pin, pinned := parentPin(book)
	unnamed := released && pinned && pin.source == ""
	if unnamed {
		rs.Fetch = false
	}
	rel, err := parentBundle(ctx, p, rs, book)
	// a pin whose hash is in no form stays refused as it is
	// and a name in no form a source has is one the cache holds nothing under
	if unnamed && pin.formRefused("") == nil && (notThere(err) || errors.Is(err, port.ErrSourceForm)) {
		other := ""
		if !errors.Is(err, port.ErrNotFetched) {
			other = "the releases cache holds it under another fingerprint than the pin's, and "
		}
		return model.Resolved{}, &ParentError{Err: err, Msg: "parent not fetched: " + other + "the release names no source for its parent " + pin.rulebook + " " + pin.version +
			": a release carries an https:// or ssh:// address, and its rulebook gave none"}
	}
	// a project's commands fetch the pin's release only, so the line that
	// fetches a rulebook's parent cannot help here and is not named
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Next == FetchParentLine {
		return model.Resolved{}, &ParentError{Err: pe.Err, Msg: fmt.Sprintf("the parent %s is not in the releases cache: release %s of %s from %s, held to content hash %s, is missing, and this version of gragas does not fetch a release's parent in a project",
			pin.name(), pin.version, pin.rulebook, pin.source, pin.hash)}
	}
	if err != nil {
		return model.Resolved{}, err
	}
	if rel != nil {
		parents = append(parents, parentLayer(book.Identity.Extends.Rulebook, rel.book.Rules))
	}
	r, err := link.Resolve(book, parents)
	if err != nil {
		return model.Resolved{}, fmt.Errorf("resolve the book through its parents: %w", err)
	}
	return r, nil
}

// notThere says err is that of a release the cache does not hold under the
// fingerprint wanted.
func notThere(err error) bool {
	r, ok := errors.AsType[*release.Refused](err)
	return errors.Is(err, port.ErrNotFetched) || ok && r.Cause == release.HashMismatch
}

// builtIndex is the cold build of l's explain index: the manifests by one
// listing, then the book's rows and its resolved preset.
func builtIndex(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) (project.Index, error) {
	ms, err := project.Manifests(p.Tree, p.FileNames, l, project.Names(ask.Files).Manifest)
	if err != nil {
		return project.Index{}, fmt.Errorf("read the manifests: %w", err)
	}
	resolved, err := resolvedOf(ctx, p, ask, book, l.Pin.Version != "")
	if err != nil {
		return project.Index{}, err
	}
	idx := project.IndexOf(book, ms, resolved)
	return idx, nil
}

// keepIndex builds the explain index of l on its first need: when no index is
// kept for its root, or the kept one's lock, book, manifests, format or
// version no longer hold. A warm index is left as it is. A folder book keeps
// none (project.BookKey). An index that cannot be kept is no finding of the
// check, and is built again on its next need.
func keepIndex(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) {
	key, ok := project.BookKey(l)
	if !ok {
		return
	}
	c, ok, err := ask.Kept.cache(p)
	if !ok || err != nil {
		return
	}
	names := project.Names(ask.Files)
	if _, _, err := c.Explain(l, names.Lock, key, func() (project.Index, error) {
		return builtIndex(ctx, p, l, ask, book)
	}); err != nil {
		return // kept nowhere: the next need builds it again
	}
}
