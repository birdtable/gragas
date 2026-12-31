package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// installedFlag is init's flag that names an installed package.
const installedFlag = "--installed"

// InitPackage is the installed package one run of init may take its release
// from, and what the source said of the release in that run. A command makes
// one and gives it to every form it builds, so the source is asked for a tag
// once, however often the release is read.
type InitPackage struct {
	// Name is the package the command names, "" for none.
	Name string
	// Root is the project's folder, which no package is taken from outside of.
	Root model.Root
	// Files and OpenHistory are how the project's units are found, as in
	// ProjectInit.
	Files       ProjectNames
	OpenHistory func() (port.History, error)

	mu   sync.Mutex
	told map[tagAsk]tagVouch
}

// tagAsk is one ask of a tag: the release, and the hash that was given for it.
type tagAsk struct{ source, rulebook, version, hash string }

// tagVouch is what release.VouchTag answered.
type tagVouch struct {
	vouch release.Vouch
	err   error
}

// split is the flag's two parts: the rulebook it names the package for, "" where
// it names none, and the package's name. NAME=PACKAGE names both, as a project
// of several rulebooks must.
func (i *InitPackage) split() (rulebook, name string, parted bool) {
	if i == nil {
		return "", "", false
	}
	if before, after, ok := strings.Cut(i.Name, "="); ok {
		return before, after, true
	}
	return "", i.Name, false
}

// named is the package's name, "" for no package.
func (i *InitPackage) named() string {
	_, name, _ := i.split()
	return name
}

// given says whether the command names a package, in a form that reads or not.
func (i *InitPackage) given() bool { return i != nil && i.Name != "" }

// takes says whether the release of rulebook may be taken from the package.
func (i *InitPackage) takes(rulebook string) bool {
	book, name, _ := i.split()
	return name != "" && (book == "" || book == rulebook)
}

// Check judges the name a command gave, and reads nothing: a path or an address
// is no package's name. A command calls it before it reads the project.
func (i *InitPackage) Check() error {
	if book, name, parted := i.split(); parted && book == "" || !plugins.IsPackageName(name) {
		return errors.New(installedFlag + " is the name of an installed package, as its package.json says it")
	}
	return nil
}

// vouched is release.VouchTag of want, asked once. An answer that states a hash
// is the answer for that hash too, since the form holds it from then on. One the
// caller's own end cut short is not kept.
func (i *InitPackage) vouched(ctx context.Context, medium port.Medium, want release.Want) (release.Vouch, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	ask := tagAsk{want.Source, want.Name, want.Version, want.ContentHash}
	if told, ok := i.told[ask]; ok {
		return told.vouch, told.err
	}
	var told tagVouch
	told.vouch, told.err = release.VouchTag(ctx, medium, want)
	if ctx.Err() != nil {
		return release.Vouch{}, ctx.Err()
	}
	if i.told == nil {
		i.told = map[tagAsk]tagVouch{}
	}
	i.told[ask] = told
	if told.err == nil && told.vouch.Hash != "" {
		ask.hash = told.vouch.Hash
		i.told[ask] = told
	}
	return told.vouch, told.err
}

// find is the place of the named package: the root's, else that of the first
// unit in path order that has one.
func (i *InitPackage) find(ctx context.Context, p port.Ports) (string, error) {
	at, err := findPackage(p.Tree, i.Root, "", i.named())
	if at != "" || err != nil {
		return at, err
	}
	repo, err := p.Tree.FS(i.Root)
	if err != nil {
		return "", err
	}
	dirs, _, _, _, err := manifestDirs(ctx, p, repo, project.Loaded{Root: i.Root, PinPath: projectPinPath, Untagged: true}, i.Files.Manifest, ProjectAsk{OpenHistory: i.OpenHistory})
	if err != nil {
		return "", err
	}
	for _, dir := range dirs {
		if at, err = findPackage(p.Tree, i.Root, dir, i.named()); at != "" || err != nil {
			return at, err
		}
	}
	return "", nil
}

// place is find, a package that is not installed or not usable an end of the run.
func (i *InitPackage) place(ctx context.Context, p port.Ports) (string, error) {
	at, err := i.find(ctx, p)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case err != nil:
		return "", &release.Refusal{Msg: err.Error(), Hint: packageOut, Advice: true}
	case at == "":
		return "", &release.Refusal{
			Msg:  installedFlag + " names " + i.named() + ", and no such package is installed in the project",
			Hint: "install the project's packages, or " + packageOut, Advice: true, Word: model.NotReady,
		}
	}
	return at, nil
}

// packageOut is the way on without the package.
const packageOut = "leave " + installedFlag + " out, and init fetches the release from its source"

