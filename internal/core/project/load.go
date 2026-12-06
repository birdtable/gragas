package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// gitMarker is what the repository's root holds: a folder, or a file in a
// worktree.
const gitMarker = ".git"

// Loaded is a project Load found: the repository's root, the pin, where the
// pin is in that root, and the rulebook's root the pin's source names.
type Loaded struct {
	// Root is the repository's root, the folder that holds .git.
	Root model.Root
	// Pin is the pin, as ParsePin read it.
	Pin model.Pin
	// PinPath is the pin's path, slash-separated and relative to Root.
	PinPath string
	// Folder is the folder that holds .gragas/, slash-separated and relative
	// to Root, "" for the root itself.
	Folder string
	// Records are the files beside the pin, once ReadRecords read them.
	Records Records
	// Rulebook is the rulebook's root: a folder opened inside Root, never
	// above it, or, for a pinned release, the cache's copy of its tag, whose
	// tree has the pin's content hash.
	Rulebook model.Root
}

// InitLine is the line that pins a project that has no pin.
const InitLine = "gragas init"

// NotReady is a project that is not there to load: no repository around
// the working folder, no pin in it, or no folder at the pin's source. Why
// names what was looked for and where. It ends "not ready".
type NotReady struct {
	// Why is what was looked for and not found, in a sentence.
	Why string
	// Err is the cause, when there is one.
	Err error
	// Next is the line to type that cures it, "" when no one line does.
	Next string
}

func (e *NotReady) Error() string { return e.Why }

func (e *NotReady) Unwrap() error { return e.Err }

// Word is the closing word a project not ready ends on.
func (e *NotReady) Word() model.Word { return model.NotReady }

// Load finds the project the working folder start, an absolute path, is in,
// and opens its rulebook. The repository's root is the nearest
// folder at or above start that holds .git, opened once by Tree.Locate; the
// pin, at pinFile below a folder (config.PinFile, handed by the caller), is
// looked for by Tree.Stat in start's folder and each one above it, nearest
// first, stopping at the root, so no pin above the repository is ever read.
// A pin that is there and is a folder, or cannot be read, is refused by
// name, never passed over for one higher up. The pin is read by ParsePin.
//
// The rulebook's root is opened by Tree.OpenIn on the repository's root, at
// the pin's source below the folder that holds the pin, and by no other
// call: no host path is built. A source that leaves the root, by .. or
// through a link that leads out, matches port.ErrOutside.
//
// A pin of a release (a Version) is read from the releases cache alone,
// through remote's Fetched for the tag v and the version, and never fetched:
// a reading command does not reach the network. A remote that answers
// port.ErrUnavailable, a run with no git named, is not ready. A tag the cache holds no copy of is
// not ready, naming FetchLine. The copy's tree is summed by Remote.Sum, and a
// sum other than the pin's content_hash is refused at that line, naming both
// hashes: a copy changed on the disk since it was fetched is never read.
// The copy the Remote names is then opened by Tree.Open, so the rulebook's
// root is the Tree's own, held and confined as a folder source is.
//
// No .git at or above start, no pin up to the root, and a source that is
// not there or is a file are each a *NotReady saying what was looked for.
func Load(ctx context.Context, tree port.Tree, names port.FileNames, remote port.Remote, start, pinFile string) (Loaded, error) {
	root, pinPath, folder, pin, r, err := readPin(tree, start, pinFile, pinReader{names: names})
	if err != nil {
		return Loaded{}, err
	}
	if pin.Version != "" {
		copied, err := cached(ctx, remote, r, pin)
		if err != nil {
			return Loaded{}, err
		}
		book, err := tree.Open(string(copied))
		if err != nil {
			return Loaded{}, fmt.Errorf("%s: open the cached copy of release %s of %s: %w", pinPath, pin.Version, pin.Rulebook, err)
		}
		return Loaded{Root: root, Pin: pin, PinPath: pinPath, Folder: folder, Rulebook: book}, nil
	}
	book, err := openSource(tree, root, pinPath, path.Join(folder, pin.Source))
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{Root: root, Pin: pin, PinPath: pinPath, Folder: folder, Rulebook: book}, nil
}

