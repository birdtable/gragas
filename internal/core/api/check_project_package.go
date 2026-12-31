package coreapi

import (
	"context"
	"errors"
	"path"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// packageChecks is a finding where the installed package l's lock names, in
// lockFile, is not the release the lock records. The judge is the lock's
// fingerprint: the package is held, file by file, to the files of the copy this
// run walked, and only where that walk gave the lock's fingerprint, so neither
// the cache nor the package speaks for itself. It is asked of the package
// whatever copy the release was read from: the project's own tools read the
// package, so a good copy in the releases cache does not mend a changed one.
// One that is there and could not be read whole was not shown to be the
// release, and is a finding as a changed one is. One that is not there is a kind
// of its own, which heldInstall fails or lists. A lock that names no package,
// and a pin of a folder, have none. Where the pin was bumped past the lock, the
// package may be the pin's release already, so the way out is the upgrade's, as
// upgrade-owed says it. A run that was stopped found nothing, and its error is
// the answer. The place and both versions are words a pull request can write, so
// each sentence goes through the names mask, as those on the agent files do.
func packageChecks(ctx context.Context, tree port.Tree, l project.Loaded, lockFile string, names *format.Names) ([]model.GateFinding, error) {
	own := ownRelease(l, l.Records.Lock)
	if own.Package == "" {
		return nil, nil
	}
	why := errNotTheLocks
	if l.Sum.Fingerprint != "" && l.Sum.Fingerprint == l.Records.Lock.First().Fingerprint {
		why = installedPackage{tree: tree, root: l.Root, at: own.Package}.differs(ctx, l.Sum.Files)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if why == nil {
		return nil, nil
	}
	kind, fix := model.GatePackageNotTaken, "install the package of release "+own.Version+" afresh, and change, add or take away no file of it by hand"
	if l.Bumped != "" {
		fix = "accept the upgrade plan to release " + l.Bumped + ", or set the pin back to " + own.Version + " and install the package of that release afresh"
	}
	if errors.Is(why, errNotThere) {
		kind, fix = model.GatePackageNotThere, "install the project's packages"
	}
	say := agentSay{names: names}
	return []model.GateFinding{gateFinding(kind, say.shown("package "+copyPath(own.Package)), path.Join(l.Folder, lockFile), 0,
		say.shown(packageReason(own.Package, why)), say.shown(fix))}, nil
}

// packageWarnings are status's words on the installed package: those of check's
// finding (packageChecks) and its way out, so the two never say otherwise.
func packageWarnings(ctx context.Context, tree port.Tree, l project.Loaded, lockFile string, names *format.Names) ([]model.StatusWarning, error) {
	found, err := packageChecks(ctx, tree, l, lockFile, names)
	out := make([]model.StatusWarning, 0, len(found))
	for _, f := range found {
		out = append(out, model.StatusWarning{Kind: model.WarnPackage, Msg: f.Msg + "; " + f.Fix})
	}
	return out, err
}
