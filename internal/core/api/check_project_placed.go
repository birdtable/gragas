package coreapi

// The placed files of a project as check reads them (spec S14, S42): what the
// lock's release places, with the settings the project keeps of its own merged
// in again by the tool's plugin, is held against what the project has. gragas
// names no setting of a tool: the plugin's merge decides what a project may
// add, and check compares what came of it.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedCheck is one reading of a project's placed files, and what it adds to
// the check.
type placedCheck struct {
	tree port.Tree
	l    project.Loaded
	ask  ProjectAsk
	from toPlace
	out  model.ProjectCheck
	// read is the release the check read and verified, nil where the book was
	// read from source files
	read *pinnedRelease
	// book is that release's identity, whose tested set a value is ranked at
	book model.RulebookIdentity
	// names is the list a listed name is masked by
	names *format.Names
}

// placedChecks adds to out what is wrong with the files the lock's release
// places in the project, what the project's own settings add to them, and each
// file kept beside them that nothing reads. A project that keeps no presets
// folder and whose lock holds no placed file is not read further, so no
// release is opened for it. What could not be read is a row that names no tool:
// the lock's digests are held in any case (installedChecks). The error is a
// plugin's run this machine could not hold, which halts the check as elsewhere.
func placedChecks(ctx context.Context, p port.Ports, repo fs.FS, c placedCheck) (model.ProjectCheck, error) {
	c.tree = p.Tree
	l, ask := c.l, c.ask
	kept, err := keptBelow(repo, l.Folder)
	if err != nil {
		c.unchecked("the files below " + path.Join(l.Folder, ".gragas", presetsDir) + " were not checked: " + err.Error())
	}
	rec := l.Records.Lock
	held := rec.ReleaseVersion() != "" && slices.ContainsFunc(rec.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) })
	switch {
	case len(kept) == 0 && !held:
		return c.out, nil
	case l.Pin.Version == "":
		c.unread(kept, func(string) string {
			return l.PinPath + " names a folder, and only a release places a file in a project"
		})
		return c.out, nil
	case rec.ReleaseVersion() == "":
		c.unread(kept, func(string) string {
			return "the project has no lock, which holds each placed file by its digest"
		})
		return c.out, nil
	}
	// a release with no bundle has no copy read yet, and is asked for here to
	// say why nothing of it is placed
	read := c.read
	err = nil
	if read == nil {
		var got pinnedRelease
		got, err = heldAtLock(ctx, p, l, ask)
		read = &got
	}
	if err == nil {
		c.book = read.book.Identity
		c.from, err = placesOf(p.Tree, *read)
	}
	if err != nil {
		c.unchecked("the placed files were not held to release " + l.Pin.Version + ": " + err.Error())
		return c.out, nil
	}
	var halt error
	for _, tool := range c.tools() {
		halt = errors.Join(halt, c.tool(ctx, tool))
	}
	c.namedFiles(repo)
	c.dropped()
	c.unread(kept, c.beside)
	return c.out, halt
}

// keptBelow is each file and folder in a tool's folder of the project's presets
// folder, and each entry of the presets folder that is no folder, by its path
// from folder, the one that holds .gragas/.
func keptBelow(repo fs.FS, folder string) ([]string, error) {
	dir := path.Join(folder, ".gragas", presetsDir)
	tools, err := fs.ReadDir(repo, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("%s could not be listed: %w", dir, err)
	}
	var out []string
	for _, t := range tools {
		if !t.IsDir() {
			out = append(out, path.Join(".gragas", presetsDir, t.Name()))
			continue
		}
		files, err := fs.ReadDir(repo, path.Join(dir, t.Name()))
		if err != nil {
			return out, fmt.Errorf("%s could not be listed: %w", path.Join(dir, t.Name()), err)
		}
		for _, f := range files {
			out = append(out, path.Join(".gragas", presetsDir, t.Name(), f.Name()))
		}
	}
	return out, nil
}

// unchecked adds a row that names no tool, so it ends no run.
func (c *placedCheck) unchecked(msg string) {
	c.out.NotChecked = append(c.out.NotChecked, model.NotChecked{Msg: msg})
}

// differs adds the finding of a placed file, or of the settings that are merged
// into it, at the path at from the root.
func (c *placedCheck) differs(at, msg, fix string) {
	c.out.Findings = append(c.out.Findings, gateFinding(model.GateInstalledFileDiffers, "file "+at, at, 0, msg, fix))
}

// outOfDate adds the finding of the placed file at at, which no person changed
// and which placing again mends.
func (c *placedCheck) outOfDate(at, msg string) {
	c.out.Findings = append(c.out.Findings, gateFinding(model.GatePlacedOutOfDate, "file "+at, at, 0, msg, placeAgain))
}

// unread adds a row for each file of kept that why gives a reason for.
func (c *placedCheck) unread(kept []string, why func(at string) string) {
	for _, at := range kept {
		if says := why(at); says != "" {
			c.unchecked("gragas reads nothing of " + plugin.Shown(path.Join(c.l.Folder, at)) + ": " + says)
		}
	}
}

