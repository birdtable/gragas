package coreapi

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// packageFlag is init's flag that names an installed package.
const packageFlag = "--package"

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

// named is the package's name, "" for no package.
func (i *InitPackage) named() string {
	if i == nil {
		return ""
	}
	return i.Name
}

// Check judges the name a command gave, and reads nothing: a path or an address
// is no package's name. A command calls it before it reads the project.
func (i *InitPackage) Check() error {
	if !plugins.IsPackageName(i.named()) {
		return errors.New(packageFlag + " is the name of an installed package, as its package.json says it")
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
	at, err := findPackage(p.Tree, i.Root, "", i.Name)
	if at != "" || err != nil {
		return at, err
	}
	repo, err := p.Tree.FS(i.Root)
	if err != nil {
		return "", err
	}
	dirs, _, _, _, err := manifestDirs(ctx, p, repo, project.Loaded{Root: i.Root, PinPath: projectPinPath}, i.Files.Manifest, i.OpenHistory)
	if err != nil {
		return "", err
	}
	for _, dir := range dirs {
		if at, err = findPackage(p.Tree, i.Root, dir, i.Name); at != "" || err != nil {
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
			Msg:  packageFlag + " names " + i.Name + ", and no such package is installed in the project",
			Hint: "install the project's packages, or " + packageOut, Advice: true, Word: model.NotReady,
		}
	}
	return at, nil
}

// packageOut is the way on without the package.
const packageOut = "leave " + packageFlag + " out, and init fetches the release from its source"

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
		if _, err := release.Filled(ctx, p.Medium, want); errors.Is(err, port.ErrNotFetched) {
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
		hint := packageOut
		if at == "" {
			hint = "run gragas fetch --apply, which reads the release from its source"
		}
		return pinnedRelease{}, &release.Refusal{Msg: err.Error(), Hint: hint, Advice: true}
	}
	return got, err
}

// copied is the copy in the releases cache that an install filled with the
// release want names, filled now from the package at at where there is none.
func (i *InitPackage) copied(ctx context.Context, p port.Ports, want release.Want, at string) (model.Placed, error) {
	got, err := release.Filled(ctx, p.Medium, want)
	if err == nil {
		return got, nil
	}
	if at == "" || !errors.Is(err, port.ErrNotFetched) {
		return model.Placed{}, fmt.Errorf("look in the releases cache: %w", err)
	}
	got, err = i.installed(p, at).release(ctx, want)
	if ctx.Err() != nil {
		return model.Placed{}, ctx.Err()
	}
	if err != nil {
		return model.Placed{}, notTheRelease(at, want.Name+" "+want.Version, err)
	}
	return got, nil
}

// installed is the package at at.
func (i *InitPackage) installed(p port.Ports, at string) installedPackage {
	return installedPackage{tree: p.Tree, root: i.Root, at: at, fill: func(ctx context.Context, pkg model.Root, want release.Want) (model.Placed, error) {
		return release.Fill(ctx, p.Medium, p.Tree, pkg, want)
	}}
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

// packageTaken is what a plan of init says and writes of the named package.
type packageTaken struct {
	// at is the place for the lock, "" where the package is not taken.
	at string
	// left is the line that says why a named package is not taken.
	left string
}

// over is the package's place for a lock that named was before: the one taken,
// else was.
func (t packageTaken) over(was string) string {
	if t.at != "" {
		return t.at
	}
	return was
}

// reading is the release the form names, and f with its hash where the form
// gives none, and with what becomes of the package it names (taking).
func (f ProjectInit) reading(ctx context.Context, p port.Ports) (ProjectInit, pinnedRelease, error) {
	got, err := readRelease(ctx, p, f)
	if err != nil {
		return f, got, err
	}
	if f.ContentHash == "" {
		f.ContentHash = got.held.Hash
	}
	f, err = f.taking(ctx, p, got.held)
	return f, got, err
}

// taking is f with what becomes of the package it names beside the release got.
// The package's place is written only once its files were held to the release's
// own list, a fetched copy's too: a copy that was filled before says nothing of
// what is installed now. Where no tag states the release's fingerprint the
// package is not taken.
func (f ProjectInit) taking(ctx context.Context, p port.Ports, got release.Fetched) (ProjectInit, error) {
	if f.Installed.named() == "" {
		return f, nil
	}
	at, err := f.Installed.place(ctx, p)
	if err != nil {
		return f, err
	}
	stated, err := release.TagStates(got.Tag, f.Rulebook, f.Version)
	if err != nil {
		return f, fmt.Errorf("read what the release's tag states: %w", err)
	}
	if stated == "" {
		why := "its tag states no fingerprint"
		if got.Tag.Folder {
			why = "its source is a versions folder, which has no tag to state its fingerprint"
		}
		f.taken.left = "the installed package at " + copyPath(at) + " is not taken: " + why
		return f, nil
	}
	if err := f.Installed.installed(p, at).differs(ctx, digestsOf(got)); err != nil {
		if ctx.Err() != nil {
			return f, ctx.Err()
		}
		return f, notTheRelease(at, f.Rulebook+" "+f.Version, err)
	}
	f.taken.at = at
	return f, nil
}

// digestsOf is the files of got, each path with its digest, as a package is
// compared with them.
func digestsOf(got release.Fetched) map[string]string {
	held := make(map[string]string, len(got.List.Files))
	for _, e := range got.List.Files {
		held[e.Path] = e.Digest
	}
	return held
}

// readFrom is where a plan says the release got was read from.
func (f ProjectInit) readFrom(got release.Fetched) string {
	switch {
	case !got.Filled:
		return "fetched from " + f.Source
	case f.taken.at != "":
		return "taken from the installed package at " + copyPath(f.taken.at) + ", and not fetched from " + f.Source + ","
	}
	return "read from the copy an installed package filled, and not fetched from " + f.Source + ","
}

// takenLines is what a plan says of the named package beside where the release
// was read from: why it is not taken, or that a fetched release's lock names it.
func (f ProjectInit) takenLines(got release.Fetched) []string {
	switch {
	case f.taken.left != "":
		return []string{f.taken.left}
	case f.taken.at != "" && !got.Filled:
		return []string{"the lock names the installed package at " + copyPath(f.taken.at) + ", which holds the same files"}
	}
	return nil
}
