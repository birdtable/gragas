package pluginbundle

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// PluginLockVersion is the contract of the plugin lock this gragas reads and
// writes: the lock names it, and another is refused.
const PluginLockVersion = 4

// The places of the plugins in a rulebook: the bundle of a plugin is
// plugins/<name>/<version>/, and the lock that pins each bundle's digest is
// beside them.
const (
	// PluginsFolder is the folder of the plugins in a rulebook's root.
	PluginsFolder = "plugins"
	// PluginLockPath is the lock's path in a rulebook's root.
	PluginLockPath = PluginsFolder + "/lock.json"
)

// errPluginLock is the refusal of a lock that is not whole YAML of its form:
// it is never read as an answer, and never written over.
var errPluginLock = errors.New("the plugin lock is not one this gragas reads")

var (
	nameForm = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	// versionForm is a plugin's version, as the manifest schema's: three
	// whole numbers with no leading zero, so semver orders it.
	versionForm = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	// zeroLed is the form a lock took before this one: three whole
	// numbers, a leading zero allowed. An entry of it is refused by name,
	// with its fix, never read as a version semver cannot order.
	zeroLed = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
)

// NameFormed is whether name is a plugin's name as the lock holds one: at
// most 64 bytes of lower-case letters and digits, in words joined by one
// hyphen. A name that is formed holds no slash, dot or other step of a path.
func NameFormed(name string) bool { return len(name) <= 64 && nameForm.MatchString(name) }

// VersionFormed is whether version is a plugin's version as the lock and the
// manifest hold one: three whole numbers joined by dots, each 0 or with no
// leading zero, so semver orders it. 02.0.0 is not one.
func VersionFormed(version string) bool { return versionForm.MatchString(version) }

// VersionShaped is whether version has the shape of a plugin's version with a
// leading zero allowed: three whole numbers joined by dots. A caller that
// reads names it did not write takes one that is shaped but not formed, such
// as 02.0.0, and refuses it by name, as semver cannot order it.
func VersionShaped(version string) bool { return zeroLed.MatchString(version) }

// LockEntry is one plugin the lock holds: its ref, where it was added from,
// and the digest of its bundle's folder.
type LockEntry struct {
	Ref    model.PluginRef
	Source string
	Digest model.Digest
}

// DecodePluginLock reads a lock: one JSON object of exactly the contract this
// gragas reads and a list of entries, each of exactly a name, a version, a
// source and a digest, as the lock's schema (contract/plugin/v4) holds them,
// no ref twice, and answers them by name and then version as bytes. Anything
// else is refused whole, matching errPluginLock.
func DecodePluginLock(b []byte) ([]LockEntry, error) {
	v, err := canon.Decode(b)
	if err != nil {
		return nil, lockRefused(quoting(nil, func(mask func(string) string) string {
			return "it is not one JSON document: " + notJSON(err, b, mask)
		}))
	}
	if o, ok := v.(canon.Object); ok {
		if n, is := o["contract"].(canon.Int); is && n != PluginLockVersion {
			return nil, refuseLock("its contract is %d, and this gragas reads %d; %s", n, PluginLockVersion, otherContract(int64(n)))
		}
		if err := leadingZeros(o); err != nil {
			return nil, lockRefused(err)
		}
	}
	var l plugin.Lock
	if err := l.FromCanon(v); err != nil {
		return nil, lockRefused(ofForm(err))
	}
	out := make([]LockEntry, 0, len(l.Plugins))
	for i, x := range l.Plugins {
		e := LockEntry{Ref: model.PluginRef{Name: x.Name, Version: x.Version}, Source: x.Source, Digest: model.Digest(x.Digest)}
		if !e.Digest.Formed() {
			return nil, refuseLock("entry %d: digest %q is not sha256: and 64 lower-case hex digits", i, x.Digest)
		}
		if slices.ContainsFunc(out, func(o LockEntry) bool { return o.Ref == e.Ref }) {
			return nil, refuseLock("entry %d: %s@%s is listed twice", i, e.Ref.Name, e.Ref.Version)
		}
		if n := len(out); n > 0 && entryBefore(e, out[n-1]) {
			return nil, refuseLock("entry %d: %s@%s is out of order; the lock is sorted by name and then version", i, e.Ref.Name, e.Ref.Version)
		}
		out = append(out, e)
	}
	return out, nil
}

