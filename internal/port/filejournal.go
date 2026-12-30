package port

import (
	"errors"

	"github.com/birdtable/gragas/internal/model"
)

// ErrRunOpen is a file journal that holds an open run: one a killed process,
// or a roll-back that failed, left. Recover rolls it back.
var ErrRunOpen = errors.New("the file journal holds an open run, to be recovered first")

// ErrFileChanged is a file that does not hold what the file journal or the
// caller said it held, so nothing is written over it.
var ErrFileChanged = errors.New("the file does not hold what it was said to hold")

// FileJournal writes the files of a root as runs that end whole: each file's
// old bytes are kept and the step journalled before the file changes, so a
// run is rolled back from what is on disk, after a kill too. It keeps one
// journal for each root, outside the root, with at most one change live and
// one run open in it. A journal kept in a folder a clone carries is refused
// by every method before anything is read, made or written there, matching
// ErrCarried: a run planted there would otherwise be rolled back into the
// root. While a change is live, Begin, Recover and Forget of its root are
// refused, matching ErrHeld. The caller holds the root lock.
type FileJournal interface {
	// Begin begins the run on root and answers the change that makes its
	// writes. A run is 1 to 64 letters, digits, dashes or underscores, and
	// any other matches fs.ErrInvalid, as does an extra that is neither nil
	// nor one JSON value. A run the journal holds already matches
	// fs.ErrExist, and a journal with an open run ErrRunOpen. A root another
	// account owns is refused, matching ErrNotOwner. A refused Begin changes
	// no file of root.
	Begin(root model.Root, run string, extra []byte) (FileChange, error)
	// Recover rolls back the open run of root, if there is one: each file it
	// touched is given back its old bytes, and the run ends rolled back. With
	// no open run it does nothing. Where a file holds what the run never
	// wrote, nothing is touched, the run stays open and the error matches
	// ErrFileChanged. A root another account owns is refused, matching
	// ErrNotOwner.
	Recover(root model.Root) error
	// Runs answers every run of root's journal, the open one too, in order
	// from the newest. A root with no journal has none. A journal that cannot
	// be read whole is an error.
	Runs(root model.Root) ([]model.FileRun, error)
	// Forget removes an ended run of root, and the bytes it kept. An open run
	// matches ErrRunOpen and stays; a run the journal does not hold, none of
	// the root's, matches fs.ErrNotExist. A Forget that was stopped may leave
	// bytes of a run no longer listed: the next one, of any run, removes them
	// too, and the run "", which is none, removes them alone, makes nothing
	// where root has no journal, and is no error where none are left.
	Forget(root model.Root, run string) error
}

// FileChange is one run, begun and still open. It is not safe for use by
// several goroutines at once. A path is slash-separated and relative to the
// run's root; one that leaves it matches ErrOutside. Append, and Replace with
// no condition, make the folder of their file when it is missing, and a
// roll-back leaves that folder. Once an operation has failed, every later
// operation and Done are refused, and only RollBack goes on. An ended change
// refuses everything.
type FileChange interface {
	// Replace makes data the whole content of the file at path: a reader sees
	// the old file or the new one. The mode and owner of an old file are
	// kept. A holds of "" is no condition; any other is the SHA-256, in
	// lower-case hex, the file must have when it is replaced, and a file that
	// has another, or is not there, matches ErrFileChanged and is left as it
	// is.
	Replace(path string, data []byte, holds string) error
	// Append adds the bytes of data, as given, to the end of the file at path,
	// in one write. A file that was not there, absent until now, is made for
	// this account alone. A write that fails is an error.
	Append(path string, data []byte) error
	// Remove takes away the file at path, slash-separated. A file that is not
	// there, absent already, matches fs.ErrNotExist.
	Remove(path string) error
	// Done ends the run done: every file keeps the bytes the run left, and
	// none is put back. An end that cannot be written is an error, and the
	// change then takes only RollBack.
	Done() error
	// RollBack gives every file the run touched its old bytes back, takes away
	// the ones that were absent, and ends the run rolled back. Where a file
	// holds what the run never wrote, nothing is touched, the error matches
	// ErrFileChanged, the change is ended and the run stays open for Recover.
	RollBack() error
}
