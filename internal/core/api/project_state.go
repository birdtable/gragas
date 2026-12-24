package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WriteState makes the state file at file, relative to root, a project's or a
// rulebook's, hold next, replacing it whole, and answers whether it wrote: a
// file that already says what next says is not touched, so its bytes and its
// time stay (project.StateWrite). A state file in a newer format is left as it
// is and is the *project.NewerFile.
func WriteState(tree port.Tree, w port.Writer, root model.Root, file string, next model.ProjectState) (bool, error) {
	current, err := tree.Read(root, file)
	present := !errors.Is(err, fs.ErrNotExist)
	if present && err != nil {
		return false, fmt.Errorf("read %s: %w", file, err)
	}
	data, write, err := project.StateWrite(file, current, present, next)
	if err != nil {
		return false, fmt.Errorf("plan the state file: %w", err)
	}
	if !write {
		return false, nil
	}
	if err := w.Replace(root, file, data); err != nil {
		return false, fmt.Errorf("write %s: %w", file, err)
	}
	return true, nil
}

// ProjectNames are the names of a project's files beside its pin, each
// slash-separated and relative to the folder that holds .gragas/, as the
// layer above gives them. An empty name is a file not read.
type ProjectNames struct {
	Lock, Waivers, Baselines, Checks, Layout, Owners, State string
	// Holds is where check writes how far the project holds its rules.
	Holds string
	// Manifest is a package's manifest, relative to the package's folder.
	Manifest string
}

// projectNotReady is err as ErrNotReady, with the words of err, when err is
// one project.Load or project.ReadRecords answers for a project it cannot go
// on from: a *project.NotReady, a *project.PinError, a *project.PinNotReady,
// a *project.FileError or a *project.NewerFile. Any other error is returned
// as it is.
func projectNotReady(err error) error {
	var nr *project.NotReady
	var pe *project.PinError
	var pn *project.PinNotReady
	var fe *project.FileError
	var nf *project.NewerFile
	if errors.As(err, &nr) || errors.As(err, &pe) || errors.As(err, &pn) || errors.As(err, &fe) || errors.As(err, &nf) {
		return &loadNotReady{err}
	}
	return err
}

// loadNotReady says what the project says and is ErrNotReady.
type loadNotReady struct{ err error }

func (e *loadNotReady) Error() string   { return e.err.Error() }
func (e *loadNotReady) Unwrap() []error { return []error{ErrNotReady, e.err} }
