package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pin is the pin this form writes.
func (f ProjectInit) pin() model.Pin {
	pin := f.unanswered()
	if f.answered != nil {
		pin.Prefer, pin.Changes = f.answered.Prefer, f.answered.Changes
	}
	return pin
}

// unanswered is pin with no answer for the rulebooks written into it.
func (f ProjectInit) unanswered() model.Pin {
	if f.kept {
		return f.code.on(f.keeps)
	}
	if f.moved != nil {
		// the pin as it was read but for its parts' tags and the publishers
		// this yes adds, so that nothing it holds is dropped by a move
		pin := *f.moved
		pin.Tags = f.tags()
		return f.code.on(pin)
	}
	pin := model.Pin{Rulebook: f.Rulebook, Source: f.Source, Tags: f.tags(), Version: f.Version, Places: f.Places, Publishers: f.code.publishersOf(0)}
	for i, m := range f.More {
		pin.More = append(pin.More, model.PinEntry{Rulebook: m.Rulebook, Source: m.Source, Version: m.Version, Publishers: f.code.publishersOf(i + 1)})
	}
	if f.replaced != nil {
		// a pin replaced keeps what the project named about itself
		pin.Own, pin.Name, pin.Private, pin.Require = f.replaced.Own, f.replaced.Name, f.replaced.Private, f.replaced.Require
		if pin.Places == nil {
			pin.Places = f.replaced.Places
		}
		// the lines that stay, which the file keeps as they stand, so that init
		// builds with the pin it writes
		stays := f.linesThat(false)
		pin.Changes, pin.Levels, pin.Skips = stays.Changes, stays.Levels, stays.Skips
		pin.NotOurRenderings, pin.Same = f.replaced.NotOurRenderings, f.replaced.Same
		// an entry that stays keeps what it takes
		for i, e := range f.replaced.Entries() {
			switch {
			case i < len(f.replacedWhy) && f.replacedWhy[i] != "":
			case i == 0:
				pin.Take = e.Take
			default:
				pin.More[i-1].Take = e.Take
			}
		}
	}
	return pin
}

// private is whether the pin the project has says private.
func (f ProjectInit) private() bool {
	return f.kept && f.keeps.Private || f.moved != nil && f.moved.Private || f.replaced != nil && f.replaced.Private
}

// projectInitFiles are the files the project form makes a project of: the pin,
// the lock, the state file and the history its yes is appended to. Beside them
// it writes the files the release places (placeScope), and no other.
func projectInitFiles() []string {
	return []string{projectPinPath, projectLockPath, projectStatePath, format.ProjectHistoryFile}
}

// problem is the first thing wrong with the form, "" when there is none, as
// the flag that answers it.
func (f ProjectInit) problem() string {
	if p := f.releaseProblem(); p != "" {
		return p
	}
	if len(f.Parts) == 0 {
		return "name at least one part with --tags, as part:go"
	}
	return ""
}

// releaseProblem is the first thing wrong with the answers that name the
// release, as problem says it, "" when there is none.
func (f ProjectInit) releaseProblem() string {
	if len(f.More) == 0 {
		if why := f.oneReleaseProblem(); why != "" {
			return why
		}
		return f.installedProblem()
	}
	named := map[string]bool{}
	for _, v := range f.each() {
		if why := v.oneReleaseProblem(); why != "" {
			return why
		}
		if named[v.Rulebook] {
			return "the rulebook " + v.Rulebook + " is named twice, and a project follows one release of each"
		}
		named[v.Rulebook] = true
	}
	return f.installedProblem()
}

// installedProblem is what is wrong with which rulebook the package is named
// for, "" when nothing is. It is not guessed from the package.
func (f ProjectInit) installedProblem() string {
	book, name, _ := f.Installed.split()
	switch {
	case name == "":
		return ""
	case book == "" && len(f.More) > 0:
		return installedFlag + " names no rulebook, and the command names " + f.named() + ": write it as " + installedFlag + " NAME=PACKAGE"
	case book != "" && !slices.ContainsFunc(f.each(), func(v ProjectInit) bool { return v.Rulebook == book }):
		return installedFlag + " names the rulebook " + book + ", and the command names " + f.named()
	}
	return ""
}

// named are the rulebooks the form names.
func (f ProjectInit) named() string {
	names := []string{}
	for _, v := range f.each() {
		names = append(names, v.Rulebook)
	}
	return strings.Join(names, ", ")
}

// oneReleaseProblem is releaseProblem of a form that names one rulebook.
func (f ProjectInit) oneReleaseProblem() string {
	switch {
	case strings.TrimSpace(f.Rulebook) == "":
		return "name the rulebook with --rulebook"
	case f.Source == "":
		return "say where the release is fetched from with --from"
	case !model.VersionWhole(f.Version):
		return "--version is a release, major.minor.patch with no v, as 1.0.0"
	case f.ContentHash != "" && !strings.HasPrefix(f.ContentHash, release.TreeHash):
		return "--content-hash is the sum of the release's tree, t2: and 64 hex digits: a pin holds no other"
	}
	if f.Installed.given() {
		if err := f.Installed.Check(); err != nil {
			return err.Error()
		}
	}
	return ""
}

