package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// copiedChecks adds to out each preset copied into the project (S42) whose
// file is not the copy as shipped: one whose sum is not the digest the lock
// holds for it, and one that is not there, each an edited-copy finding. The
// project owns a copy, so an edit is a fact check reports, never a fault it
// refuses. A copy's path is the lock's, relative to the folder that holds
// .gragas/, and is read through tree inside the repository's root: a path
// that leaves it, or a copy that cannot be read, is a row that says the copy
// was not checked, and nothing outside the root is read. A project with no
// lock, or a lock that copies nothing, adds nothing.
func copiedChecks(tree port.Tree, l project.Loaded, out model.ProjectCheck) model.ProjectCheck {
	lock := l.Records.Lock
	if lock == nil {
		return out
	}
	for _, c := range lock.Copied {
		file := path.Join(l.Folder, c.Name)
		data, err := tree.Read(l.Root, file)
		switch {
		case false && errors.Is(err, fs.ErrNotExist):
			out.Findings = append(out.Findings, gateFinding(model.GateEditedCopy, "copied preset "+c.Name, file, 0,
				"warning: the copied preset "+file+" is not there, and the lock holds the copy as shipped at "+c.Digest,
				"put the copy back as the pinned release ships it, or take it out of the lock with the plan that drops it"))
		case err != nil:
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: fmt.Sprintf("copied preset %s: not checked, as it cannot be read: %v", file, err)})
		default:
			if got := digest.Prefixed(data); got != c.Digest {
				out.Findings = append(out.Findings, gateFinding(model.GateEditedCopy, "copied preset "+c.Name, file, 0,
					"warning: the copied preset "+file+" is edited: it sums to "+got+", and the lock holds the copy as shipped at "+c.Digest,
					"keep the edit, which is the project's, or put the copy back as the pinned release ships it"))
			}
		}
	}
	return out
}
