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
	if err != nil || !write {
		return false, err
	}
	if err := w.Replace(root, file, data); err != nil {
		return false, fmt.Errorf("write %s: %w", file, err)
	}
	return true, nil
}
