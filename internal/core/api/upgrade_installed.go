package coreapi

// The installed builds of the release an upgrade moves from.

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/plugins"
)

// installedBuild is one installed build of the release: the folder it lies in,
// relative to the project's root, and its version.
type installedBuild struct{ at, version string }

// installed are the installed builds of the release, found where the tools'
// plugins say one lies, old the release the lock holds: none when the project
// installs none. Every build is at one version, or the project has not settled
// which release it is moving to.
func (r upgradeRead) installed(ctx context.Context, old pinnedRelease) ([]installedBuild, error) {
	locates, _, err := installLocates(ctx, atRelease(r.p.Tree, old.held.Root, &old), r.ask.Plugins, old.book().Identity.Tested)
	if err != nil {
		if _, byPlugin := PluginNext(err); byPlugin || ctx.Err() != nil {
			return nil, err
		}
		return nil, notReadyUpgrade(toType("gragas plugin list"), "whether a build of %s is installed is not known: %v", r.l.Pin.Rulebook, err)
	}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err != nil {
		return nil, fmt.Errorf("read the project %s: %w", r.l.Root, err)
	}
	// a package's level line may name another rulebook of the pin than the one that moves
	l := r.l
	if r.several != nil {
		l = r.several.whole
	}
	units, _, _, err := projectUnits(ctx, r.p, repo, l, r.ask, nil)
	if err != nil {
		return nil, projectNotReady(err)
	}
	copies, refused := installedCopies(r.p.Tree, r.l.Root, units, locates)
	if len(refused) > 0 {
		return nil, refusedUpgrade(advise("install the release again with the project's package manager "+againLine), "%s", refused[0].Msg)
	}
	var out []installedBuild
	for _, c := range copies {
		version, err := plugins.BuildVersion(r.p.Tree, c.dir, c.name, c.npm)
		if err != nil {
			return nil, refusedUpgrade(advise("install the release again with the project's package manager "+againLine), "the installed build %s gives no version: %v", c.at, err)
		}
		out = append(out, installedBuild{c.at, version})
		if version != out[0].version {
			return nil, refusedUpgrade(advise("install the release at one version with the project's package manager "+againLine),
				"release %s is installed at %s, and release %s at %s: an upgrade moves the project to one release", out[0].version, out[0].at, version, c.at)
		}
	}
	return out, nil
}
