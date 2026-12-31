package coreapi

import (
	"context"
	"path"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// lockBaseChecks finds a lock that holds the release and version it held at
// the merge base to another fingerprint. The pin states none, so a lock edited
// by hand agrees with everything else the project keeps. A lock of the same
// rulebook that lost its package's place since is a row (placeLost). The gragas
// row is compared whatever the release did (gragasMoved).
func lockBaseChecks(ctx context.Context, l project.Loaded, list NameList, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	now := l.Records.Lock
	if now.ReleaseVersion() == "" {
		return out
	}
	unchecked := func(why string) model.ProjectCheck {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether the lock's fingerprint or gragas row changed since the merge base was not checked: " + maskName(list, why)})
		return out
	}
	file := path.Join(l.Folder, project.LockPath)
	data, why, _, linked := fileAtBase(ctx, l, file, ask)
	switch {
	case linked != "":
		return unchecked(linked + " is a symbolic link at the merge base")
	case why != "":
		return unchecked(why)
	case data == nil:
		return out
	}
	was, err := project.ReadLockRecord(file, data)
	if err != nil {
		return unchecked(file + " at the merge base could not be read")
	}
	if why := gragasMoved(was.Gragas, now.Gragas); why != "" {
		out.Findings = append(out.Findings, gateFinding(model.GateLockChanged, "gragas "+was.Gragas.Version, file, 0,
			file+" "+why,
			"put the gragas row of "+file+" back as it is at the merge base"))
	}
	if was.Release != now.Release {
		return out
	}
	out.NotChecked = append(out.NotChecked, placeLost(list, file, was.Package, now.Package)...)
	if was.ReleaseVersion() == now.ReleaseVersion() {
		out.Findings = append(out.Findings, waitsAtBase(file, was.Waits, now.Waits)...)
	}
	if was.ReleaseVersion() != now.ReleaseVersion() || was.Fingerprint == now.Fingerprint {
		return out
	}
	out.Findings = append(out.Findings, gateFinding(model.GateLockChanged, "release "+now.ReleaseVersion(), file, 0,
		file+" holds release "+now.ReleaseVersion()+" to another fingerprint than at the merge base, and one release has one fingerprint",
		"put "+file+" back as it is at the merge base, or ask the rulebook's maintainer which fingerprint the release has"))
	return out
}

// gragasMoved is what a change of the lock's gragas row since was does that no
// run of gragas does, "" for none: init and upgrade never give a release other
// sums, and a development build never empties a filled row.
func gragasMoved(was, now model.LockGragas) string {
	switch {
	case was.Version == "":
		return ""
	case now.Version == "":
		return "names no gragas release, and at the merge base it holds gragas " + was.Version + ", so the printed CI lines have nothing to fetch"
	case now.Version == was.Version && now.Sums != was.Sums:
		return "holds gragas " + was.Version + " to other sums than at the merge base, and one release has one set of sums"
	}
	return ""
}
