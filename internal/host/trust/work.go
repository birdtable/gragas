package trust

// Each FreshFolder holds a lock of its own for as long as it is in use, so a
// folder a killed run left is taken away by the next run that makes one, and a
// folder a live run holds never is, however old it is. The lock is go-files'
// (lock.TakeIn), a file beside the folder named as the folder with lockSuffix;
// the system drops it when its holder ends, killed or not. It is taken before
// the folder is made and let go after the folder is removed, so a folder whose
// lock is free is one a killed run left, whenever another run looks.
//
// A folder with no lock file beside it has nothing that says whether a run uses
// it, so a sweep leaves it.

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
)

const (
	// lockSuffix ends the name of a folder's lock file. A folder's name ends in
	// the random tail, so no folder's name is a lock file's.
	lockSuffix = ".lock"
	// tailDigits is how many lower-case hex digits end a folder's name.
	tailDigits = 16
	// makeTries is how many names makeHeld tries before it gives up, and how
	// often a sweep looks at one lock file. A sweep is in the way of a make only
	// between the system's make of the lock file and its lock, two calls one
	// after the other, so a second try is rare.
	makeTries = 16
)

// FreshFolder makes a folder of its own for one use in the account's own temp
// folder for gragas-work (appdirs.Temp, <temp>/gragas-work-<uid> on Unix),
// fresh, at mode 0700 (confine.MkdirPrivate), named prefix and a random tail,
// kept apart from the folders of apart, on whose disks mounts counts as
// accountRoot says. It is not in the folder of the Homes
// and the stable tmp, so a work tree made in it is not inside the folder
// StableTemp, RunHome and SweepHomes keep apart from that tree.
//
// The folder is held by a lock until the caller removes it with the call it
// answers, which it makes when the use ends, or until the caller's process
// ends. Before it makes the folder, each call takes away the folders of
// gragas-work whose holder ended without removing them, a killed run's among
// them, and no folder a live run holds. A folder that cannot be taken away
// stays for a later call and fails no caller that gets its own folder: it is
// said only beside the error of a call that does not. A prefix that starts as
// a Home's is refused. A temp folder where no file can be locked is a *NoLocks.
func FreshFolder(apart, mounts []string, prefix string) (dir string, remove func() error, err error) {
	if strings.HasPrefix(prefix, homePrefix) {
		return "", nil, fmt.Errorf("a fresh folder named %q would be swept as a run's Home: its prefix starts %q", prefix, homePrefix)
	}
	parent, root, err := accountRoot(workApp, apart, mounts)
	if err != nil {
		return "", nil, err
	}
	return freshIn(parent, root, prefix, hold)
}

// freshIn is FreshFolder in the account's folder parent, opened as root, which
// it closes: at once on an error, else when the folder is removed. take is
// makeHeld's.
func freshIn(parent string, root *os.Root, prefix string, take func(root *os.Root, name string) (*lock.Lock, error)) (dir string, remove func() error, err error) {
	swept := sweepLeft(root)
	name, held, err := makeHeld(root, prefix, take)
	if _, ok := errors.AsType[*noLock](err); ok && !lock.IsHeld(err) {
		err = &NoLocks{Folder: parent, Err: err}
	}
	if err != nil {
		return "", nil, errors.Join(err, swept, root.Close())
	}
	return filepath.Join(parent, name), func() error {
		return errors.Join(drop(root, name, held.Release), root.Close())
	}, nil
}

// makeHeld takes the lock of a name no run has used, prefix and a random tail,
// and makes the folder of that name under it, and answers the name and the
// lock, held. A sweep that comes between the two finds the lock held. One that
// sees the new lock file before this run has locked it may lock it first: no
// folder is there yet, and another name is tried, makeTries at most. take is
// hold, which a test wraps to sweep beside it.
func makeHeld(root *os.Root, prefix string, take func(root *os.Root, name string) (*lock.Lock, error)) (name string, held *lock.Lock, err error) {
	for range makeTries {
		name = prefix + randomTail()
		if _, err := confine.Portable(name + lockSuffix); err != nil {
			return "", nil, fmt.Errorf("name fresh folder: %w", err)
		}
		held, err = take(root, name)
		if err == nil {
			return name, held, nil
		}
	}
	return "", nil, err
}

// NoLocks is a temp folder where no file could be locked, and why, for a caller
// that says what was seen and the fix apart. Its words as an error hold both.
type NoLocks struct {
	Folder string
	Err    error
}

func (e *NoLocks) Error() string { return e.seen() + ": " + e.Fix() + ": " + e.Err.Error() }
func (e *NoLocks) Unwrap() error { return e.Err }

// Observed is what was seen, with the system's answer and without the fix.
func (e *NoLocks) Observed() string { return e.seen() + ": " + e.Err.Error() }

