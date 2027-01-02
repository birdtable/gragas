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
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// toPlace is what a release places in a project, and what that was made from.
type toPlace struct {
	files []project.PlaceFile
	// shown are the files a build answers to be shown and never loaded: placed
	// and held in the lock beside files, and read by nothing that reads those.
	shown []project.PlaceFile
	// undone are, by tool, what its build answered it can't do.
	undone map[string][]plugin.NotDone
	// changing are, by tool, the rules its build was asked a changed value for,
	// and those that share a key with one.
	changing map[string]map[string]bool
	// asked are the lines the builds ask a person to add, as the notes of
	// preset and upgrade say them.
	asked []model.WiringLine
	// gives are, by tool, the manifests that have a line of asked and give a
	// line for one config below the root.
	gives map[string]plugin.Tool
	// fresh is --fresh: a placed file that was changed is replaced.
	fresh bool
	// lines are what each build asks a person to add to the project's own
	// files, as its plugin answered them.
	lines map[string][]plugin.AddLine
	// ruled are, by tool built and package folder, the rules its build was
	// asked for there.
	ruled map[string]map[string][]string
	// reads is, by tool built, what its plugin says its tool reads, nil where it
	// says nothing.
	reads map[string]*plugin.FileEndings
	// unused are the tools the release has a file for and no part of the pin
	// uses, so that none is placed.
	unused map[string]bool
	// off are the tools built to no file, nothing of theirs being on, so that
	// none is placed.
	off map[string]bool
	// unshipped are, by tool, the files the release places and lists none of,
	// its preset holding nothing of the tool: the project's build writes them.
	unshipped map[string][]string
	// owns is, by tool, the name of the project's own file that the release's
	// plugin builds into what it places.
	owns map[string]string
	// linters is, by tool whose plugin's files a project extends, the names of
	// the configs a folder of the project may keep of its own.
	linters map[string][]string
	// targets are, by tool, what the plugin the release ships for it reads.
	targets map[string][]plugin.Target
	// settings are, by tool, how its plugin says a placed file is pointed at.
	settings map[string]*plugin.Setting
	// builds are the tools whose plugin builds their files, one that names none
	// to place too.
	builds []string
	// configs are, by tool, the names of the config the tool takes by itself in
	// a folder, as its plugin lists them.
	configs map[string][]string
	// beside are, by tool, the names it may read in place of those.
	beside map[string][]string
	// manifests are, by tool, the plugin the release ships for it.
	manifests map[string]plugin.Tool
	// runs is each tool's own command, "" where its plugin gives none
	runs map[string]string
	// tested is the release's tested set, which chooses a tool's plugin.
	tested *model.Tested
	// inputs are the project's own files that were looked for, one that is
	// not there with no digest.
	inputs []model.Input
	// notes are what the plugins said of the builds, a line each, and said makes
	// each of them from its words.
	notes []string
	said  []project.Said
	// lacking are the lines, of those, on rules a tool's file lacks: check says
	// them too.
	lacking []lackingLine
	// rooted are the files to place in the folder itself, apart from files so
	// that nothing that reads a tool's files meets one name twice; roots are
	// the names such a file may have, each with its tool.
	rooted []project.PlaceFile
	roots  map[string]string
	// oneConfig says of a tool with one config that the packages' parted rules
	// hold in every folder, nil where it doesn't; check says it too
	oneConfig func(say func(string) string) string
}

// lackingLine is one line on rules a tool's file lacks.
type lackingLine struct {
	tool  string
	rules []model.RuleID
	msg   string
	// ends is whether the project can have the rules written there.
	ends bool
	// clash is that a folder follows two rules that set one key two ways.
	clash bool
	// without is set on a line of rules left out for a place nobody named, and
	// says the line of those of them alone.
	without func(rules []model.RuleID) string
}

// all are the files to place, those shown and those at the root among them.
func (t toPlace) all() []project.PlaceFile { return slices.Concat(t.files, t.shown, t.rooted) }

// tools are the tools the release places files for: those it builds, and those
// of each file in hand.
func (t toPlace) tools() []string {
	out := slices.Clone(t.builds)
	for _, f := range t.files {
		if !slices.Contains(out, f.Tool) {
			out = append(out, f.Tool)
		}
	}
	return out
}

// ownSettings is where the settings a project keeps for its tools are read
// and which plugins build from them.
type ownSettings struct {
	tree   port.Tree
	root   model.Root
	folder string // the one that holds .gragas/, from the root
	// day judges the last day of a line of skip, for a build no pin was read for.
	day string
	// plugins are the installed ones and at the folder they are installed in.
	plugins port.Plugins
	at      model.Root
	again   string // the line to type after a refusal
	// keep takes the weaker lines open to ask, nil but where a plan names them.
	keep *keeping
	// say is a word or a path of a refusal as the names list lets it be said.
	say func(string) string
	// release is the approvals of the plugins of a release the project does
	// not hold yet, which are then the plugins that build, and nil where the
	// project's own do.
	release *pluginsYes
	// noLines has no line of a build judged or noted, for check, which prints
	// none.
	noLines bool
	// modules reads the project's module, for a place filled as imports.
	modules placedIn
	// bare builds with nothing the project's own file says.
	bare bool
	// ways is where init learns which tools' lines its builds say, nil for
	// every other command.
	ways *lineWays
	// none is where init learns which tools get no file, nil for every other
	// command.
	none map[string]bool
	// join adds the project's own rules to the release's, for init, which
	// builds before it has a project to load
	join func(context.Context, model.Pin, model.Book) (model.Book, error)
	// comments reads the comments that switch a rule off, for init
	comments func(context.Context, model.Book, []unit, model.Pin) commentSeen
	// ownIDs reads the ids the project's own folder has, for init's drafts
	ownIDs func(context.Context, model.Pin) []model.RuleID
	// known names the config files of a tool whose manifest lists none.
	known []audit.Source
	// folders is, by tool, the folder its paths are counted from (frameFor).
	folders map[string]string
	// line makes an install line a note says, nil where none is made.
	line LineMaker
	// peersWaived is set where one of the built tools keeps npm's waiver, which
	// every later npm line of the project then needs
	peersWaived bool
	// rooted is the question about files at the root, nil for a command that
	// asks none
	rooted *rootAsk
}

// own is where the project in folder keeps its settings, with the plugins the
// command reads its tools through and the words its refusals are said in.
func (a ProjectAsk) own(tree port.Tree, root model.Root, folder string, to placeWords) ownSettings {
	return ownSettings{tree: tree, root: root, folder: folder, plugins: a.Plugins.Plugins, at: a.Plugins.Root, again: to.again, say: to.say, known: sourcesOf(a.Readers.Rows), folders: a.Readers.Folders, line: a.Line, day: dateOf(a.Today),
		modules: standingAt(a.Plugins.Dependencies, tree, root, folder)}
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
