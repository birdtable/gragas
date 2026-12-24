package coreapi

// A project's own settings for a tool that reads a placed file (spec S42): the
// project keeps them beside it, under the name the tool's plugin gives, and
// the plugin merges them into the release's file before it is placed. gragas
// reads the project's file and never writes it.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// toPlace is what a release places in a project, and what that was made from.
type toPlace struct {
	files []project.PlaceFile
	// unused are the tools the release has a file for and no part of the pin
	// uses, so that none is placed.
	unused map[string]bool
	// merges is, by tool, the file of the project's own that the release's
	// plugin merges into one it places.
	merges map[string]plugin.Merge
	// targets are, by tool, what the plugin the release ships for it reads.
	targets map[string][]plugin.Target
	// settings are, by tool, how its plugin says a placed file is pointed at.
	settings map[string]*plugin.Setting
	// packaged is, by tool, the folder of the release's package the project
	// reads the tool's files from, so that none of them is placed.
	packaged map[string]string
	// absent says, a line each, what of a package the lock's way reads could
	// not be held: a file not installed, or a package with no name.
	absent []string
	// configs are, by tool, the names of the config the tool takes by itself in
	// a folder, as its plugin lists them.
	configs map[string][]string
	// beside are, by tool, the names it may read in place of those.
	beside map[string][]string
	// runs is each tool's own command, "" where its plugin gives none
	runs map[string]string
	// tested is the release's tested set, which chooses a tool's plugin.
	tested *model.Tested
	// inputs are the project's own files that were looked for, one that is
	// not there with no digest.
	inputs []model.Input
	// notes are what the plugins said of the merges, a line each, and said makes
	// each of them from its words.
	notes []string
	said  []project.Said
}

// ownSettings is where the settings a project keeps for its tools are read
// and which plugins merge them.
type ownSettings struct {
	tree   port.Tree
	root   model.Root
	folder string // the one that holds .gragas/, from the root
	// plugins are the installed ones and at the folder they are installed in.
	plugins port.Plugins
	at      model.Root
	again   string // the line to type after a refusal
	// say is a word or a path of a refusal as the names list lets it be said.
	say func(string) string
	// release is the approvals of the plugins of a release the project does
	// not hold yet, which are then the plugins that merge, and nil where the
	// project's own do.
	release *pluginsYes
}

// own is where the project in folder keeps its settings, with the plugins the
// command reads its tools through and the words its refusals are said in.
func (a ProjectAsk) own(tree port.Tree, root model.Root, folder string, to placeWords) ownSettings {
	return ownSettings{tree: tree, root: root, folder: folder, plugins: a.Plugins.Plugins, at: a.Plugins.Root, again: to.again, say: to.say}
}

// saidOf is text, which quotes the path at, as the names list lets it be said:
// the path part by part, as a part can hold a space, and then word by word.
func (o ownSettings) saidOf(at, text string) string {
	return saidSentence(strings.ReplaceAll(text, at, saidFolder(at, o.say)), o.say)
}

// ownFile is one settings file of the project's, by its path from the root.
type ownFile struct {
	path string
	data []byte
}

// into is from with each settings file the project keeps merged into the file
// it is for, by the installed plugin of the tool. With none kept, no plugin is
// opened, and with a plugin of the release not approved none is either: the
// file is then left out, as one the plan can't show. held are the lock's tool
// files. A file that is no plain file, that the lock holds as placed, or that
// the plugin refuses ends refused, and a plugin that is missing, not approved or
// another than the release's in what it merges ends not ready: the release's
// file is never placed without the project's settings in silence.
func (o ownSettings) into(ctx context.Context, from toPlace, held []model.LockFile) (_ toPlace, err error) {
	own := map[string]ownFile{}
	for _, tool := range canon.SortedKeys(from.merges) {
		f, there, err := o.read(tool, from.merges[tool].Project, held)
		if err != nil {
			return toPlace{}, err
		}
		in := model.Input{Path: f.path}
		if there {
			own[tool], in.Digest = f, apply.DigestBytes(f.data)
		}
		from.inputs = append(from.inputs, in)
	}
	if len(own) == 0 {
		return from, nil
	}
	if o.release != nil && len(o.release.open) > 0 {
		return o.release.leave(from, o.folder, own), nil
	}
	chosen, err := chosenPlugins(ctx, o.plugins, o.at, from.tested)
	if err != nil {
		if next, ok := PluginNext(err); ok {
			way := o.wayTo(err, next)
			return toPlace{}, &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say), Hint: way.hint, Advice: way.advice}
		}
		return toPlace{}, &maskedError{err: err, text: saidSentence(err.Error(), o.say)}
	}
	defer func() { err = errors.Join(err, closePresetPlugins(chosen)) }()
	from.files = slices.Clone(from.files)
	for _, tool := range canon.SortedKeys(own) {
		pl, found := chosen[tool]
		if !found {
			way := o.wayTo(nil, "gragas plugin add <folder>")
			return toPlace{}, &apply.NotReadyError{Hint: way.hint, Advice: way.advice,
				Reason: "no plugin is installed for " + o.say(tool) + ", so " + saidFolder(own[tool].path, o.say) + " cannot be merged into the file the release places"}
		}
		if err := o.mergesAs(pl.Manifest(), from.merges[tool], own[tool].path); err != nil {
			return toPlace{}, err
		}
		if err := o.merge(ctx, pl, own[tool], &from); err != nil {
			return toPlace{}, err
		}
	}
	return from, nil
}