// Fix is the one step that mends it.
func (*NoLocks) Fix() string { return "put the temp folder on a volume that supports file locks" }

func (e *NoLocks) seen() string { return "no file could be locked in the temp folder " + e.Folder }

// noLock is a fresh folder's lock that could not be taken, and why.
type noLock struct {
	name string
	err  error
}

func (e *noLock) Error() string {
	return "take the lock of fresh folder " + e.name + ": " + e.err.Error()
}
func (e *noLock) Unwrap() error { return e.err }

// randomTail is 64 bits from crypto/rand, in tailDigits lower-case hex digits,
// as confine.MkdirFresh ends a name. The folder it names is this account's
// alone (accountRoot), so nobody else can have put one there first.
func randomTail() string {
	var b [tailDigits / 2]byte
	_, _ = rand.Read(b[:]) // it does not fail: a system with no random bytes ends the program
	return hex.EncodeToString(b[:])
}

// hold takes the lock of name, then makes its folder, private
// (confine.MkdirPrivate). On an error no lock is held and no folder is left.
func hold(root *os.Root, name string) (*lock.Lock, error) {
	held, err := lock.TakeIn(root, name+lockSuffix, "")
	if err != nil {
		return nil, &noLock{name: name, err: err}
	}
	made, err := confine.MkdirPrivate(root, name)
	if err == nil {
		err = made.Close()
	}
	if err != nil {
		return nil, errors.Join(fmt.Errorf("make fresh folder %s: %w", name, err), drop(root, name, held.Release))
	}
	return held, nil
}

// drop removes the folder name, then its lock file, and lets its lock go, by
// release. The folder is this account's own, and a program in it may have left
// a folder read-only, so it is removed as a Home is (confine.RemoveAllOwned),
// no link followed. When it cannot be removed its lock file stays, so a later
// sweep finds it.
//
// The lock file is removed while the lock is held, so no run can win the lock
// of a file that is about to go and hold a folder with no lock file beside it,
// whose name a sweep would then lock anew. A system that removes no file a
// process has open refuses that, and there the lock is let go first and the
// removal tried again. By then another run's sweep may have the file open, or
// be removing it, so a file that stays is no error: the folder is gone, and a
// later sweep takes a lock file that has none.
func drop(root *os.Root, name string, release func() error) error {
	return dropBy(root, name, release, root.Remove,
		func(file string) error { return confine.Remove(root, file) })
}

// dropBy is drop with the two removals of the lock file, which a test refuses:
// held while the lock is, and released after it is let go.
func dropBy(root *os.Root, name string, release func() error, held, released func(file string) error) error {
	if err := confine.RemoveAllOwned(root, name); err != nil {
		return errors.Join(fmt.Errorf("remove fresh folder %s: %w", name, err), release())
	}
	removed := gone(held(name + lockSuffix))
	if err := release(); err != nil {
		return fmt.Errorf("let go of the lock of fresh folder %s: %w", name, err)
	}
	if removed != nil {
		leftToASweep(released(name + lockSuffix))
	}
	return nil
}

// leftToASweep takes the answer of a lock file's last removal, which fails no
// caller: a file that stays has no folder, and sweepLeft takes it.
func leftToASweep(error) {}

// gone is err, the answer of a removal, or nil where nothing was there.
func gone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// sweepLeft takes away what killed runs left in root: each folder with a lock
// file, and each lock file whose folder is gone, where the lock can be taken. A
// lock that is held is a live run's, and its folder stays. One that cannot be
// taken away does not keep the others.
func sweepLeft(root *os.Root) error {
	entries, err := entriesOf(root)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), lockSuffix); ok && e.Type().IsRegular() && isFresh(name) {
			err = errors.Join(err, takeAway(root, name))
		}
	}
	return err
}

// takeAway removes the folder name and its lock file, unless a live run holds
// the lock. Where the lock file is gone, the run that removed it took the
// folder first, and nothing is left to do. One removed between this run's open
// and its lock makes the take fail with no run holding it: it is looked at
// again, makeTries at most.
func takeAway(root *os.Root, name string) error {
	var err error
	for range makeTries {
		if _, err := root.Lstat(name + lockSuffix); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		var held *lock.Lock
		held, err = lock.TakeIn(root, name+lockSuffix, "")
		if err == nil {
			return drop(root, name, held.Release)
		}
		if lock.IsHeld(err) {
			return nil
		}
	}
	return fmt.Errorf("take the lock of fresh folder %s: %w", name, err)
}

// isFresh reports whether name is one makeHeld gives a folder: it ends in the
// random tail.
func isFresh(name string) bool {
	at := len(name) - tailDigits
	return at >= 0 && strings.Trim(name[at:], "0123456789abcdef") == ""
}
