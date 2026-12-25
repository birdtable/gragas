package project

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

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
	// Sum is the one walk that held a pinned release's copy to its hash, with
	// the digest of each file it read; the zero value for a folder pin.
	// Decides: a file of Rulebook is held to its digest here, so the bytes
	// used are the bytes the hash covers and the copy is not walked again.
	Sum model.TreeSum
	// Bumped is the version the pin's file names where AtLock read the lock's
	// release in its place, so Pin.Version is the lock's; "" where Pin is the
	// pin as its file holds it.
	Bumped string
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
	// Next is the line to type that cures it, or what to do where no one line
	// does, "" when neither is known.
	Next string
}

func (e *NotReady) Error() string { return e.Why }

func (e *NotReady) Unwrap() error { return e.Err }

// Word is the closing word a project not ready ends on.
func (e *NotReady) Word() model.Word { return model.NotReady }

// NoSource is a pin whose source is no folder of the repository: the pin is to
// be mended, and nothing is waited for. It is a NotReady too.
type NoSource struct{ NotReady }

func (e *NoSource) Unwrap() error { return &e.NotReady }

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
// through the Held of the medium rd makes for the project's entry (Rulebooks),
// which may fill the cache from the installed package, and never fetched:
// a reading command does not reach the network, but for explain of a rule's id,
// which fetches a missing copy itself and then calls Load again. A remote that answers
// port.ErrUnavailable, a run with no git named, is not ready. A tag the cache holds no copy of is
// not ready, naming FetchLine. The copy's tree is summed by Remote.Sum, and a
// sum other than the pin's content_hash is refused at that line, naming both
// hashes: a copy changed on the disk since it was fetched is never read.
// The copy the Remote names is then opened by Tree.Open, so the rulebook's
// root is the Tree's own, held and confined as a folder source is.
//
// No .git at or above start, no pin up to the root, and a source that is
// not there or is a file are each a *NotReady saying what was looked for.
func Load(ctx context.Context, tree port.Tree, names port.FileNames, rd port.Readers, start, pinFile string) (Loaded, error) {
	root, pinPath, folder, pin, r, err := readPin(tree, start, pinFile, pinReader{names: names})
	if err != nil {
		return Loaded{}, err
	}
	if pin.Version != "" {
		lock, unread := lockPlaced(tree, rd, root, folder)
		copied, err := cached(ctx, mediumFor(rd, root, pin, lock), rd.Remote, r, pin)
		if errors.Is(err, port.ErrNotFetched) && unread != nil {
			return Loaded{}, errors.Join(err, unread)
		}
		if err != nil {
			return Loaded{}, err
		}
		book, err := tree.Open(string(copied.Root))
		if err != nil {
			return Loaded{}, fmt.Errorf("%s: open the cached copy of release %s of %s: %w", pinPath, pin.Version, pin.Rulebook, err)
		}
		return Loaded{Root: root, Pin: pin, PinPath: pinPath, Folder: folder, Rulebook: book, Sum: copied}, nil
	}
	book, err := openSource(tree, root, pinPath, path.Join(folder, pin.Source))
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{Root: root, Pin: pin, PinPath: pinPath, Folder: folder, Rulebook: book}, nil
}

// LoadPin is the project Load finds around start, with the pin it reads and
// nothing of the rulebook: no copy is opened, so the pin's release need not be
// fetched, and Rulebook is "". An upgrade reads it, which chooses the release
// before it reads one. What Load refuses of the repository and of the pin,
// this refuses in the same words.
func LoadPin(tree port.Tree, names port.FileNames, start, pinFile string) (Loaded, error) {
	root, pinPath, folder, pin, _, err := readPin(tree, start, pinFile, pinReader{names: names})
	if err != nil {
		return Loaded{}, err
	}
	return Loaded{Root: root, Pin: pin, PinPath: pinPath, Folder: folder}, nil
}

