package coreapi

import (
	"errors"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// copyChecks adds to out each copied preset the project has edited (S42): a
// copy the lock holds whose file, relative to the folder that holds .gragas/,
// no longer has the digest the lock holds for it as shipped, or is gone. The
// project owns the file, so the edit is a fidelity fact, never a refusal, and
// the run ends on it only when --fail-on names its kind. A copy that cannot
// be read for another reason is a row naming no tool. With no lock, there is
// nothing to judge. The copy is read and never written.
func copyChecks(tree port.Tree, l project.Loaded, out model.ProjectCheck) model.ProjectCheck {
	if l.Records.Lock == nil {
		return out
	}
	for _, c := range l.Records.Lock.Copied {
		file := path.Join(l.Folder, c.Name)
		data, err := tree.Read(l.Root, file)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			out.Findings = append(out.Findings, gateFinding(model.GateEditedCopy, "copied preset "+c.Name, file, 0,
				"edited copy: the copied preset the lock holds is gone", copyFix))
		case err != nil:
			out.NotChecked = append(out.NotChecked, model.NotChecked{
				Msg: "whether copied preset " + c.Name + " was edited was not checked: it cannot be read: " + err.Error()})
		case digest.Prefixed(data) != c.Digest:
			out.Findings = append(out.Findings, gateFinding(model.GateEditedCopy, "copied preset "+c.Name, file, 0,
				"edited copy: it differs from the copy as shipped, by the digest the lock holds", copyFix))
		}
	}
	return out
}

// copyFix is the fix of an edited copy: the project owns the file, so the
// edit may stay, and the upgrade plan shows it beside the shipped copies.
const copyFix = "the project owns this file: keep the edit, or put back the copy as shipped; " +
	"the upgrade plan shows a three-way diff of it"