// AtLock is l read at the release its lock names (S14): until upgrade runs, a
// pin bumped past the lock changes nothing a reading command says. It is l
// itself where there is no lock, where the pin is a folder, or where the lock
// holds the pin's version. Otherwise it is l with the cache's copy of the
// lock's release as its rulebook, opened and summed as Load does, and a pin
// that holds that release's version and the tree's own sum, so the index
// keyed on it (BookKey) is keyed on what was read. The copy is never fetched:
// one the cache does not hold is not ready, naming the release. The copy is
// held to the lock's bundle_digest before it is read (heldToLock): one the
// lock's digest does not match is refused, naming both digests.
func AtLock(ctx context.Context, tree port.Tree, remote port.Remote, l Loaded, lock *model.ProjectLock) (Loaded, error) {
	held := lock.ReleaseVersion()
	if held == "" || l.Pin.Version == "" || held == l.Pin.Version {
		return l, nil
	}
	book, err := remote.Fetched(ctx, l.Pin.Source, "v"+held)
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return Loaded{}, &NotReady{Why: fmt.Sprintf("%s: release %s of %s, which the lock names, cannot be read: no git is named in the settings", l.PinPath, held, l.Pin.Rulebook), Err: err}
	case errors.Is(err, port.ErrNotFetched):
		return Loaded{}, &NotReady{Why: fmt.Sprintf("%s: release %s of %s, which the lock names, is not in the releases cache, and the pin names %s", l.PinPath, held, l.Pin.Rulebook, l.Pin.Version), Err: err}
	case err != nil:
		return Loaded{}, fmt.Errorf("%s: read release %s of %s from the releases cache: %w", l.PinPath, held, l.Pin.Rulebook, err)
	}
	if err := heldToLock(tree, book, l, held, lock.BundleDigest); err != nil {
		return Loaded{}, err
	}
	sum, err := remote.Sum(ctx, book)
	if err != nil {
		return Loaded{}, fmt.Errorf("%s: sum the cached release %s of %s: %w", l.PinPath, held, l.Pin.Rulebook, err)
	}
	root, err := tree.Open(string(book))
	if err != nil {
		return Loaded{}, fmt.Errorf("%s: open the cached copy of release %s of %s: %w", l.PinPath, held, l.Pin.Rulebook, err)
	}
	l.Pin.Version, l.Pin.ContentHash, l.Rulebook = held, sum, root
	return l, nil
}

// bundlePath is the release's bundle, the file the lock's bundle_digest
// holds (the api package's BundlePath, which this package cannot import).
const bundlePath = "release/bundle.json"

// heldToLock refuses the cached copy of the lock's release unless the lock's
// bundle_digest holds it: the copy's digest list must give bundlePath that
// digest, and the bundle on the disk must still match the list. The lock is
// what the project committed for its release, so a copy edited on the disk,
// or fetched again after the tag moved, is never read as the release the lock
// names. Both digests are named, as cached names a pin's.
func heldToLock(tree port.Tree, book model.Root, l Loaded, held, want string) error {
	refuse := func(format string, args ...any) error {
		return &PinError{Finding{Path: l.PinPath, Msg: fmt.Sprintf(format, args...)}}
	}
	data, err := tree.ReadSoleWithin(book, release.ListPath, release.MaxList)
	if err != nil {
		return refuse("the cached release %s of %s has no readable %s, so it cannot be held to the lock's bundle_digest, and it is not read: %v", held, l.Pin.Rulebook, release.ListPath, err)
	}
	list, err := release.ParseList(data)
	if err != nil {
		return refuse("the cached release %s of %s has a digest list that cannot be read, so it cannot be held to the lock's bundle_digest, and it is not read: %v", held, l.Pin.Rulebook, err)
	}
	listed := ""
	for _, e := range list.Files {
		if e.Path == bundlePath {
			listed = digest.Prefix + e.Digest
		}
	}
	if listed != want {
		return refuse("the cached release %s of %s lists %s with digest %q, and the lock's bundle_digest is %s: the copy changed after it was fetched, or the lock names another release, and it is not read", held, l.Pin.Rulebook, bundlePath, listed, want)
	}
	bundle, err := tree.ReadSoleWithin(book, bundlePath, release.MaxFile)
	if err != nil {
		return refuse("the cached release %s of %s: read %s: %v", held, l.Pin.Rulebook, bundlePath, err)
	}
	if got := digest.Prefixed(bundle); got != want {
		return refuse("the cached release %s of %s has %s with digest %s, and the lock's bundle_digest is %s: the copy changed after it was fetched, and it is not read", held, l.Pin.Rulebook, bundlePath, got, want)
	}
	return nil
}

// readPin finds the repository around start and the nearest pin in it, as
// Load says, and reads the pin with r, whose file it sets: the repository's
// root, the pin's path, the folder that holds it, the pin and its reader.
func readPin(tree port.Tree, start, pinFile string, r pinReader) (model.Root, string, string, model.Pin, pinReader, error) {
	root, err := tree.Locate(start, gitMarker)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", "", model.Pin{}, r, &NotReady{Why: fmt.Sprintf("no %s at or above %s: gragas reads a project in a git repository", gitMarker, start), Err: err}
	} else if err != nil {
		return "", "", "", model.Pin{}, r, fmt.Errorf("find the repository around %s: %w", start, err)
	}
	here, err := place(tree, root, start)
	if err != nil {
		return "", "", "", model.Pin{}, r, err
	}
	pinPath, folder, err := findPin(tree, root, here, pinFile)
	if err != nil {
		return "", "", "", model.Pin{}, r, err
	}
	data, err := tree.Read(root, pinPath)
	if err != nil {
		return "", "", "", model.Pin{}, r, &PinError{Finding{Path: pinPath, Msg: fmt.Sprintf("cannot be read: %v", err)}}
	}
	r.file = pinPath
	pin, r, err := r.parse(data)
	return root, pinPath, folder, pin, r, err
}