// AtLock is l read at the release its lock names (S14): until upgrade runs, a
// pin bumped past the lock changes nothing a reading command says. It is l
// itself where there is no lock, where the pin is a folder, or where the lock
// holds the pin's version. A lock that holds a release of another rulebook
// than the pin names is refused at the pin, whatever the versions: the lock's
// release is not the pin's source's to read, and the pin's was never
// accepted. Otherwise it is l with the cache's copy of the
// lock's release as its rulebook, opened and summed as Load does, and a pin
// that holds that release's version and the tree's own sum, so the index
// keyed on it (BookKey) is keyed on what was read; the version the pin's file
// names is kept as Bumped. The copy is never fetched: one the cache does not
// hold is not ready, naming the release. The copy is held to the lock before
// anything is read from it: hold, which the caller builds from the lock's file
// digests (this context imports no other), is given the copy's root once the
// tree has opened it and the copy's sum, the zero value where the copy could
// not be summed, and a copy it refuses is refused, as Load refuses a pin
// mismatch. The copy's sum is held to the lock's fingerprint too, so a file
// added to the copy, which no digest in the lock names, is refused.
func AtLock(ctx context.Context, tree port.Tree, rd port.Readers, l Loaded, lock *model.LockRecord, hold func(book model.Root, sum model.TreeSum) error) (Loaded, error) {
	held := lock.ReleaseVersion()
	if held == "" || l.Pin.Version == "" {
		return l, nil
	}
	if lock.Release != l.Pin.Rulebook {
		return Loaded{}, &PinError{finding(l.PinPath, 0, "the pin names the rulebook %s, and the lock holds a release of %s: the lock holds no release of the pin's rulebook, so neither is read: put the pin back to %s", l.Pin.Rulebook, plainWord(lock.Release), plainWord(lock.Release))}
	}
	if held == l.Pin.Version {
		return l, nil
	}
	// the lock's release is held to the lock's own fingerprint, not the pin's
	locked := l.Pin
	locked.Version, locked.ContentHash = held, lock.Fingerprint
	got, err := mediumFor(rd, l.Root, locked, lock).Held(ctx, l.Pin.Source, held)
	book := got.Root
	switch {
	case errors.Is(err, port.ErrUnavailable):
		return Loaded{}, &NotReady{Why: fmt.Sprintf("%s: release %s of %s, which the lock names, cannot be read: no git is named in the settings", l.PinPath, held, l.Pin.Rulebook), Err: err}
	case errors.Is(err, port.ErrNotFetched):
		return Loaded{}, &NotReady{Why: fmt.Sprintf("%s: release %s of %s, which the lock names, is not in the releases cache, and the pin names %s%s", l.PinPath, held, l.Pin.Rulebook, l.Pin.Version, PackageLeft(err)), Err: err}
	case err != nil:
		return Loaded{}, fmt.Errorf("%s: read release %s of %s from the releases cache: %w", l.PinPath, held, l.Pin.Rulebook, err)
	}
	if hold == nil {
		return Loaded{}, errors.New("AtLock was given no check of the lock's release: a copy is never read unheld")
	}
	// The copy is opened before it is held: hold reads its digest list and
	// files through the tree, which reads no root it has not opened.
	root, err := tree.Open(string(book))
	if err != nil {
		return Loaded{}, fmt.Errorf("%s: open the cached copy of release %s of %s: %w", l.PinPath, held, l.Pin.Rulebook, err)
	}
	// The copy is walked once, before hold, which reads its digests; a walk
	// that fails or differs is said after what hold refuses.
	sum, sumErr := rd.Remote.SumFiles(ctx, book)
	if sumErr != nil {
		sum = model.TreeSum{}
	}
	if err := hold(root, sum); err != nil {
		return Loaded{}, &CopyRefused{Locked: true, PinError: PinError{finding(l.PinPath, 0, "the cached release %s of %s is not held to the lock, and is not read: %v", held, l.Pin.Rulebook, err)}}
	}
	if sumErr != nil {
		return Loaded{}, fmt.Errorf("%s: sum the cached release %s of %s: %w", l.PinPath, held, l.Pin.Rulebook, sumErr)
	}
	if sum.Fingerprint != lock.Fingerprint {
		return Loaded{}, &CopyRefused{Locked: true, PinError: PinError{finding(l.PinPath, 0, "the cached release %s of %s has content hash %s, and the lock's fingerprint is %s: the copy is not the tree the lock accepted, and is not read", held, l.Pin.Rulebook, sum.Fingerprint, plainWord(lock.Fingerprint))}}
	}
	l.Bumped = l.Pin.Version
	l.Pin.Version, l.Pin.ContentHash, l.Rulebook, l.Sum = held, sum.Fingerprint, root, sum
	return l, nil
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
	pinPath, folder, err := findPin(tree, r.names, root, here, pinFile)
	if err != nil {
		return "", "", "", model.Pin{}, r, err
	}
	data, err := tree.Read(root, pinPath)
	if err != nil {
		return "", "", "", model.Pin{}, r, &PinError{finding(pinPath, 0, "cannot be read: %v", err)}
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
// it. Only a pin that is not there is passed over, and a folder that holds
// the pin as YAML, the form before JSON, in its place is refused by that
// file's name (oldPin): gragas follows no YAML pin.
func findPin(tree port.Tree, names port.FileNames, root model.Root, here, pinFile string) (pinPath, folder string, err error) {
	// The YAML pin's name is pinFile's with .yaml for its extension.
	yamlPin := strings.TrimSuffix(pinFile, path.Ext(pinFile)) + ".yaml"
	for dir := here; ; dir = up(dir) {
		p := path.Join(dir, pinFile)
		e, err := tree.Stat(root, p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			old := path.Join(dir, yamlPin)
			if _, err := tree.Stat(root, old); err == nil {
				return "", "", oldPin(tree, names, root, old, dir)
			}
		case err != nil:
			return "", "", &PinError{finding(p, 0, "cannot be read: %v", err)}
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
// root of its own. A dir that is not there, or is a file, is not ready. A
// folder may be spelled as an address with a login in it, so a dir that does
// not open is named only when it may be shown (model.SecretFault), and what
// the tree says of it, which names it, is then cut to its cause.
func openSource(tree port.Tree, root model.Root, pinPath, dir string) (model.Root, error) {
	book, err := tree.OpenIn(root, dir)
	if err == nil {
		return book, nil
	}
	name := " " + dir
	if fault := model.SecretFault(dir); fault != "" {
		name, err = ", which "+fault+", so it is not shown ("+model.SourceMend+"),", CauseOf(err)
	}
	switch {
	case errors.Is(err, port.ErrOutside):
		return "", fmt.Errorf("%s: the rulebook's source%s leaves the repository, and only a folder in it is read: %w", pinPath, name, err)
	case errors.Is(err, fs.ErrNotExist):
		return "", &NoSource{NotReady{Why: fmt.Sprintf("%s: the rulebook's source%s is not there", pinPath, name), Err: err}}
	}
	if e, serr := tree.Stat(root, dir); serr == nil && !e.Dir {
		return "", &NoSource{NotReady{Why: fmt.Sprintf("%s: the rulebook's source%s is a file, not a folder", pinPath, name), Err: err}}
	}
	return "", fmt.Errorf("%s: open the rulebook's source%s: %w", pinPath, name, err)
}

// CauseOf is what err, a port's answer for a folder, says without the folder's
// name. An error a caller of the port asks for by errors.Is keeps its kind, and
// a held lock's keeps since when it is held.
func CauseOf(err error) error {
	if held, ok := errors.AsType[interface {
		error
		WithoutFolder() error
	}](err); ok {
		return errors.Join(held.WithoutFolder())
	}
	for _, known := range []error{port.ErrOutside, port.ErrLinked, port.ErrManyNames, port.ErrHeld, port.ErrNotOwner, port.ErrCarried, port.ErrRunOpen, port.ErrFileChanged, fs.ErrNotExist, fs.ErrExist, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, known) {
			return known
		}
	}
	if pe, ok := errors.AsType[*fs.PathError](err); ok {
		return pe.Err
	}
	return errors.New("its error may name the folder, so it is not repeated")
}

// FetchLine is the command that fetches the release a pin names into the
// releases cache, the one line a release not fetched names.
const FetchLine = "gragas fetch --apply"

// PackageLeft is what a sentence on a release not fetched ends on, from err: a
// semicolon and why the project's installed package was not taken for it. It is
// empty where no package was looked at.
func PackageLeft(err error) string {
	left, ok := errors.AsType[interface {
		error
		PackageLeft() string
	}](err)
	if !ok {
		return ""
	}
	return "; " + left.PackageLeft()
}

// cached answers the walk of the cache's copy of the release pin names, read
// by r, once its tree's sum is the pin's content_hash. It fetches nothing. A Remote
// that answers port.ErrUnavailable is a run whose settings name no git.
func cached(ctx context.Context, medium port.Medium, remote port.Remote, r pinReader, pin model.Pin) (model.TreeSum, error) {
	none := model.TreeSum{}
	got, err := medium.Held(ctx, pin.Source, pin.Version)
	if errors.Is(err, port.ErrUnavailable) {
		return none, noGit(r, pin, err)
	} else if errors.Is(err, port.ErrNotFetched) {
		return none, &NotReady{Why: fmt.Sprintf("%s:%d: rulebook not fetched: release %s of %s from %s is not in the releases cache: fetch it with %s%s", r.file, r.at, pin.Version, pin.Rulebook, pin.Source, FetchLine, PackageLeft(err)), Err: err, Next: FetchLine}
	} else if err != nil {
		return none, fmt.Errorf("%s: read release %s of %s from the releases cache: %w", r.file, pin.Version, pin.Rulebook, err)
	}
	sum, err := remote.SumFiles(ctx, got.Root)
	if err != nil {
		return none, fmt.Errorf("%s: sum the cached release %s of %s: %w", r.file, pin.Version, pin.Rulebook, err)
	}
	if sum.Fingerprint != pin.ContentHash {
		return none, &CopyRefused{PinError: PinError{finding(r.file, r.at, "the cached release %s of %s has content hash %s, and the pin's content_hash is %s: the copy changed after it was fetched, or the pin names another tree, and it is not read; if %s refuses the release too, the pin's content_hash is not that of the tree its source gives: hold it to the one the maintainer of %s gives", pin.Version, pin.Rulebook, sum.Fingerprint, pin.ContentHash, FetchLine, pin.Rulebook)}}
	}
	return sum, nil
}
