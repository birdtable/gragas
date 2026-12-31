package coreapi

// A rulebook folder tried against a project (--try-rulebook): a book nobody
// released, read in the pinned release's place for one run that writes nothing.

import (
	"context"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// loadTried is loadProject, and with ask.Unreleased the folder it names in the
// rulebook's place: its Pin holds no Version, so no release is read, fetched or
// held to the lock for the book. Plugins are not the folder's: PinnedBundles
// reads the pin itself and is never given it. A CI run is refused before the
// folder is opened.
func loadTried(p port.Ports, ask ProjectAsk, start, pinFile string) (project.Loaded, error) {
	if ask.Unreleased == "" {
		return loadProject(p, ask.NamesFile, start, pinFile)
	}
	if ask.CI {
		return project.Loaded{}, &project.NotReady{Why: "--try-rulebook reads a rulebook nobody released, and a CI run is not judged by one: run it without --try-rulebook"}
	}
	// the pin's own source is not read for rules: the folder stands where it
	// would. A check of a folder pin still needs that folder, for its plugins
	l, err := loadPin(p, ask.NamesFile, start, pinFile)
	if err != nil {
		return project.Loaded{}, err
	}
	// one folder stands for one rulebook, and nothing says which of several
	if len(l.Pin.More) > 0 {
		return project.Loaded{}, maskedRefusal(p.Owned, ask.NamesFile, &project.NotReady{Why: l.PinPath + " lists the rulebooks " + rulebookNames(l.Pin.Entries()) + ", and --try-rulebook puts one folder in the place of one rulebook: gragas does not try one of several yet, so run the command without --try-rulebook"})
	}
	book, err := p.Tree.Open(ask.Unreleased)
	if err != nil {
		name := " " + ask.Unreleased
		if fault := model.SecretFault(ask.Unreleased); fault != "" {
			name, err = ", which "+fault+", so it is not shown,", project.CauseOf(err)
		}
		return project.Loaded{}, maskedRefusal(p.Owned, ask.NamesFile, &project.NotReady{Why: fmt.Sprintf("--try-rulebook: the folder%s cannot be opened: %v", name, err), Err: err})
	}
	names, _, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return project.Loaded{}, err
	}
	l.Rulebook, l.Pin.Version, l.Tried = book, "", triedName(ask.Unreleased, names)
	return l, nil
}

// triedName is what a message calls the folder ask, with what triedSaid hides
// hidden.
func triedName(ask string, names *format.Names) string {
	if model.SecretFault(ask) != "" {
		return "the rulebook folder whose path is not shown"
	}
	return "the rulebook folder " + names.Mask(ask)
}

// writingNothing is ask, and for a run of a folder, which keeps nothing: no state
// file, no record of what the project holds and no explain index, and which
// fetches nothing because the folder names it.
func writingNothing(ask ProjectAsk) ProjectAsk {
	if ask.Unreleased == "" {
		return ask
	}
	ask.Files.State, ask.Files.Holds = "", ""
	ask.Kept, ask.Releases.Fetch = Kept{}, false
	ask.Plugins.folderRun = true
	return ask
}

// loadForStatus is the project status reads, and the ask it goes on with: of a
// folder's run one that writes nothing and names no record of the release's.
func loadForStatus(ctx context.Context, p port.Ports, start, pinFile string, ask StatusAsk) (StatusAsk, project.Loaded, error) {
	if ask.Unreleased == "" {
		l, err := loadLocked(ctx, p, readersOf(p), ask.NamesFile, start, pinFile)
		return ask, l, err
	}
	l, err := loadTried(p, ProjectAsk{Unreleased: ask.Unreleased, CI: ask.CI, NamesFile: ask.NamesFile}, start, pinFile)
	ask.Files.State, ask.Files.Holds, ask.Releases.Fetch = "", "", false
	return ask, l, err
}

// triedSaid is what a document says of ask's --try-rulebook folder, nil without
// the flag. names is the private list's mask.
func triedSaid(ask string, names *format.Names) *model.UnreleasedRulebook {
	if ask == "" {
		return nil
	}
	return &model.UnreleasedRulebook{Folder: shownPath(ask, names)}
}

// unshownPath stands for a path that holds a login.
const unshownPath = "a path that is not shown"

// shownPath is a path as a run shows it: a listed name masked, a character
// that does not show written as its escape, since a hook's text is read with
// no screen to strip it, and a path that holds a login not shown.
func shownPath(typed string, names *format.Names) string {
	if model.SecretFault(typed) != "" {
		return unshownPath
	}
	return model.Shown(names.Mask(typed))
}

// ShownPath is shownPath for a caller that holds the names file's path alone.
func ShownPath(owned port.Owned, namesFile, typed string) string {
	if model.SecretFault(typed) != "" {
		return unshownPath
	}
	return model.Shown(HideLines(owned, namesFile, []string{typed})[0])
}

// triedRun is triedSaid, with the folder of the project at at and whether its
// pin names a folder, which a listing's first line says. The pin is read again,
// since loadTried empties its version. A pin that cannot be read leaves both
// unsaid: the run has then ended on that already.
func triedRun(p port.Ports, namesFile, ask string, at projectAt, names *format.Names) *model.UnreleasedRulebook {
	u := triedSaid(ask, names)
	if u == nil {
		return nil
	}
	if l, err := loadPin(p, namesFile, at.start, at.pinFile); err == nil {
		u.Project = shownPath(path.Join(string(l.Root), l.Folder), names)
		u.FolderPin = l.Pin.Version == ""
	}
	return u
}

// noReader is why a tool no plugin reads was not checked. Of a folder's run it
// names the lock: the folder may ship a plugin of the tool, and only one the
// project's lock names is opened.
func noReader(ask ProjectAsk) string {
	if ask.Unreleased != "" {
		return "no plugin the project's lock names reads this tool, so its rules were not checked"
	}
	return "no reader is held for this tool, so its rules were not checked"
}
