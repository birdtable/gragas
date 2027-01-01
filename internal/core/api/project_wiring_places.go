package coreapi

// The file each printed wiring line goes in, read from what the project holds.

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// gitHooks is git's own hook folder, which is no part of the repository.
const gitHooks = ".git/hooks"

// wired is what the project's folder holds, as the places of the lines read it.
type wired struct {
	repo fs.FS
	// above is the files of the repository's root where the project's folder is below it, else nil.
	above fs.FS
	// below is the project's folder in that repository.
	below string
	// judged is what a manifest's wiring.judges is held against.
	judged toJudge
}

// holds says whether something stands at name, one that cannot be looked at among it.
func (w wired) holds(name string) bool {
	there, why := w.look(name)
	return there || why != ""
}

// look says whether name is there, and why that is not known: a link at it or at a folder above it may lead anywhere,
// and any error but that nothing stands there leaves it open. Only a name that is surely not there is new, since a
// person saves a whole file over a new one. It reads each folder's entries, which say what is a link: the project's
// tree has no Lstat, and fs.Lstat would follow the link.
func (w wired) look(name string) (there bool, why string) {
	if w.repo == nil {
		return false, ""
	}
	dir := "."
	for step := range strings.SplitSeq(name, "/") {
		at := path.Join(dir, step)
		entries, err := fs.ReadDir(w.repo, dir)
		if err != nil {
			return false, dir + " cannot be read"
		}
		i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == step })
		switch {
		case i >= 0 && entries[i].Type()&fs.ModeSymlink != 0:
			return false, at + " is a link"
		case i < 0:
			// a system that does not tell capitals apart has it under another name
			if _, err := fs.Stat(w.repo, at); !errors.Is(err, fs.ErrNotExist) {
				return false, at + " cannot be told from a name that is there"
			}
			return false, ""
		}
		dir = at
	}
	return true, ""
}

// in is the place of a line that goes into file.
func (w wired) in(how model.WiringHow, file, at string) model.WiringPlace {
	there, why := w.look(file)
	if why != "" {
		return model.WiringPlace{How: how, Unknown: why}
	}
	return model.WiringPlace{How: how, File: file, At: at, New: !there}
}

// hook is the place of a hook line of tier: the file of the hook manager the
// project has, among those a check reads, or else git's own hook. key names the
// line in a config that keeps its commands by name. Below the repository's root,
// where the project's folder has no manager, both are looked for at that root
// and named from the project's folder, as every place is.
func (w wired) hook(tier, key string, places []string) model.WiringPlace {
	if place, found := w.managed(tier, key, places); found {
		return place
	}
	if w.above == nil {
		return w.gitHook(tier)
	}
	// a folder wiredAt could not place: how far up the root lies is not known
	if w.below == "" {
		return model.WiringPlace{How: model.WiringAsLine, Unknown: "where this folder lies in its repository is not known"}
	}
	top := wired{repo: w.above}
	place, found := top.managed(tier, key, places)
	if !found {
		place = top.gitHook(tier)
	}
	if place.File != "" {
		place.File = strings.Repeat("../", strings.Count(w.below, "/")+1) + place.File
	}
	return place
}

// gitHook is the place of a line in git's own hook of tier, in the folder w holds.
func (w wired) gitHook(tier string) model.WiringPlace {
	if w.gitIsAFile() {
		return model.WiringPlace{How: model.WiringAsLine, Unknown: "this is a git worktree or submodule, where .git is a file"}
	}
	return w.script(path.Join(gitHooks, tier))
}

// inGitsHooks says whether file is in git's own hook folder, of this folder or
// of the repository's root above it.
func inGitsHooks(file string) bool {
	dir := path.Dir(file)
	return path.Base(dir) == "hooks" && path.Base(path.Dir(dir)) == ".git"
}

// fromTheTop is text, a hook line that works in the project's folder, and a note
// for it, as they go into a file outside that folder's own hooks: git runs a
// hook from the repository's top. A shell that writes no cd gets the note alone.
func (w wired) fromTheTop(line LineMaker, text string, place model.WiringPlace) (string, string, error) {
	if !w.runsAbove(place) {
		return text, "", nil
	}
	cd, err := line([]string{"cd", w.below})
	if errors.Is(err, model.ErrOtherProgram) || errors.Is(err, model.ErrInWords) {
		return text, "run it in the folder " + w.below, nil
	}
	if err != nil {
		return "", "", err
	}
	// a subshell, so that a line kept after this one still runs at the top
	return "(" + cd + " && " + text + ")", "", nil
}

