package sandbox

// Each scratch folder holds a lock of its own for as long as it is in use,
// so a clear removes only a folder no run holds, and runs of two roots never
// wait on one another for the folder every root's scratch folders are made
// in. The lock is a file beside the folder, held- and the folder's random
// part, taken through go-files' lock before the folder is given its name, so
// a sweep never finds a folder under its name that its run does not hold.

import (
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
	// pending starts the name of a scratch folder Prepare has made but not
	// yet given its name, before its lock is taken: a sweep removes one only
	// when it can take that lock, so only one a stopped run left.
	pending = "new-"
	// heldPrefix starts the name of a scratch folder's lock file.
	heldPrefix = "held-"
)

// lockOf is the name of the lock file of the scratch folder name, whether it
// is pending or named.
func lockOf(name string) string {
	return heldPrefix + strings.TrimPrefix(strings.TrimPrefix(name, prefix), pending)
}

// keep holds l, the lock of the scratch folder name, until Release.
func (s *Sandbox) keep(name string, l *lock.Lock) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.locks == nil {
		s.locks = map[string]*lock.Lock{}
	}
	s.locks[name] = l
}

// let goes of the lock of the scratch folder name this adapter holds, and
// answers it, nil when it holds none.
func (s *Sandbox) let(name string) *lock.Lock {
	s.mu.Lock()
	defer s.mu.Unlock()
	l := s.locks[name]
	delete(s.locks, name)
	return l
}

// unlock drops l, when there is one, and then removes the lock file of the
// folder name below root. The file is removed only once the lock is dropped,
// as a held file cannot be removed on every system. A removal that fails is
// said, and leaves a lock file of no folder, which the next sweep removes.
func unlock(root *os.Root, name string, l *lock.Lock) error {
	if l == nil {
		return nil
	}
	err := l.Release()
	if rm := confine.Remove(root, lockOf(name)); rm != nil && !errors.Is(rm, fs.ErrNotExist) {
		err = errors.Join(err, fmt.Errorf("the lock file of the scratch folder %s could not be removed: %w", name, rm))
	}
	return err
}

// gone removes the scratch folder name below root and drops its lock l, for
// a Prepare that does not answer it.
func gone(root *os.Root, base, name string, l *lock.Lock) error {
	err := unlock(root, name, l)
	if rm := confine.RemoveAll(root, name); rm != nil {
		err = errors.Join(err, fmt.Errorf("and the scratch folder %s could not be removed: %w", filepath.ToSlash(filepath.Join(base, name)), rm))
	}
	return err
}

// sweepOne takes the lock of the scratch folder name below root without
// waiting. A folder whose lock another run holds, in this process or
// another, is in use and answers held, and stays. Any other is removed when
// remove is set, and its lock file with it; when remove is not set nothing
// is removed, and a lock file the take made is removed again.
func sweepOne(root *os.Root, name string, remove bool) (held bool, err error) {
	_, was := root.Lstat(lockOf(name))
	l, err := lock.TakeIn(root, lockOf(name), "")
	switch {
	case lock.IsHeld(err):
		return true, nil
	case err != nil:
		return false, err
	}
	if remove {
		err = confine.RemoveAll(root, name)
	}
	if !remove && was == nil {
		return false, errors.Join(err, l.Release())
	}
	return false, errors.Join(err, unlock(root, name, l))
}

// orphans removes each lock file in names below root whose folder is not
// among names: one a run left when it stopped between taking the lock and
// making the folder, or after removing it. A lock another run holds is that
// run's, which is still making its folder, and stays.
func orphans(root *os.Root, names map[string]bool) error {
	for n := range names {
		if !strings.HasPrefix(n, heldPrefix) {
			continue
		}
		part := strings.TrimPrefix(n, heldPrefix)
		if names[prefix+part] || names[pending+part] {
			continue
		}
		l, err := lock.TakeIn(root, n, "")
		switch {
		case lock.IsHeld(err):
			continue
		case err != nil:
			return fmt.Errorf("the lock file %s of no scratch folder could not be taken: %w", n, err)
		}
		if err := unlock(root, prefix+part, l); err != nil {
			return err
		}
	}
	return nil
}
