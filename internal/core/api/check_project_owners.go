package coreapi

import (
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// ownerChecks reads the project's owners file against the bindings in force
// and returns the lines that hold. A line that holds nothing is said: as a
// finding where it asks for more than its binding gives, else as not checked.
func ownerChecks(repo fs.FS, l project.Loaded, bs []audit.Binding, tracked func() audit.TrackedFiles, named string, show func(string) string) (held []audit.Owned, findings []model.GateFinding, open []model.NotChecked) {
	if l.Records.Owners == nil {
		return nil, nil, nil
	}
	file := path.Join(l.Folder, named)
	held, refused := audit.PlaceOwners(l.Records.Owners.Owners, bs, l.Folder, tracked(), func(p string) bool { return linkedAt(repo, p) })
	for _, r := range refused {
		said := show(r.Line.Rule) + " (" + show(r.Line.Key) + "): the owner " + show(r.Line.At) + " holds nothing: " + r.Why
		if r.Finding {
			findings = append(findings, ruleFinding(r.Line.Rule, gateFinding(model.GateToolConfig, "owner "+show(r.Line.Rule)+" "+show(r.Line.Key), file, 0, said,
				"name the one file in "+file)))
			continue
		}
		open = append(open, model.NotChecked{Msg: said})
	}
	return held, findings, open
}

// linkedAt is whether p or a folder above it is a symbolic link, or cannot be
// looked at.
func linkedAt(repo fs.FS, p string) bool {
	for ; p != "."; p = path.Dir(p) {
		entries, err := fs.ReadDir(repo, path.Dir(p))
		if err != nil {
			return true
		}
		if slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == path.Base(p) && e.Type()&fs.ModeSymlink != 0 }) {
			return true
		}
	}
	return false
}
