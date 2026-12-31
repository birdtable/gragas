package trust

// A FreshFolder is a folder of go-files' scratch, which holds each by a lock of
// its own for as long as its run uses it: a folder a killed run left is taken
// away by the next run that makes one, and a folder a live run holds never is,
// however old it is.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/go-files/scratch"
)

// freshPrefixes is the prefix of each folder gragas makes by FreshFolder. Each
// call sweeps them all, so what a killed run of one command left goes with the
// next run of any, and refuses any other, whose folders no call would sweep.
// None starts as a Home's does, which SweepHomes would take.
func freshPrefixes() []string {
	return []string{
		"store-",
		".gragas-",
		"gragas-release-run-",
		"gragas-release-sbom-",
		"gragas-boards-",
		"gragas-version-",
		"probe-",
		"held-",
	}
}

// FreshFolder makes a folder of its own for one use in the account's own temp
// folder for gragas-work (appdirs.Temp, <temp>/gragas-work-<uid> on Unix),
// fresh and this account's alone (scratch.Make), named prefix and a random tail,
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
// said only beside the error of a call that does not, as a *NotCleared. A prefix
// that is not one of freshPrefixes is refused, matching fs.ErrInvalid, and
// nothing is made. A temp folder where no file could be locked is a *NoLocks.
func FreshFolder(apart []Apart, mounts []string, prefix string) (dir string, remove func() error, err error) {
	if !slices.Contains(freshPrefixes(), prefix) {
		return "", nil, fmt.Errorf("no fresh folder is named %q: it is not a prefix a later run sweeps: %w", prefix, fs.ErrInvalid)
	}
	parent, root, err := accountRoot(workApp, apart, mounts)
	if err != nil {
		return "", nil, err
	}
	swept := sweepFresh(root)
	made, err := scratch.Make(root, prefix)
	if err != nil {
		return "", nil, errors.Join(notMade(parent, err), swept, root.Close())
	}
	if err := root.Close(); err != nil {
		return "", nil, errors.Join(err, made.Remove())
	}
	return filepath.Join(parent, made.Name()), made.Remove, nil
}

// notMade is err, scratch.Make's in the temp folder parent, naming that folder.
// Where no lock could be taken it is a *NoLocks.
func notMade(parent string, err error) error {
	if errors.Is(err, scratch.ErrNoLock) {
		return &NoLocks{Folder: parent, Err: err}
	}
	return fmt.Errorf("make a fresh folder in the temp folder %s: %w", parent, err)
}

// NoLocks is a temp folder where no file could be locked, and why, for a caller
// that says what was seen and the fix apart. Its words as an error hold both.
// They say what may be wrong with the volume, and no more than may: a full disk
// can be answered the same way.
type NoLocks struct {
	Folder string
	Err    error
}

func (e *NoLocks) Error() string { return e.seen() + ": " + e.Fix() + ": " + e.Err.Error() }
func (e *NoLocks) Unwrap() error { return e.Err }

// Observed is what was seen, with the system's answer and without the fix.
func (e *NoLocks) Observed() string { return e.seen() + ": " + e.Err.Error() }

// Fix is the one step that mends it, whichever of the two it is.
func (*NoLocks) Fix() string {
	return "set the temp folder (TMPDIR, or TMP on Windows) to a folder on a volume that has free space and supports file locks"
}

func (e *NoLocks) seen() string {
	return "no file could be locked in the temp folder " + e.Folder + ", and a possible reason is a volume without file locks"
}

// sweepFresh takes away what ended runs left in root under each of
// freshPrefixes. One that cannot be taken away does not keep the others.
// What could not be is a *NotCleared.
func sweepFresh(root *os.Root) error {
	var errs []error
	for _, p := range freshPrefixes() {
		found, err := scratch.Sweep(root, p, scratch.Options{})
		if err != nil {
			errs = append(errs, fmt.Errorf("scratch sweep: %w", err))
		}
		for _, f := range found {
			if f.Err != nil {
				errs = append(errs, fmt.Errorf("take away the fresh folder %s: %w", f.Name, f.Err))
			}
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return &NotCleared{Errs: errs}
}

// NotCleared is what ended runs left in the temp folder and a call could not
// take away, one error for each, for a caller that says it beside the refusal
// of its own folder.
type NotCleared struct{ Errs []error }

func (e *NotCleared) Unwrap() []error { return e.Errs }

// Error says the first, and how many more there are.
func (e *NotCleared) Error() string {
	said := "what earlier runs left there could not be taken away"
	if len(e.Errs) == 0 {
		return said
	}
	said += ": " + e.Errs[0].Error()
	if more := len(e.Errs) - 1; more > 0 {
		said += fmt.Sprintf(" (and %d more)", more)
	}
	return said
}
