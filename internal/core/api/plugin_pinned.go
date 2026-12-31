package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// PinnedSource is what PinnedBundles reads a project's plugins with.
type PinnedSource struct {
	// Own is the bundles of a rulebook's own plugins folder, which a folder
	// that is no pinned project is read by.
	Own port.Bundles
	// Ports is the Tree, the Owned and the FileNames a project is read through.
	Ports port.Ports
	// Readers makes the readers of the releases cache, asked once, and only
	// when a bundle of a pinned release is read.
	Readers func() (port.Readers, error)
	// Cache is the releases cache folder. Nothing is fetched into it.
	Cache string
	// PinFile is the pin, and Lock the lock beside it, each relative to the
	// folder that holds .gragas/.
	PinFile, Lock string
	// NamesFile is the private names list's path; "" when none is named.
	NamesFile string
	// Say is SayBeforeCut over that list.
	Say func(word string) string
}

// PinnedBundles is port.Bundles for a project as for a rulebook. The plugins of
// a project that pins a release are the rows of its lock, and each bundle is
// read from the releases cache's copy of that release, once the copy is held to
// the lock: never from the project's folder, whatever lies there. Only
// the copy fetched from the release's source is read, so no plugin of an
// installed package runs by the package's word. A check alone reads through its
// own readers (through), which can take a filled copy. The project is the one a
// command run in the folder finds: the nearest pin at or above it.
//
// A folder that holds a rulebook, or has no pin at or above it, is read by Own,
// and a project that pins a folder by Own at that folder. A folder that holds a
// rulebook and the pin of a release too is refused: nothing says whose plugins
// are meant. A pin, a lock or a copy that cannot be read is an error, never a
// reason to read Own.
type PinnedBundles struct {
	from PinnedSource
	// books is heldBooks, but for a test that hands in more rulebooks than a pin
	// names.
	books func(project.Loaded, func(string) string) []heldBook

	mu sync.Mutex
	// held is each copy this run held, by the project and the fingerprint its
	// lock has of the release. A file of it is held to its digest again as it is read.
	held map[string]release.Fetched
	// readers is what Readers made, nil until it is asked.
	readers *port.Readers
}

var _ port.Bundles = (*PinnedBundles)(nil)

// NewPinnedBundles is the PinnedBundles over from.
func NewPinnedBundles(from PinnedSource) *PinnedBundles {
	return &PinnedBundles{from: from, books: heldBooks, held: map[string]release.Fetched{}}
}

// through is b for one check, which reads the release's copy through rd
// (checkReaders). It shares nothing with b, so a copy the check held is no copy
// of another command's.
func (b *PinnedBundles) through(rd port.Readers) *PinnedBundles {
	return &PinnedBundles{from: b.from, books: b.books, held: map[string]release.Fetched{}, readers: &rd}
}

// List is the plugins the lock of the project at root names, or Own's. A
// project that has a pin and no lock has none.
func (b *PinnedBundles) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	at, err := b.at(ctx, root)
	if err != nil {
		return nil, err
	}
	if !at.pinned {
		return b.from.Own.List(ctx, at.own)
	}
	var out []model.PluginRef
	for _, row := range at.rows() {
		if err := formedRow(row); err != nil {
			return nil, fmt.Errorf("%s: %w", b.from.Lock, err)
		}
		out = append(out, model.PluginRef{Name: row.Name, Version: row.Version})
	}
	return out, nil
}