// place answers where start is in root, "" for the root itself. Within
// places no folder that is the root, so a start spelled otherwise than the
// root, through a link above it, is the root when it opens as that root.
func place(tree port.Tree, root model.Root, start string) (string, error) {
	if start == string(root) {
		return "", nil
	}
	rel, err := tree.Within(root, start)
	if err == nil {
		return rel, nil
	}
	if at, oerr := tree.Open(start); oerr == nil && at == root {
		return "", nil
	}
	return "", fmt.Errorf("place %s in the repository %s: %w", start, root, err)
}

// findPin looks for pinFile in here and each folder above it up to the
// root, nearest first, and answers the pin's path and the folder that holds
// it. Only a pin that is not there is passed over.
func findPin(tree port.Tree, root model.Root, here, pinFile string) (pinPath, folder string, err error) {
	for dir := here; ; dir = up(dir) {
		p := path.Join(dir, pinFile)
		e, err := tree.Stat(root, p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return "", "", &PinError{Finding{Path: p, Msg: fmt.Sprintf("cannot be read: %v", err)}}
		case e.Dir:
			return "", "", &PinError{Finding{Path: p, Msg: "is a folder: a pin is a file"}}
		default:
			return p, dir, nil
		}
		if dir == "" {
			break
		}
	}
	return "", "", &NotReady{Why: fmt.Sprintf("no %s in %s or a folder above it, up to the repository's root %s: run gragas init", pinFile, shown(here), root), Next: InitLine}
}

// up is the folder above dir, "" being the root's.
func up(dir string) string {
	if d := path.Dir(dir); d != "." {
		return d
	}
	return ""
}

// shown is a folder of the root as a message names it.
func shown(dir string) string {
	if dir == "" {
		return "the repository's root"
	}
	return dir
}

// openSource opens the rulebook's folder dir, relative to the root, as a
// root of its own. A dir that is not there, or is a file, is not ready.
func openSource(tree port.Tree, root model.Root, pinPath, dir string) (model.Root, error) {
	book, err := tree.OpenIn(root, dir)
	switch {
	case err == nil:
		return book, nil
	case errors.Is(err, port.ErrOutside):
		return "", fmt.Errorf("%s: the rulebook's source %s leaves the repository, and only a folder in it is read: %w", pinPath, dir, err)
	case errors.Is(err, fs.ErrNotExist):
		return "", &NotReady{Why: fmt.Sprintf("%s: the rulebook's source %s is not there", pinPath, dir), Err: err}
	}
	if e, serr := tree.Stat(root, dir); serr == nil && !e.Dir {
		return "", &NotReady{Why: fmt.Sprintf("%s: the rulebook's source %s is a file, not a folder", pinPath, dir), Err: err}
	}
	return "", fmt.Errorf("%s: open the rulebook's source %s: %w", pinPath, dir, err)
}

// FetchLine is the command that fetches the release a pin names into the
// releases cache, the one line a release not fetched names.
const FetchLine = "gragas fetch --apply"

// cached answers the cache's copy of the release pin names, read by r, once
// its tree's sum is the pin's content_hash. It fetches nothing. A Remote
// that answers port.ErrUnavailable is a run whose settings name no git.
func cached(ctx context.Context, remote port.Remote, r pinReader, pin model.Pin) (model.Root, error) {
	tag := "v" + pin.Version
	book, err := remote.Fetched(ctx, pin.Source, tag)
	if errors.Is(err, port.ErrUnavailable) {
		return "", noGit(r, pin, err)
	} else if errors.Is(err, port.ErrNotFetched) {
		return "", &NotReady{Why: fmt.Sprintf("%s:%d: rulebook not fetched: release %s of %s from %s is not in the releases cache: fetch it with %s", r.file, r.line("version"), pin.Version, pin.Rulebook, pin.Source, FetchLine), Err: err, Next: FetchLine}
	} else if err != nil {
		return "", fmt.Errorf("%s: read release %s of %s from the releases cache: %w", r.file, pin.Version, pin.Rulebook, err)
	}
	sum, err := remote.Sum(ctx, book)
	if err != nil {
		return "", fmt.Errorf("%s: sum the cached release %s of %s: %w", r.file, pin.Version, pin.Rulebook, err)
	}
	if sum != pin.ContentHash {
		return "", r.refuse(r.line("content_hash"), "the cached release %s of %s has content hash %s, and the pin's content_hash is %s: the copy changed after it was fetched, or the pin names another tree, and it is not read", pin.Version, pin.Rulebook, sum, pin.ContentHash)
	}
	return book, nil
}
