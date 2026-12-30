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
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedCheck is one reading of a project's placed files, and what it adds to
// the check.
type placedCheck struct {
	// judged is what a manifest's wiring.judges is held against.
	judged toJudge
	tree   port.Tree
	l      project.Loaded
	ask    ProjectAsk
	from   toPlace
	out    model.ProjectCheck
	// read is the release the check read and verified, nil where the book was
	// read from source files
	read *pinnedRelease
	// unheld are the tools whose placed files are not held, since the release
	// refuses the pin's places
	unheld map[string]bool
	// book is that release's identity, whose tested set a value is ranked at
	book model.RulebookIdentity
	// names is the list a listed name is masked by
	names *format.Names
	// sources are the tools check reads configs of, rows and plugins.
	sources []audit.Source
	// units are the project's packages, each with what it declares.
	units []unit
	// in is what the placed files are built from.
	in projectBooked
	// bare is filled with the second build of each built file.
	bare map[string]bareBuild
	// stricter is filled with the entries of a built file that the project's own
	// lines make no looser than the release's.
	stricter map[builtEntry]bool
	// asBuilt are the placed files that are what is placed there now.
	asBuilt map[string]bool
	// built is, by tool, the files its plugin's build answered: no entry
	// where the run had no answer of it.
	built map[string][]project.PlaceFile
	// hooks takes the hook line of each placed tool whose plugin gives a command of the tool's own
	hooks *[]model.WiringLine
	// lines are, by tool built, the lines its build answered.
	lines map[string][]plugin.AddLine
	// ruled are, by tool and package folder, the rules its build was asked for.
	ruled map[string]map[string][]string
	// off are the tools built to no file.
	off map[string]bool
	// tracked lists what the repository tracks.
	tracked func() audit.TrackedFiles
	// rulesOf is how many bindings in play tool has, and the must rules they hold
	rulesOf func(tool string) (int, []model.RuleID)
}