// Read is the bundle of ref as the release the project's lock holds ships it,
// with the lock's digest beside the digest of the bytes read, or Own's. Over
// several rulebooks it is read from the first whose row names it and whose
// release ships it: the first row lists every harness that wrote a file, whoever
// ships it. Where none ships the folder it is port.ErrNotInstalled, as a ref the
// lock does not name is. Whether the two digests agree is the opener's to judge, as
// for every reader of the port.
func (b *PinnedBundles) Read(ctx context.Context, root string, ref model.PluginRef) (model.PluginBundle, error) {
	at, err := b.at(ctx, root)
	if err != nil {
		return model.PluginBundle{}, err
	}
	if !at.pinned {
		return b.from.Own.Read(ctx, at.own, ref)
	}
	missing := fmt.Errorf("the project's lock does not name %s@%s: %w", ref.Name, ref.Version, port.ErrNotInstalled)
	for _, book := range at.books {
		for _, row := range book.rows() {
			if row.Name != ref.Name || row.Version != ref.Version {
				continue
			}
			if err := formedRow(row); err != nil {
				return model.PluginBundle{}, fmt.Errorf("%s: %w", b.from.Lock, err)
			}
			got, err := b.shipped(ctx, at, book, row)
			if !errors.Is(err, port.ErrNotInstalled) {
				return got, err
			}
			missing = err
		}
	}
	return model.PluginBundle{}, missing
}

// formedRow holds a lock's row to a plugin's name and version, before a folder
// is made of them.
func formedRow(row model.LockPlugin) error {
	if !pluginbundle.NameFormed(row.Name) || !pluginbundle.VersionFormed(row.Version) {
		return fmt.Errorf("the lock names a plugin %q at %q, which is no plugin's name and version", row.Name, row.Version)
	}
	return nil
}

// pluginsAt is where the plugins of a folder are: a pinned project's lock, or
// the folder Own reads.
type pluginsAt struct {
	pinned bool
	own    string
	here   string
	loaded project.Loaded
	// books are the rulebooks a pinned project holds.
	books []heldBook
	// of is the folder the project pins, from the repository's root, where that
	// is another folder than the one asked for; "" for every other answer.
	of string
}

// rows are the plugins of every rulebook the project holds.
func (at pluginsAt) rows() []model.LockPlugin {
	var out []model.LockPlugin
	for _, book := range at.books {
		out = appendNewPlugins(out, book.rows())
	}
	return out
}

// at finds where the plugins of the folder root are.
func (b *PinnedBundles) at(ctx context.Context, root string) (pluginsAt, error) {
	if err := ctx.Err(); err != nil {
		return pluginsAt{}, err
	}
	p := b.from.Ports
	here, err := p.Tree.Open(root)
	if err != nil {
		return pluginsAt{}, err
	}
	book, err := liesAt(p.Tree, here, format.RulebookFile)
	if err != nil {
		return pluginsAt{}, err
	}
	if book {
		// a pin in a folder above a rulebook's is another folder's
		if pin, err := liesAt(p.Tree, here, b.from.PinFile); err != nil || !pin {
			return pluginsAt{own: root}, err
		}
	}
	l, err := loadPin(p, b.from.NamesFile, string(here), b.from.PinFile)
	if _, none := errors.AsType[*project.NotReady](err); none {
		return pluginsAt{own: root}, nil // no repository, or no pin in it
	} else if err != nil {
		return pluginsAt{}, projectNotReady(err)
	}
	if l.Pin.Version != "" {
		return b.ofRelease(l, here)
	}
	if book {
		return pluginsAt{own: root}, nil
	}
	if l, err = loadProject(p, b.from.NamesFile, string(here), b.from.PinFile); err != nil {
		return pluginsAt{}, projectNotReady(err)
	}
	if l.Rulebook == here { // a tree names a folder's root one way
		return pluginsAt{own: root}, nil
	}
	return pluginsAt{own: string(l.Rulebook), of: path.Join(l.Folder, l.Pin.Source)}, nil
}