// read is the release pin names for init, by readPinned. The copy fetched from
// the source comes first, as for every reader. Without one, the named package is
// taken, once the source's own tag states the fingerprint it is held to
// (release.VouchTag); where nothing vouches for a package, the release is
// fetched. A command that names no package takes only a copy an install filled
// before, and only for a release the lock holds, which locked says.
//
// Once a tag vouched, no end of the read leads on to the source: a package that
// is not the release is a refusal, and never passed over in silence.
func (i *InitPackage) read(ctx context.Context, p port.Ports, rs Releases, pin pinned, locked bool) (pinnedRelease, error) {
	name := i.named()
	if !i.takes(pin.rulebook) {
		name = ""
	}
	if name == "" && !locked || rs.Cache == "" || !rs.Fetch {
		return readPinned(ctx, p, rs, pin)
	}
	var at string
	if name != "" {
		var err error
		if at, err = i.place(ctx, p); err != nil {
			return pinnedRelease{}, err
		}
	}
	pin.say = rs.Say
	want := pin.want()
	if pin.formRefused(rs.Again) != nil {
		return readPinned(ctx, p, rs, pin)
	}
	if _, err := p.Medium.Held(ctx, want.Source, want.Version); !errors.Is(err, port.ErrNotFetched) {
		return readPinned(ctx, p, rs, pin)
	}
	if name == "" {
		// The hash is the project's own and no tag has confirmed it yet, so this
		// only asks whether a copy is there: no package is named to fill one.
		if _, err := lookedUp(ctx, p, want, "", ""); errors.Is(err, port.ErrNotFetched) {
			return readPinned(ctx, p, rs, pin)
		}
	}
	if i == nil {
		i = &InitPackage{}
	}
	vouch, err := i.vouched(ctx, p.Medium, want)
	if err != nil {
		return pinnedRelease{}, unvouched(ctx, err, pin, rs)
	}
	if vouch.Hash == "" {
		return readPinned(ctx, p, rs, pin)
	}
	want.ContentHash, want.NeedHash = vouch.Hash, true
	copied, err := i.copied(ctx, p, want, at)
	if err != nil {
		return pinnedRelease{}, err
	}
	copied.Info = vouch.Tag
	pin.hash, pin.through = vouch.Hash, copyOf{Medium: p.Medium, copied: copied}
	rs.Fetch = false
	got, err := readPinned(ctx, p, rs, pin)
	if ref, ok := errors.AsType[*release.Refused](err); ok && (ref.Cause == release.HashMismatch || ref.Cause == release.FileChanged) {
		return pinnedRelease{}, copyRefused(err, at)
	}
	return got, err
}

// copyRefused is err of a release read from a package's copy, with the way
// on: at is where the package was, "" for a copy already there.
func copyRefused(err error, at string) *release.Refusal {
	hint := packageOut
	if at == "" {
		hint = "run gragas fetch --apply, which reads the release from its source"
	}
	return &release.Refusal{Msg: err.Error(), Hint: hint, Advice: true}
}

// copied is the copy in the releases cache of the release want names, as
// looking finds it, filled now from the package at at where there is none. The
// hash of want is the one the source's tag stated (vouched). A package that is
// not the release is a refusal, and never a release that is not fetched, which
// would lead on to the source.
func (i *InitPackage) copied(ctx context.Context, p port.Ports, want release.Want, at string) (model.Placed, error) {
	got, err := lookedUp(ctx, p, want, i.Root, at)
	if left, ok := errors.AsType[*packageLeft](err); ok {
		return model.Placed{}, notTheRelease(at, want.Name+" "+want.Version, left.why)
	}
	if errors.Is(err, port.ErrNotFetched) {
		return model.Placed{}, fmt.Errorf("look in the releases cache: %w", err)
	}
	return got, err
}

// installed is the package at at, to compare: it fills nothing.
func (i *InitPackage) installed(p port.Ports, at string) installedPackage {
	return installedPackage{tree: p.Tree, root: i.Root, at: at}
}

// notTheRelease is the refusal of the package at at in place of the release
// named, for why.
func notTheRelease(at, named string, why error) error {
	return &release.Refusal{Msg: wrongPackage(at, named, why), Hint: "install the package of the release again, or " + packageOut, Advice: true}
}

// wrongPackage says that the package at at is not taken for the release named,
// for why.
func wrongPackage(at, named string, why error) string {
	if errors.Is(why, port.ErrOtherFiles) {
		return "the installed package at " + copyPath(at) + " is not taken: its files are not those of release " + named
	}
	return packageReason(at, why)
}

// unvouched is the end of a run whose release's tag was asked and vouched for
// nothing, for err: a refusal in the words of every refused release, and
// anything else, a source not reached above all, not ready. No lock is made
// without the commit the source names.
func unvouched(ctx context.Context, err error, pin pinned, rs Releases) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if _, ok := errors.AsType[*release.Refused](err); ok {
		return pin.unread(err, rs.Again)
	}
	why := err.Error()
	if rs.Say != nil {
		why = rs.Say(why) // git's reason can quote the source's address
	}
	return &release.Refusal{
		Msg:  "release " + pin.name() + " is not read: its source has to say which files it holds, and did not: " + why,
		Hint: "run this again once the source answers", Advice: true, Word: model.NotReady,
	}
}

// copyOf is the medium that answers the one copy a tag vouched for.
type copyOf struct {
	port.Medium
	copied model.Placed
}

// Held is the copy.
func (m copyOf) Held(context.Context, string, string) (model.Placed, error) { return m.copied, nil }