// beside is why the file at at is none gragas reads, "" for one the release
// places, one the lock holds and the project's own that is merged.
func (c *placedCheck) beside(at string) string {
	if path.Dir(at) == path.Join(".gragas", presetsDir) {
		return "a file of a tool is read in the folder of its tool, and this is no folder"
	}
	tool, name := path.Base(path.Dir(at)), path.Base(at)
	version := "release " + c.l.Pin.Version
	merge, merges := c.from.merges[tool]
	switch {
	case slices.ContainsFunc(c.from.files, func(f project.PlaceFile) bool { return f.Path() == at }), c.holds(at), merges && merge.Project == name:
		return ""
	case merges:
		return "the plugin " + version + " ships for " + tool + " merges " + merge.Project + " into " + merge.File + ", and no other file"
	case slices.Contains(c.tools(), tool):
		return "the plugin " + version + " ships for " + tool + " merges no file of a project's"
	}
	return version + " places no file for " + plugin.Shown(tool)
}

// holds says whether the lock holds a file at at.
func (c *placedCheck) holds(at string) bool {
	return slices.ContainsFunc(c.l.Records.Lock.Tools, func(h model.LockFile) bool { return h.Path == at })
}

// tools are the tools the release places a file for, in its order.
func (c *placedCheck) tools() []string {
	var out []string
	for _, f := range c.from.files {
		if !slices.Contains(out, f.Tool) {
			out = append(out, f.Tool)
		}
	}
	return out
}

// tool holds the files placed for tool to what the release and the project's
// own settings make of them now. Each tool is merged alone, so what one tool's
// plugin refuses hides nothing of another's.
func (c *placedCheck) tool(ctx context.Context, tool string) error {
	one := toPlace{merges: map[string]plugin.Merge{}, tested: c.from.tested}
	for _, f := range c.from.files {
		if f.Tool == tool {
			one.files = append(one.files, f)
		}
	}
	if m, ok := c.from.merges[tool]; ok {
		one.merges[tool] = m
	}
	merged, err := c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{presetLine, c.names.Mask}).into(ctx, one, c.l.Records.Lock.Tools)
	if r, ok := errors.AsType[*apply.RefusedError](err); ok {
		c.differs(path.Join(c.l.Folder, ".gragas", presetsDir, tool, one.merges[tool].Project), r.Reason, r.Hint)
		return nil
	}
	if err != nil {
		why := err.Error()
		if r, ok := errors.AsType[*apply.NotReadyError](err); ok {
			why = withLine(r.Reason, r.Hint, c.names.Mask)
		}
		c.unchecked("the files placed for " + tool + " were not held to the project's own settings: " + why)
		return notHeld(err)
	}
	var halt error
	for i, f := range merged.files {
		c.bytes(f)
		if f.Own != "" {
			halt = errors.Join(halt, c.entries(ctx, one.files[i], f))
		}
	}
	return halt
}

// notHeld is err when it is a run this machine could neither hold nor read,
// which halts a check, and nil for any other.
func notHeld(err error) error {
	if errors.Is(err, port.ErrNotHeld) {
		return err
	}
	return nil
}

// named says whether the file at at is in a finding already: the lock's digest
// does not hold it, so it was edited, and it is named once.
func (c *placedCheck) named(at string) bool {
	return slices.ContainsFunc(c.out.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateInstalledFileDiffers && f.File == at
	})
}

// bytes holds one placed file to f, what is placed there now. Line ends alone
// are no difference, as for the placing.
func (c *placedCheck) bytes(f project.PlaceFile) {
	at := path.Join(c.l.Folder, f.Path())
	if c.named(at) {
		return
	}
	makes, whose := "release "+c.l.Pin.Version, "release "+c.l.Pin.Version+"'s"
	if f.Own != "" {
		makes, whose = "the merge", whose+" with "+f.Own+" merged in"
	}
	fix, held := placeAgain, c.holds(f.Path())
	if !held {
		fix = takeRelease
	}
	have, there, why, err := readPlaced(c.tree, c.l.Root, at)
	switch {
	case err != nil:
		c.unchecked("a placed file was not checked: " + err.Error())
	case why != "":
		c.differs(at, "the placed file "+at+" "+why, takeRelease)
	case !there:
		c.differs(at, "the placed file "+at+" is not there, and release "+c.l.Pin.Version+" places it", placeAgain)
	case bytes.Equal(project.OneLineEnd(have), project.OneLineEnd(f.Data)):
	case held:
		// it is as the lock holds it, or it would be named already: gragas
		// placed it, and would now write another
		c.outOfDate(at, "the placed file "+at+" is out of date: "+makes+" writes another: "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.names.Mask))
	default:
		c.differs(at, "the placed file "+at+" is not "+whose+": "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.names.Mask), fix)
	}
}

// What mends a placed file: one that is gone or is as gragas placed it is
// written again, and one that holds a person's lines is moved away first,
// since no command overwrites it.
const (
	placeAgain  = "type " + presetLine + " to place it again"
	takeRelease = "move it away, then type " + presetLine + " to place the release's; lines of your own go in the file its tool's plugin merges"
)

// dropped adds each placed file the lock holds that the release places no more.
func (c *placedCheck) dropped() {
	gone, err := projectPlaces{l: c.l, files: c.from}.dropped(c.tree)
	if err != nil {
		c.unchecked("the placed files the lock holds were not all checked: " + err.Error())
		return
	}
	for _, f := range gone.Files {
		if !c.named(f.Path) {
			c.differs(f.Path, "the placed file "+f.Path+": "+gone.firsts[f.Path](c.names.Mask), placeAgain)
		}
	}
}
