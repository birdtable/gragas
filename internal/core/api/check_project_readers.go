package coreapi

import (
	"context"
	"errors"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkReaders is what check reads the release of the project around start
// through, and no other command. The copy fetched from the source comes first,
// as for every reader. Where there is none, a copy filled from the project's
// installed package is taken on one of two roads, chosen before one is looked
// for:
//
//   - the pin and the lock name the release the merge base does
//     (sameReleaseAtBase): the base branch took that fingerprint, so the source
//     is not asked;
//   - they do not, or that is not known: a pull request can write both, so the
//     source's own tag has to state the fingerprint first (release.ConfirmTag),
//     for each version by itself.
//
// Either way the copy in the releases cache is what is judged and run, once its
// tree has the fingerprint the project records. Neither road approves a plugin,
// and nothing is kept that says a release was confirmed.
func checkReaders(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) port.Readers {
	road := &checkRoad{told: map[model.ProjectRelease]tagTold{}, same: sync.OnceValue(func() bool {
		l, err := loadPin(p, ask.NamesFile, start, pinFile)
		return err == nil && sameReleaseAtBase(ctx, p, l, ask)
	})}
	past := furtherReaders(p, SayBeforeCut(p.Owned, ask.NamesFile))
	return port.Readers{Medium: p.Medium, Remote: p.Remote, For: func(at model.ProjectRelease) port.Medium {
		return confirming{Medium: p.Medium, tree: p.Tree, past: past.For(at), at: at, say: SayBeforeCut(p.Owned, ask.NamesFile), road: road}
	}}
}

// checkRoad is what one check knows of its project's release: whether the merge
// base names it too, and what the source said of each version it was asked for.
type checkRoad struct {
	same func() bool
	mu   sync.Mutex
	told map[model.ProjectRelease]tagTold
}

// tagTold is what release.ConfirmTag answered for one release.
type tagTold struct {
	info model.TagInfo
	err  error
}

// confirmed is release.ConfirmTag of the release at, asked once in a run. The
// answer is kept by all that names the release, its fingerprint too, so one
// version's never serves for another's.
func (r *checkRoad) confirmed(ctx context.Context, medium port.Medium, at model.ProjectRelease, want release.Want) (model.TagInfo, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	told, asked := r.told[at]
	if !asked {
		told.info, told.err = release.ConfirmTag(ctx, medium, want)
		if ctx.Err() == nil {
			r.told[at] = told
		}
	}
	return told.info, told.err
}

// confirming is the medium check reads the release at through (checkReaders).
type confirming struct {
	port.Medium
	// past looks on, past the fetched copy, as looking says.
	past port.Medium
	tree port.Tree
	at   model.ProjectRelease
	say  func(word string) string
	road *checkRoad
}

// Held answers the copy of the release by the order and the roads checkReaders
// says. A copy the source confirmed holds what its tag says, so a tag that
// moved is seen as it is for a fetched one.
func (m confirming) Held(ctx context.Context, from, version string) (model.Placed, error) {
	got, err := m.Medium.Held(ctx, from, version)
	if !errors.Is(err, port.ErrNotFetched) || from != m.at.Source || version != m.at.Version {
		return got, err
	}
	if m.road.same() {
		return m.past.Held(ctx, from, version)
	}
	want := release.Want{Source: from, Version: version, ContentHash: m.at.Fingerprint, Name: m.at.Rulebook, Say: m.say, NeedHash: true}
	if release.WantForm(want) != nil {
		return got, err
	}
	if (installedPackage{tree: m.tree, root: m.at.Root, at: m.at.Package}).gone() {
		// with no package and no filled copy there is nothing to confirm, and
		// with no package past fills none
		if _, none := m.past.Held(ctx, from, version); errors.Is(none, port.ErrNotFetched) {
			return model.Placed{}, none
		}
	}
	info, why := m.road.confirmed(ctx, m.Medium, m.at, want)
	if ctx.Err() != nil {
		return model.Placed{}, ctx.Err()
	}
	if why != nil {
		return model.Placed{}, &unconfirmed{err: err, why: why, say: m.say}
	}
	placed, err := m.past.Held(ctx, from, version)
	if err == nil && placed.Filled {
		placed.Info = info
	}
	return placed, err
}

// unconfirmed is a release that no fetched copy was found of, and that its
// source did not confirm. As packageLeft is, it is a release not fetched and
// nothing else: why is said and never unwrapped.
type unconfirmed struct {
	err, why error
	say      func(word string) string
}

func (e *unconfirmed) Error() string { return e.err.Error() + "; " + e.PackageLeft() }

func (e *unconfirmed) Unwrap() error { return e.err }

// PackageLeft is why the package was not taken, as project.PackageLeft hands it
// to a command that is not ready.
func (e *unconfirmed) PackageLeft() string {
	why := e.say(e.why.Error()) // git's reason can quote the source's address
	if r, ok := errors.AsType[*release.Refused](e.why); ok {
		if said, whole := r.Masked(e.say); whole {
			why = said
		}
		why = "refused (" + string(r.Cause) + "): " + why
	}
	return "the installed package is not taken: the pin and the lock are not known to name the merge base's release, so its source has to confirm it, and did not: " + why
}

// openedThrough is p and ask for a check that reads through rd: a pinned
// release's plugins are read from the copy rd finds. Each is still held to its
// digest in the lock and to this machine's approval as it is opened. It is
// opened once in the check: bundledPlugins goes past the OpenOnce of the plugins
// ask came with. p's own bundles are left as they are, for every other command.
func openedThrough(p port.Ports, ask ProjectAsk, rd port.Readers) (port.Ports, ProjectAsk) {
	ask.through = &rd
	b, ok := p.Bundles.(*PinnedBundles)
	if !ok {
		return p, ask
	}
	p.Bundles = b.through(rd)
	// with no root ask reads no tool (AuditPlugins), and it stays so
	if ask.Plugins.Root != "" {
		ask.Plugins.Bundles = p.Bundles
		ask.Plugins.Plugins = OpenOnce(LockedPlugins{Plugins: bundledPlugins{ask.Plugins.Plugins, p.Bundles}, Bundles: p.Bundles, Trust: p.Trust})
	}
	return p, ask
}

// bundledPlugins is Plugins that lists and opens the plugins of bundles.
type bundledPlugins struct {
	port.Plugins
	bundles port.Bundles
}

func (b bundledPlugins) List(ctx context.Context, root string) ([]model.PluginRef, error) {
	return b.bundles.List(ctx, root)
}

func (b bundledPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	return b.OpenFrom(ctx, b.bundles, root, ref)
}

// foundThrough is the medium the release l holds is read through: rd's for the
// project's own entry, nil where rd makes none, which is the fetched copy alone.
func foundThrough(rd port.Readers, l project.Loaded) port.Medium {
	if rd.For == nil {
		return nil
	}
	return rd.For(ownRelease(l, l.Records.Lock))
}