// runsAbove says whether the line of place is run from above the project's
// folder: its file is there, or is one the person has to find.
func (w wired) runsAbove(place model.WiringPlace) bool {
	return w.below != "" && (place.File == "" || strings.HasPrefix(place.File, "../"))
}

// managed is the place of a hook line of tier in the hook manager w's folder
// has, false where it has none.
func (w wired) managed(tier, key string, places []string) (model.WiringPlace, bool) {
	for _, place := range places {
		if inGitsHooks(place) || !w.holds(place) {
			continue
		}
		switch base := path.Base(place); {
		case base == ".pre-commit-config.yaml":
			return model.WiringPlace{How: model.WiringAsEntry, Unknown: "a hook of " + place + " is more than one line"}, true
		case strings.HasSuffix(base, "lefthook.yml"), strings.HasSuffix(base, "lefthook.yaml"):
			return w.in(model.WiringAsValue, place, ordered.PointerOf(tier, "commands", key, "run")), true
		default:
			return w.script(place), true
		}
	}
	// a hook folder of the project's own, which holds no hook of this tier yet
	for _, place := range places {
		if dir := path.Dir(place); (dir == ".husky" || dir == ".githooks" || dir == "hooks") && w.holds(dir) {
			return w.script(place), true
		}
	}
	return model.WiringPlace{}, false
}

// script is the place of a line of a hook script. One that is not there yet has to be made executable.
func (w wired) script(file string) model.WiringPlace {
	p := w.in(model.WiringAsLine, file, "")
	p.Executable = p.New
	return p
}

func (w wired) gitIsAFile() bool {
	if w.repo == nil {
		return false
	}
	info, err := fs.Stat(w.repo, ".git")
	return err == nil && !info.IsDir()
}

// hasWorkflow says whether the project has a GitHub workflow: a .github folder alone may hold issue forms only.
func (w wired) hasWorkflow() bool {
	if w.repo == nil {
		return false
	}
	entries, err := fs.ReadDir(w.repo, workflowsFolder)
	return err == nil && slices.ContainsFunc(entries, func(e fs.DirEntry) bool {
		return !e.IsDir() && slices.Contains([]string{".yml", ".yaml"}, path.Ext(e.Name()))
	})
}

// ci is the place of the CI's step, in a CI gragas knows by its files.
func (w wired) ci() model.WiringPlace {
	switch {
	case w.hasWorkflow():
		return w.in(model.WiringAsEntry, workflowsFolder+"/gragas.yml", "/jobs/gragas/steps")
	case w.holds(".gitlab-ci.yml"):
		return w.in(model.WiringAsEntry, ".gitlab-ci.yml", "/gragas/script")
	}
	return model.WiringPlace{How: model.WiringAsEntry, Unknown: "no CI gragas knows is set up here"}
}

// workflow is the text of a whole workflow for the project, "" for one below its repository's root: the text's steps
// run at the root.
func (w wired) workflow(words project.Words) string {
	if w.above != nil {
		return ""
	}
	return words.Workflow
}

// config is the place in the tool's own config: the first of the names its
// plugin gives that the project holds, or else the first name. A name may lie
// in a folder below the project's; one that leaves it is not taken.
func (w wired) config(c *modelplugin.ToolConfig, how model.WiringHow, at string) model.WiringPlace {
	var names []string
	if c != nil {
		for _, name := range c.Files {
			if fs.ValidPath(name) && name != "." {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return model.WiringPlace{How: how, Unknown: "the tool's plugin names no config file"}
	}
	if i := slices.IndexFunc(names, w.holds); i >= 0 {
		return w.in(how, names[i], at)
	}
	return w.in(how, names[0], at)
}

// howAt is how a value of form goes into a config.
func howAt(form modelplugin.WiringForm) model.WiringHow {
	if form == modelplugin.WiringFormList {
		return model.WiringAsEntry
	}
	return model.WiringAsValue
}

// atPlace is wl with its place, and the sentence made from it and note.
func atPlace(wl model.WiringLine, place model.WiringPlace, note string) model.WiringLine {
	wl.Place, wl.Where = place, place.Words()
	if note != "" {
		wl.Where += "; " + note
	}
	return wl
}