// read is the settings file name of tool, and whether the project keeps one. A
// path the lock holds is this one also where only its letters' case differs, for
// a disk that folds names has one file at both.
func (o ownSettings) read(tool, name string, held []model.LockFile) (ownFile, bool, error) {
	at := path.Join(".gragas", presetsDir, tool, name)
	f := ownFile{path: path.Join(o.folder, at), data: []byte{}}
	data, err := o.tree.ReadWithin(o.root, f.path, project.MaxToolFile, port.SoleName)
	if errors.Is(err, fs.ErrNotExist) {
		return f, false, nil
	}
	if err != nil {
		if why := notOwnFile(o.tree, o.root, f.path, err); why != "" {
			return f, false, o.refused(f.path, f.path+" "+why)
		}
		return f, false, &maskedError{err: err, text: o.saidOf(f.path, f.path+" could not be read: "+err.Error())}
	}
	if slices.ContainsFunc(held, func(h model.LockFile) bool { return model.SameName(h.Path, at) }) {
		at := saidFolder(f.path, o.say)
		return f, false, &apply.RefusedError{Reason: at + " is where the project keeps its own settings for " + o.say(tool) + ", and the lock holds it as a file gragas placed",
			Hint: "move " + at + " away, type " + o.again + ", then put it back", Advice: true}
	}
	f.data = append(f.data, data...)
	return f, true, nil
}

// refused is a run refused for the settings file at name, which why quotes.
func (o ownSettings) refused(name, why string) error {
	return &apply.RefusedError{Reason: o.saidOf(name, why), Hint: "mend " + saidFolder(name, o.say) + ", or move it away to do without its settings, then type " + o.again, Advice: true}
}

// notOwnFile is why what is at a settings file's path is not read, "" when err
// is the read's own failure.
func notOwnFile(tree port.Tree, root model.Root, at string, err error) string {
	switch {
	case errors.Is(err, port.ErrOutside):
		return "is a link, or lies below one, and gragas reads no settings through a link"
	case errors.Is(err, port.ErrManyNames):
		return "has a second name, by a hard link, and gragas reads no settings through one"
	case errors.Is(err, pluginbundle.ErrOverBound):
		return fmt.Sprintf("is larger than %d bytes, the most gragas reads of a tool's settings", project.MaxToolFile)
	}
	if e, serr := tree.Stat(root, at); serr == nil && e.Dir {
		return "is a folder, and a tool's settings are one file"
	}
	return ""
}

// mergesAs holds an installed plugin to what the release's own plugin merges:
// the same file of the project's into the same placed file.
func (o ownSettings) mergesAs(m plugin.Tool, want plugin.Merge, own string) error {
	if m.Merge != nil && *m.Merge == want {
		return nil
	}
	does := "merges no file of a project's"
	if m.Merge != nil {
		does = "merges " + saidFolder(m.Merge.Project, o.say) + " into " + saidFolder(m.Merge.File, o.say)
	}
	way := o.wayTo(nil, "gragas plugin add <folder>")
	return &apply.NotReadyError{Hint: way.hint, Advice: way.advice,
		Reason: fmt.Sprintf("the installed plugin %s %s %s, and the release's merges %s into %s, so %s cannot be merged; install the plugin the release ships",
			o.say(m.Name), o.say(m.Version), does, saidFolder(want.Project, o.say), saidFolder(want.File, o.say), saidFolder(own, o.say))}
}

// merge has pl merge own into the file of its tool in to, and adds what it
// said of the merge.
func (o ownSettings) merge(ctx context.Context, pl port.Plugin, own ownFile, to *toPlace) error {
	m := pl.Manifest()
	var preset []plugin.File
	for _, f := range to.files {
		if f.Tool == m.Tool {
			preset = append(preset, plugin.File{Path: f.Name, Data: bytesOfFile(f.Data)})
		}
	}
	text, notes, err := MergeProjectFile(ctx, pl, own.path, own.data, preset)
	if not, ok := errors.AsType[*notMergedError](err); ok {
		return o.refused(own.path, not.Error())
	}
	if err != nil {
		return &maskedError{err: err, text: o.saidOf(own.path, err.Error())}
	}
	for i, f := range to.files {
		if f.Tool == m.Tool && f.Name == m.Merge.File {
			to.files[i].Data, to.files[i].Own = []byte(text), own.path
		}
	}
	for _, note := range notes {
		said := func(say func(string) string) string {
			return saidBy("/", own.path, say) + ": " + say(m.Tool) + " says: " + plugin.Shown(saidWords(note, say))
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	return nil
}
