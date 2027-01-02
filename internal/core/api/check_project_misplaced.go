package coreapi

import (
	"path"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// misplaced is a finding for each row of the lock's tool files that lies below
// .gragas/presets in no tool's folder, whatever the file's bytes: no release
// places a file there, so no other check holds it to one. others are the rows
// left, so a file has one finding.
func misplaced(dir string, files []model.LockFile) (others []model.LockFile, found []model.GateFinding) {
	for _, f := range files {
		if !project.Misplaced(f.Path) {
			others = append(others, f)
			continue
		}
		at := path.Join(dir, f.Path)
		said := copyPath(at)
		found = append(found, gateFinding(model.GateInstalledFileDiffers, "file "+said, at, 0,
			"the lock holds "+said+", and gragas places no file there",
			"take its row out of the lock, and take the file away or move it to a place of the project's own"))
	}
	return others, found
}
