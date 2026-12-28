package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// looking is the medium one release of a project is shown through. Its Held is
// the one order the release is then looked for in: the copy fetched from the
// source, the copy filled before, and the project's own installed package,
// which fills one. A copy that is found is answered as it is found, and the
// reader that asked holds it to its fingerprint: one that is refused is never
// passed over for the next. Every other answer is the medium's own.
type looking struct {
	port.Medium
	tree port.Tree
	// at is the release, the fingerprint the project has recorded for it and
	// the place its lock names. Another release is not looked for past the
	// medium's own Held.
	at model.ProjectRelease
	// say is the request's (release.Want.Say).
	say func(word string) string
}

// readersOf is what a project's release is read through, over p: the copy
// fetched from its source and no other. Only that copy says that the source has
// the release. What is filled from an installed package has the fingerprint the
// pin and the lock give, and a pull request can write both, so nothing is
// judged or run by it, and no project is changed by it, but for check, which
// has readers of its own that first ask who vouches for it (checkReaders).
func readersOf(p port.Ports) port.Readers {
	return port.Readers{Medium: p.Medium, Remote: p.Remote}
}

// furtherReaders is readersOf for a command that only shows what a release says
// (ProjectAsk.further): where there is no fetched copy it looks on, as looking
// says. say hides what the request's names list holds before a message cuts it.
// Where a caller has none, no message says the source or the version.
func furtherReaders(p port.Ports, say func(word string) string) port.Readers {
	if say == nil {
		say = func(string) string { return "(not shown)" }
	}
	return port.Readers{Medium: p.Medium, Remote: p.Remote, For: func(at model.ProjectRelease) port.Medium {
		return looking{Medium: p.Medium, tree: p.Tree, at: at, say: say}
	}}
}

// ownRelease is the entry of the project l for the release its pin names, with
// the place lock names; the zero value for a pin of a folder.
func ownRelease(l project.Loaded, lock *model.LockRecord) model.ProjectRelease {
	for _, at := range project.Rulebooks(l.Root, l.Pin, lock) {
		if at.Rulebook == l.Pin.Rulebook {
			return at
		}
	}
	return model.ProjectRelease{}
}

// Held answers the copy of the release, in the order looking says. A release
// with no recorded fingerprint, or with one in no form read, is found by the
// medium's own Held alone: nothing would hold what a package gives.
func (m looking) Held(ctx context.Context, from, version string) (model.Placed, error) {
	got, err := m.Medium.Held(ctx, from, version)
	if !errors.Is(err, port.ErrNotFetched) || from != m.at.Source || version != m.at.Version {
		return got, err
	}
	want := release.Want{Source: from, Version: version, ContentHash: m.at.Fingerprint, Name: m.at.Rulebook, Say: m.say, NeedHash: true}
	if release.WantForm(want) != nil {
		return got, err
	}
	filled, unfilled := release.Filled(ctx, m.Medium, want)
	if unfilled == nil {
		return filled, nil
	} else if !errors.Is(unfilled, port.ErrNotFetched) {
		return model.Placed{}, fmt.Errorf("look in the releases cache: %w", unfilled)
	}
	if m.at.Package == "" {
		return got, err
	}
	filled, why := installedPackage{tree: m.tree, root: m.at.Root, at: m.at.Package,
		fill: func(ctx context.Context, pkg model.Root, want release.Want) (model.Placed, error) {
			return release.Fill(ctx, m.Medium, m.tree, pkg, want)
		}}.release(ctx, want)
	if ctx.Err() != nil {
		return model.Placed{}, ctx.Err()
	}
	if why != nil {
		return model.Placed{}, &packageLeft{err: err, why: why, at: m.at.Package}
	}
	return filled, nil
}

// lookedUp is the copy looking holds of the release want names, for a caller
// that has its hash and says who confirmed it. at is the place of the installed
// package in root that may fill it, given only once the source's tag stated the
// hash, and "" before that: a package fills nothing until its release is known.
// A hash that is empty or in no form is refused here, since Held answers it as
// a release that is not fetched, which leads a reader to the source.
func lookedUp(ctx context.Context, p port.Ports, want release.Want, root model.Root, at string) (model.Placed, error) {
	want.NeedHash = true
	if err := release.WantForm(want); err != nil {
		return model.Placed{}, fmt.Errorf("look in the releases cache: %w", err)
	}
	return looking{Medium: p.Medium, tree: p.Tree, say: want.Say, at: model.ProjectRelease{
		Root: root, Rulebook: want.Name, Source: want.Source, Version: want.Version, Fingerprint: want.ContentHash, Package: at,
	}}.Held(ctx, want.Source, want.Version)
}

// packageLeft is a release that no copy was found of, with why the installed
// package was not taken for it. It is a release not fetched and nothing else:
// why is said and never unwrapped, so a package that was refused does not make
// the release a refused one.
type packageLeft struct {
	err, why error
	// at is the place the lock names for the package.
	at string
}

func (e *packageLeft) Error() string { return e.err.Error() + "; " + e.PackageLeft() }

func (e *packageLeft) Unwrap() error { return e.err }

// PackageLeft is why the package was not taken, as project.PackageLeft hands it
// to a command that is not ready.
func (e *packageLeft) PackageLeft() string { return packageReason(e.at, e.why) }

// sourceUnasked is what explain and query say of a release they read from the
// installed package. It names no fetch: one asks for the release the pin names,
// which is another than the one shown where the pin is past the lock.
const sourceUnasked = "the source: not asked whether it has this release, which was read from the installed package"