// CheckRelease judges the answers that name the release alone, as Check does
// and before the parts are chosen: a question that reads the release is asked
// only once they hold.
func (f ProjectInit) CheckRelease(p port.Ports) error {
	if problem := f.releaseProblem(); problem != "" {
		return errors.New(problem)
	}
	if len(f.Parts) == 0 {
		// a pin names a part: a stand-in, as no part is chosen yet
		f.Parts = []string{"any"}
	}
	return f.checkPin(p)
}

// CheckSource judges the source as CheckRelease does and before the version is
// known: a source is asked for its versions only once it holds. The rulebook
// may be asked for later, so one not given yet is no fault here.
func (f ProjectInit) CheckSource(p port.Ports) error {
	if strings.TrimSpace(f.Rulebook) == "" {
		f.Rulebook = "any"
	}
	f.Version = "1.0.0"
	return f.CheckRelease(p)
}

// Check judges the form as InitProject does, and writes and fetches nothing: a
// flag that is wrong is named, and the pin the form would write is read as a pin
// file is, so a source that holds a secret is refused. A command calls it
// before it makes any line from its arguments, as a line quotes the source.
func (f ProjectInit) Check(p port.Ports) error {
	if problem := f.problem(); problem != "" {
		return errors.New(problem)
	}
	return f.checkPin(p)
}

// checkPin reads the pin the form would write as a pin file is read.
func (f ProjectInit) checkPin(p port.Ports) error {
	// a tag of no dimension is one no release declares: unknownNames refuses it,
	// with the declared ones that come nearest, once the release is read
	shaped := f
	shaped.Others = slices.DeleteFunc(slices.Clone(f.Others), func(tag string) bool { return !strings.Contains(tag, ":") })
	pin, err := project.RenderPin(shaped.pin())
	if err != nil {
		return fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	if _, err := project.ParsePin(p.FileNames, projectPinPath, pin); err != nil {
		return fmt.Errorf("the pin this form would write is refused: %w", err)
	}
	// the pin states no hash, so a typed one is judged here, before any fetch
	for _, v := range f.each() {
		v.say = f.say
		if err := v.hashForm(p); err != nil {
			return err
		}
	}
	return nil
}

// hashForm judges the form of a typed hash of the one rulebook f names.
func (f ProjectInit) hashForm(p port.Ports) error {
	if f.ContentHash == "" || f.Source == "" {
		return nil
	}
	// a caller with no names file at hand gives the form its say. Else a names
	// list that cannot be read ends this only where there is a refusal to say:
	// without one, the plan says the list is unread
	say, unread := f.say, error(nil)
	if say == nil {
		say, unread = planWords(p.Owned, f.NamesFile)
	}
	if unread != nil {
		say = func(string) string { return "" }
	}
	switch err := release.WantForm(release.Want{Source: f.Source, Version: "1.0.0", ContentHash: f.ContentHash, Field: contentHashFlag, Say: say}); {
	case err == nil:
		return nil
	case unread != nil:
		return unread
	default:
		// the refusal holds each word whole, so the list is laid on it before
		// it is cut, as pinned.unread does
		if r, ok := errors.AsType[*release.Refused](err); ok {
			if said, whole := r.Masked(say); whole {
				return &maskedError{err: err, text: said}
			}
		}
		return fmt.Errorf("%w", err)
	}
}

// tags are the tags of the pin this form writes: those the form names, and
// else the tags of other dimensions that the pin it keeps, moves or replaces
// holds.
func (f ProjectInit) tags() []string {
	other := func(pin model.Pin) []string { return project.ScopeFrom(pin.Tags).Tags }
	switch {
	case f.kept:
		return f.keeps.Tags
	case f.moved != nil:
		return append(model.DeclaredTags(f.Parts, f.moved.Kinds()), other(*f.moved)...)
	case f.replaced != nil:
		others := f.Others
		if len(others) == 0 {
			others = other(*f.replaced)
		}
		return append(model.DeclaredTags(f.Parts, f.Kinds), others...)
	}
	return append(model.DeclaredTags(f.Parts, f.Kinds), f.Others...)
}

// overPackages is f reading the scopes of the packages of the project at root.
func (f ProjectInit) overPackages(ctx context.Context, p port.Ports, root model.Root) ProjectInit {
	f.packages = func(book model.Book, tags []string) []project.Scope {
		l := project.Loaded{Root: root, Pin: model.Pin{Tags: tags}}
		return unitScopes(ctx, p, l, ProjectAsk{Files: f.Files, NamesFile: f.NamesFile}, book)
	}
	return f
}

// scopes are the scopes of the project's packages under tags, or the scope of
// tags alone where the packages are not read.
func (f ProjectInit) scopes(book model.Book, tags []string) []project.Scope {
	if f.packages != nil {
		if out := f.packages(book, tags); len(out) > 0 {
			return out
		}
	}
	return []project.Scope{project.DeclaredScope(book, tags)}
}

// packagesUnread says whether the packages were asked for and could not be read, so
// scopes answers by tags alone.
func (f ProjectInit) packagesUnread(book model.Book, tags []string) bool {
	return f.packages != nil && len(f.packages(book, tags)) == 0
}
