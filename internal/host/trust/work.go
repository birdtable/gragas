package trust

// Each FreshFolder holds a lock of its own for as long as it is in use, so a
// folder a killed run left is taken away by the next run that makes one, and a
// folder a live run holds never is, however old it is. The lock is go-files'
// (lock.TakeIn), a file beside the folder named as the folder with lockSuffix;
// the system drops it when its holder ends, killed or not. It is taken before
// the folder is given its name, so a folder is under its name only while its
// run holds it, or after its run was killed.
//
// A folder with no lock file beside it is one an older gragas made, which took
// no lock: nothing says whether its run is alive, so it is left.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/lock"
)

const (
	// pendingPrefix starts the name of a folder made but not yet given its own
	// name, before its lock is taken.
	pendingPrefix = "new-"
	// lockSuffix ends the name of a folder's lock file. A folder's name ends in
	// the random tail, so no folder's name is a lock file's.
	lockSuffix = ".lock"
	// tailDigits is how many lower-case hex digits confine.MkdirFresh ends a
	// name with.
	tailDigits = 16
	// makeTries is how many folders makeHeld makes before it gives up, and how
	// often a sweep tries one lock. Another run's sweep is in the way only for
	// the few calls between a folder's make and its lock, or between two sweeps'
	// steps on one lock file, so a second try is rare.
	makeTries = 16
)

// FreshFolder makes a folder of its own for one use in the account's own temp
// folder for gragas-work (appdirs.Temp, <temp>/gragas-work-<uid> on Unix),
// fresh, at mode 0700 (confine.MkdirFresh), named prefix and a random tail,
// kept apart from the folders of apart. It is not in the folder of the Homes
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
// a Home's or as a pending folder's is refused.
func FreshFolder(apart []string, prefix string) (dir string, remove func() error, err error) {
	for _, taken := range []string{homePrefix, pendingPrefix} {
		if strings.HasPrefix(prefix, taken) {
			return "", nil, fmt.Errorf("a fresh folder named %q would be swept as another kind: its prefix starts %q", prefix, taken)
		}
	}
	parent, root, err := accountRoot(workApp, apart)
	if err != nil {
		return "", nil, err
	}
	swept := sweepLeft(root)
	name, held, err := makeHeld(root, prefix, hold)
	if err != nil {
		return "", nil, errors.Join(err, swept, root.Close())
	}
	return filepath.Join(parent, name), func() error {
		return errors.Join(drop(root, name, held), root.Close())
	}, nil
}

// makeHeld makes a fresh folder in root and answers its name, prefix and a
// random tail, and its lock, held. A sweep that finds the folder before its
// lock is taken may take that lock, and the folder with it, even while
// confine.MkdirFresh still looks at what it made: another is made then,
// makeTries at most, so a sweep beside it fails no caller. take is hold, which a
// test wraps to sweep at that moment.
func makeHeld(root *os.Root, prefix string, take func(root *os.Root, name string) (*lock.Lock, error)) (name string, held *lock.Lock, err error) {
	for range makeTries {
		var made *os.Root
		var pending string
		made, pending, err = confine.MkdirFresh(root, pendingPrefix+prefix)
		if err != nil {
			err = fmt.Errorf("make fresh folder: %w", err)
			continue
		}
		if err := made.Close(); err != nil {
			return "", nil, errors.Join(err, confine.RemoveAllOwned(root, pending))
		}
		name = strings.TrimPrefix(pending, pendingPrefix)
		held, err = take(root, name)
		if err == nil {
			return name, held, nil
		}
	}
	return "", nil, err
}

// hold takes the lock of the pending folder of name and gives the folder its
// name. On an error the pending folder is removed and no lock is held.
func hold(root *os.Root, name string) (*lock.Lock, error) {
	held, err := lock.TakeIn(root, name+lockSuffix, "")
	if err != nil {
		return nil, errors.Join(fmt.Errorf("take the lock of fresh folder %s: %w", name, err), confine.RemoveAllOwned(root, pendingPrefix+name))
	}
	if err := confine.RenameNoReplace(root, pendingPrefix+name, name); err != nil {
		return nil, errors.Join(fmt.Errorf("name fresh folder %s: %w", name, err), drop(root, name, held))
	}
	return held, nil
}

// drop removes the folder name, pending or named, then lets its lock held go,
// then removes the lock file: the folder is gone before another run can take
// the lock, and a held file cannot be removed on every system. The folder is
// this account's own, and a program in it may have left a folder read-only, so
// it is removed as a Home is (confine.RemoveAllOwned), no link followed. When
// the folder cannot be removed its lock file stays, so a later sweep finds it.
func drop(root *os.Root, name string, held *lock.Lock) error {
	err := errors.Join(
		confine.RemoveAllOwned(root, pendingPrefix+name),
		confine.RemoveAllOwned(root, name),
		held.Release(),
	)
	if err != nil {
		return fmt.Errorf("remove fresh folder %s: %w", name, err)
	}
	if err := confine.Remove(root, name+lockSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove the lock file of fresh folder %s: %w", name, err)
	}
	return nil
}

// sweepLeft takes away what killed runs left in root: each folder with a lock
// file, each pending folder, and each lock file whose folder is gone, where the
// lock can be taken. A lock that is held is a live run's, and its folder stays.
// One that cannot be taken away does not keep the others.
func sweepLeft(root *os.Root) error {
	entries, err := entriesOf(root)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), lockSuffix); ok && e.Type().IsRegular() && isFresh(name) {
			names[name] = true
		}
		if name, ok := strings.CutPrefix(e.Name(), pendingPrefix); ok && e.IsDir() && isFresh(name) {
			names[name] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		err = errors.Join(err, takeAway(root, name))
	}
	return err
}

// takeAway removes the folder name and its lock file, unless a live run holds
// the lock. Another run that removes the lock file between this one's open and
// its lock makes the take fail with no run holding it: it is tried again,
// makeTries at most.
func takeAway(root *os.Root, name string) error {
	var err error
	for range makeTries {
		var held *lock.Lock
		held, err = lock.TakeIn(root, name+lockSuffix, "")
		if err == nil {
			return drop(root, name, held)
		}
		if lock.IsHeld(err) {
			return nil
		}
	}
	return fmt.Errorf("take the lock of fresh folder %s: %w", name, err)
}

// isFresh reports whether name is one makeHeld gives a folder: it ends in the
// random tail and does not start as a pending folder's.
func isFresh(name string) bool {
	at := len(name) - tailDigits
	return at >= 0 && !strings.HasPrefix(name, pendingPrefix) && strings.Trim(name[at:], "0123456789abcdef") == ""
}