// leadingZeros refuses an entry whose version has a leading zero, by name and
// with its fix, before the schema's own refusal of the pattern says less: a
// lock of the form before this one holds such a version, and semver cannot
// order it.
func leadingZeros(o canon.Object) error {
	list, ok := o["plugins"].(canon.Array)
	if !ok {
		return nil
	}
	for _, item := range list {
		e, ok := item.(canon.Object)
		if !ok {
			continue
		}
		name, nameOK := e["name"].(canon.String)
		version, versionOK := e["version"].(canon.String)
		if !nameOK || !versionOK {
			continue
		}
		if zeroLed.MatchString(string(version)) && !versionForm.MatchString(string(version)) {
			return quoting(nil, func(mask func(string) string) string {
				ref := model.PluginRef{Name: mask(string(name)), Version: mask(string(version))}
				return fmt.Sprintf("plugin %s's version %q has a leading zero, so it cannot be ordered: "+
					"remove the entry and the folder %s, then add the plugin again from a bundle whose version has none (gragas plugin add <folder>)",
					plugin.Shown(ref.Name), ref.Version, FolderOf(ref))
			})
		}
	}
	return nil
}

// EncodePluginLock is the lock of entries, written as DecodePluginLock reads
// it, sorted by name and then version, one way for one set of entries.
func EncodePluginLock(entries []LockEntry) []byte {
	sorted := slices.Clone(entries)
	sortEntries(sorted)
	l := plugin.Lock{Plugins: make([]plugin.LockEntry, 0, len(sorted))}
	for _, e := range sorted {
		l.Plugins = append(l.Plugins, plugin.LockEntry{Name: e.Ref.Name, Version: e.Ref.Version, Source: e.Source, Digest: string(e.Digest)})
	}
	out, err := canon.Encode(l.ToCanon(), canon.Document)
	if err != nil {
		// A lock canon cannot write (a source that is not UTF-8, say) is no
		// bytes, which DecodePluginLock refuses, so none is written over.
		return nil
	}
	return out
}

func entryBefore(a, b LockEntry) bool {
	return a.Ref.Name+"\x00"+a.Ref.Version < b.Ref.Name+"\x00"+b.Ref.Version
}

func sortEntries(es []LockEntry) {
	slices.SortFunc(es, func(a, b LockEntry) int {
		return strings.Compare(a.Ref.Name+"\x00"+a.Ref.Version, b.Ref.Name+"\x00"+b.Ref.Version)
	})
}

// otherContract is the way out of a lock of contract n. A lock of an earlier
// one is not read: its plugins are added again.
func otherContract(n int64) string {
	if n > PluginLockVersion {
		return "read it with a gragas that does"
	}
	return "delete " + PluginLockPath + " and the folders beside it, then add each plugin again from a bundle of this contract (gragas plugin add <folder>)"
}

func refuseLock(format string, a ...any) error {
	return fmt.Errorf("%w: %s: %w", errPluginLock, fmt.Sprintf(format, a...), fs.ErrInvalid)
}

// lockRefused is why, the refusal of what a lock holds, as the lock's.
func lockRefused(why error) error {
	return quoting(fmt.Errorf("%w: %w: %w", errPluginLock, why, fs.ErrInvalid), func(mask func(string) string) string {
		return fmt.Sprintf("%v: %s: %v", errPluginLock, beneath(why, mask), fs.ErrInvalid)
	})
}

// FolderOf is the folder a bundle is installed in below a rulebook's root:
// plugins/<name>/<version>.
func FolderOf(r model.PluginRef) string { return path.Join(PluginsFolder, r.Name, r.Version) }