// ofRelease is where the plugins of here are when l, the pin found for it,
// names a release: that release, unless a rulebook lies in the pin's folder.
func (b *PinnedBundles) ofRelease(l project.Loaded, here model.Root) (pluginsAt, error) {
	p := b.from.Ports
	book := path.Join(l.Folder, format.RulebookFile)
	if both, err := liesAt(p.Tree, l.Root, book); err != nil {
		return pluginsAt{}, err
	} else if both {
		return pluginsAt{}, projectNotReady(&project.NotReady{Why: book + " is a rulebook, and " + l.PinPath +
			" beside it pins a release, so which plugins are meant is not known: move one of the two to a folder of its own"})
	}
	records, err := projectRecords(p, b.from.NamesFile, l, ProjectNames{Lock: b.from.Lock})
	if err != nil {
		return pluginsAt{}, projectNotReady(err)
	}
	l.Records = records
	return pluginsAt{pinned: true, here: string(here), loaded: l, books: b.books(l, b.from.Say)}, nil
}

// liesAt is whether something lies at the path at of root.
func liesAt(tree port.Tree, root model.Root, at string) (bool, error) {
	if _, err := tree.Stat(root, at); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("stat %s: %w", at, err)
	}
	return true, nil
}

// shipped is the bundle of row, one of book's, in the release at holds of book.
func (b *PinnedBundles) shipped(ctx context.Context, at pluginsAt, book heldBook, row model.LockPlugin) (model.PluginBundle, error) {
	got, err := b.copyOf(ctx, at, book)
	if err != nil {
		return model.PluginBundle{}, err
	}
	folder := pluginbundle.FolderOf(model.PluginRef{Name: row.Name, Version: row.Version})
	var paths []string
	for _, f := range got.List.Files {
		if strings.HasPrefix(f.Path, folder+"/") {
			paths = append(paths, f.Path)
		}
	}
	if len(paths) == 0 {
		return model.PluginBundle{}, fmt.Errorf("the lock names %s@%s, and the release it holds ships no %s: %w", row.Name, row.Version, folder, port.ErrNotInstalled)
	}
	out, err := bundleAt(b.from.Ports.Tree, got, folder, paths)
	if err != nil {
		return model.PluginBundle{}, err
	}
	out.Locked = model.Digest(row.Digest)
	return out, nil
}

// copyOf is the cache's copy of the release at holds of book, which has a lock,
// held to that lock as every command that reads it holds it, once in a run.
func (b *PinnedBundles) copyOf(ctx context.Context, at pluginsAt, book heldBook) (release.Fetched, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := string(at.loaded.Root) + "\x00" + at.loaded.PinPath + "\x00" + book.lock.First().Fingerprint
	if got, ok := b.held[key]; ok {
		return got, nil
	}
	if b.readers == nil {
		made, err := b.from.Readers()
		if err != nil {
			return release.Fetched{}, err
		}
		b.readers = &made
	}
	p := b.from.Ports
	p.Medium, p.Remote = b.readers.Medium, b.readers.Remote
	l, err := loadAtLock(ctx, p, at.here, b.from.PinFile, ProjectAsk{NamesFile: b.from.NamesFile, Files: ProjectNames{Lock: b.from.Lock}, through: b.readers})
	if err != nil {
		return release.Fetched{}, err
	}
	// The lock read above is the one whose rows are asked for, so the copy is
	// held to its fingerprint, at the pin's own version too.
	books := b.books(l, b.from.Say)
	i := slices.IndexFunc(books, func(h heldBook) bool { return h.pin.hash == book.lock.First().Fingerprint })
	if i < 0 {
		rulebook, version := book.release()
		return release.Fetched{}, fmt.Errorf("%w: %s: the lock holds the release %s of %s at another content hash than the copy's, so no plugin of it is read", ErrNotReady, l.PinPath, version, rulebook)
	}
	pin := books[i].pin
	if own := ownRelease(l, l.Records.Lock); own.Rulebook == pin.rulebook && own.Fingerprint == pin.hash {
		pin.through = foundThrough(*b.readers, l)
	}
	got, err := heldCopy(ctx, p, Releases{Cache: b.from.Cache, Say: b.from.Say}, pin)
	if err != nil {
		return release.Fetched{}, releaseNotReady(pin.rulebook, pin.version, err)
	}
	b.held[key] = got
	return got, nil
}
