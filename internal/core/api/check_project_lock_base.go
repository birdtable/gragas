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
// rulebook that lost its package's place since is a row (placeLost).
func lockBaseChecks(ctx context.Context, l project.Loaded, list NameList, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	now := l.Records.Lock
	if now.ReleaseVersion() == "" {
		return out
	}
	unchecked := func(why string) model.ProjectCheck {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether the lock's fingerprint changed since the merge base was not checked: " + maskName(list, why)})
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
	if was.Release != now.Release {
		return out
	}
	out.NotChecked = append(out.NotChecked, placeLost(list, file, was.Package, now.Package)...)
	if was.ReleaseVersion() != now.ReleaseVersion() || was.Fingerprint == now.Fingerprint {
		return out
	}
	out.Findings = append(out.Findings, gateFinding(model.GateLockChanged, "release "+now.ReleaseVersion(), file, 0,
		file+" holds release "+now.ReleaseVersion()+" to another fingerprint than at the merge base, and one release has one fingerprint",
		"put "+file+" back as it is at the merge base, or ask the rulebook's maintainer which fingerprint the release has"))
	return out
}