// placedChecks adds to out what is wrong with the files the lock's release
// places in the project, what the project's own settings add to them, and each
// file kept beside them that nothing reads. A project that keeps no presets
// folder, whose lock holds no placed file and whose release has no tool that
// builds for its parts is not read further, and no release is opened for one
// that has no lock. What could not be read is a row that names no tool, and a
// tool whose build failed is a row that names it (failed):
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
	nothing := len(kept) == 0 && !held
	switch {
	case nothing && (l.Pin.Version == "" || rec.ReleaseVersion() == ""):
		return c.out, nil
	case l.Pin.Version == "":
		c.unread(kept, func(string) string {
			return l.PinPath + " names a folder, and only a release places a file in a project"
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
	c.read = read
	if err == nil {
		c.book = read.book.Identity
		c.from, err = placesOf(p.Tree, *read, l.Pin.Parts(), placedProject{root: l.Root, folder: l.Folder})
	}
	if err == nil {
		pinned := l.Pin.Places
		if _, refused := newPlaceFill(read.book, pinned); refused != nil {
			c.unheld, pinned = toolsWithPlaces(read.book), nil
		}
		c.in = projectBooked{release: read.held, book: read.book, units: c.units, pinned: pinned, held: rec.Tools,
			leftOut: pinLeftOut(read.book, c.l.Folder, c.l.Pin.Skips, dateOf(c.ask.Today))}
	}
	if err != nil {
		c.unchecked("the placed files were not held to release " + l.Pin.Version + ": " + err.Error())
		return c.out, nil
	}
	if nothing && len(c.from.builds) == 0 {
		c.out.OwnCounted = len(c.from.tools()) == 0
		return c.out, nil
	}
	c.built = map[string][]project.PlaceFile{}
	c.lines = map[string][]plugin.AddLine{}
	c.asBuilt = map[string]bool{}
	c.ruled = map[string]map[string][]string{}
	if c.off == nil {
		c.off = map[string]bool{}
	}
	c.hookLines(repo, hookTiers(read.book, packageScopes(ctx, p, l, ask, read.book)))
	// every other way out of this function leaves unsaid whether all was looked at
	looked, halt := c.eachTool(ctx, repo)
	c.namedFiles(repo)
	c.nearConfigs(ctx)
	c.dropped()
	c.unread(kept, c.beside)
	c.out.OwnCounted = looked
	return c.out, halt
}

// eachTool holds the files placed for each tool to what its plugin builds.
// looked says whether every tool's own lines were looked at, and halt is a
// plugin's run this machine could not hold.
func (c *placedCheck) eachTool(ctx context.Context, repo fs.FS) (looked bool, halt error) {
	looked = true
	for _, tool := range c.from.tools() {
		if c.unheld[tool] {
			c.unchecked("the files placed for " + tool + " were not held: the release refuses the pin's places, and rules of " + tool + " fill from places")
			looked = false
		} else {
			all, err := c.tool(ctx, tool)
			looked, halt = looked && all, errors.Join(halt, err)
		}
		if !c.off[tool] {
			c.second(repo, tool)
		}
	}
	// a tool built to no file has no line that runs it
	*c.hooks = slices.DeleteFunc(*c.hooks, func(l model.WiringLine) bool { return c.off[l.Tool] })
	return looked, halt
}

// hookLines takes the hook line init prints for each placed tool.
func (c *placedCheck) hookLines(repo fs.FS, tiers map[string]string) {
	for _, tool := range c.from.tools() {
		if why := c.judged.nothing(c.from.manifests[tool]); why != "" {
			mask := loginsThen(c.names.Mask)
			sayNothing(&c.out, mask(tool), mask(why))
			continue
		}
		if line, why := hookLine(tool, c.from.runs[tool], tiers[tool], wired{repo: repo}); why == "" && noGoModule(tool, c.from.manifests[tool], repo, c.l.Folder) == "" {
			*c.hooks = append(*c.hooks, line)
		}
	}
}

// holds says whether the lock holds a file at at.
func (c *placedCheck) holds(at string) bool {
	return slices.ContainsFunc(c.l.Records.Lock.Tools, func(h model.LockFile) bool { return h.Path == at })
}

// tool holds the files placed for tool to what the release and the project's
// own settings make of them now. Each tool is built alone, so what one tool's
// plugin refuses hides nothing of another's. It says whether all of the
// project's own lines for tool were looked at.
func (c *placedCheck) tool(ctx context.Context, tool string) (bool, error) {
	one := toPlace{tested: c.from.tested}
	if slices.Contains(c.from.builds, tool) {
		one.builds = []string{tool}
	}
	for _, f := range c.from.files {
		if f.Tool == tool {
			one.files = append(one.files, f)
		}
	}
	own := c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{again: presetLine, say: c.say})
	// a link where a line's file would be must not cost the comparison
	own.noLines = true
	built, err := own.built(ctx, one, c.in)
	if r, ok := errors.AsType[*apply.RefusedError](err); ok {
		c.differs(path.Join(c.l.Folder, ".gragas", presetsDir, tool, c.from.owns[tool]), r.Reason, r.Hint)
		return false, nil
	}
	if c.notServed(tool, err) {
		return false, nil
	}
	if _, refused := errors.AsType[*release.Refused](err); refused {
		// a release file changed since its list was held ends check refused,
		// as it ends init and upgrade
		c.unchecked("the files placed for " + tool + " were not held to the project's own settings: " + err.Error())
		pin := c.l.Pin
		return false, &saidRefusal{err: err, word: model.Refused, observed: fmt.Sprintf("release %s of %s: %v", pin.Version, pin.Rulebook, err),
			steps: []string{"ask the maintainer of " + pin.Rulebook + " to mend release " + pin.Version}}
	}
	if err != nil {
		why := err.Error()
		if r, ok := errors.AsType[*apply.NotReadyError](err); ok {
			why = withLine(r.Reason, r.Hint, c.say)
		}
		c.failedBy(tool, "the files placed for "+tool+" were not held to the project's own settings: "+why, err)
		return false, notHeld(err)
	}
	c.built[tool] = built.files
	if built.off[tool] {
		c.off[tool] = true
	}
	c.lines[tool] = built.lines[tool]
	c.ruled[tool] = built.ruled[tool]
	c.unshown(tool)
	c.keepBare(tool, own, one, built.files)
	for _, line := range built.lacking {
		c.unchecked(line)
	}
	// keeps is whether the project keeps a file of its own for the tool: then
	// compare is asked, equal bytes or not, since a line may be in no placed
	// file, or one the plugin could not read.
	linters, all := c.linterFiles(tool, built.files)
	keeps := len(linters) > 0
	for _, f := range built.files {
		c.bytes(f)
		keeps = keeps || f.Own != ""
	}
	if !keeps {
		// configs alone hold the own lines of a tool that cannot extend and has
		// nothing built in: none found is said, and ends no run
		if all && !c.from.manifests[tool].Extends && len(c.from.linters[tool]) > 0 {
			c.unchecked("no config of " + tool + " was found")
		}
		return all, nil
	}
	compared, err := c.compare(ctx, tool, built.files, linters)
	return all && compared, err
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
		makes, whose = "the build", whose+" with "+f.Own+" built in"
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
		if c.asBuilt != nil {
			c.asBuilt[at] = true
		}
	case held:
		// it is as the lock holds it, or it would be named already: gragas
		// placed it, and would now write another
		c.outOfDate(at, "the placed file "+at+" is out of date: "+makes+" writes another: "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.say), placeAgain)
	default:
		c.differs(at, "the placed file "+at+" is not "+whose+": "+
			firstDifferenceAt(project.OneLineEnd(have), project.OneLineEnd(f.Data), makes+" has", c.say), fix)
	}
}
