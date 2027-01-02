package coreapi

// The placed files of a project as check reads them (spec S14, S42): what the
// lock's release places, with the settings the project keeps of its own merged
// in again by the tool's plugin, is held against what the project has. gragas
// names no setting of a tool: the plugin's merge decides what a project may
// add, and check compares what came of it.

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// placedCheck is one reading of a project's placed files, and what it adds to
// the check.
type placedCheck struct {
	// counts is the rule that binds the baselines key, which is put on what is
	// said of the record's counts of old findings
	counts boundKey
	// ownNames is filled, by tool, with the name of the project's own file
	ownNames map[string]string
	// ports are what reads the merge base's release
	ports port.Ports
	// judged is what a manifest's wiring.judges is held against.
	judged toJudge
	tree   port.Tree
	l      project.Loaded
	ask    ProjectAsk
	from   toPlace
	out    model.ProjectCheck
	// said are the rows of the rules that wait that check says: the lock's, and
	// of several rulebooks today's once they are worked out
	said *[]model.LockWait
	// waiting weighs a must rule a placed file lacks for a place, nil where
	// none is weighed
	waiting *ruleWaits
	// toolless is, by tool, the row that names no tool and says why its files
	// were not held
	toolless map[string]int
	// found are the tools whose build ended in a finding of this run
	found map[string]bool
	// rootLock is the lock of the repository's root, read the first time above
	// meets a config there
	rootLock *model.LockRecord
	// read is the release the check read and verified, nil where the book was
	// read from source files
	read *pinnedRelease
	// unheld are the tools whose placed files are not held, since the release
	// refuses the pin's places
	unheld map[string]bool
	// book is that release's identity, whose tested set a value is ranked at
	book model.RulebookIdentity
	// release is the release as read, before any line of the pin settles it
	release model.Book
	// names is the list a listed name is masked by
	names *format.Names
	// sources are the tools check reads configs of, rows and plugins.
	sources []audit.Source
	// units are the project's packages, each with what it declares.
	units []unit
	// declared are units before the pin's take, for a merge base that had
	// another.
	declared []unit
	// modules reads the project's module, for a place filled as imports.
	modules placedIn
	// in is what the placed files are built from.
	in projectBooked
	// bare is filled with the second build of each built file.
	bare map[string]bareBuild
	// stricter is filled with the entries of a built file that the project's own
	// lines make no looser than the release's.
	stricter map[builtEntry]bool
	// weakerSeen takes each weaker line, for the locked rules.
	weakerSeen map[ownWeaker]bool
	// recorded is filled with the entries of a file, a built one or one of the
	// project's own, that the project's recorded weaker lines excuse.
	recorded map[builtEntry]bool
	// weak are the weaker lines the comparisons named.
	weak []weakerFound
	// gaps are the rules of a tool a comparison found missing, and with no
	// rule the tools with a file unread or a folder not compared.
	gaps map[builtEntry]bool
	// unseen are the tools with a file that was not seen whole
	unseen map[string]bool
	// uncompared are the tools with a config of the project's that was not read
	uncompared map[string]bool
	// missed are the rules the comparisons found missing.
	missed []missedRule
	// boundKeys are, by tool and rule, the entries the rulebook binds, and
	// judgedEntries what the judgement of the configs found of each.
	boundKeys     map[builtEntry][]string
	judgedEntries []audit.Judged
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
	// reads is, by tool built, what its plugin says its tool reads.
	reads map[string]*plugin.FileEndings
	// unlinted takes, by rule whose linters read none of its files, those
	// linters.
	unlinted map[model.RuleID][]string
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
	weighed, err := c.beforeRecord(ctx, p, repo)
	// a run that ends early reads the record all the same: a broken line of it,
	// or a count above the merge base's, is never passed in silence
	if !weighed {
		c.weighRecord(ctx)
	}
	return c.out, err
}

// beforeRecord is placedChecks up to the record. weighed says whether it was reached.
func (c *placedCheck) beforeRecord(ctx context.Context, p port.Ports, repo fs.FS) (weighed bool, err error) {
	l, ask := c.l, c.ask
	if ask.Unreleased != "" {
		// a placed file is a release's, and none is read
		return false, nil
	}
	kept, err := keptBelow(repo, l.Folder)
	if err != nil {
		c.unchecked("the files below " + path.Join(l.Folder, ".gragas", presetsDir) + " were not checked: " + err.Error())
	}
	rec := l.Records.Lock
	held := rec.ReleaseVersion() != "" && slices.ContainsFunc(rec.Tools, func(f model.LockFile) bool { return project.Placed(f.Path) })
	nothing := len(kept) == 0 && !held
	switch {
	case nothing && (l.Pin.Version == "" || rec.ReleaseVersion() == ""):
		return false, nil
	case l.Pin.Version == "":
		c.unread(kept, func(string) string {
			return l.PinPath + " names a folder, and only a release places a file in a project"
		})
		return false, nil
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
		// the files are built with the project's own rules, as every build is
		c.release = read.book()
		joined := *read
		var own model.Book
		own, err = withOwnRules(ctx, p, l, ask, read.book())
		joined.built = &own
		read = &joined
	}
	c.read = read
	if err == nil {
		c.book = read.book().Identity
		c.from, err = placesOf(p.Tree, *read, l.Pin.Parts(), placedProject{root: l.Root, folder: l.Folder})
		maps.Copy(c.ownNames, c.from.owns)
	}
	if err == nil {
		pinned := l.Pin.Places
		if _, refused := newPlaceFill(read.book(), pinned); refused != nil {
			c.unheld, pinned = toolsWithPlaces(read.book()), nil
		}
		c.in = projectBooked{release: read.held, book: read.book(), units: c.units, pinned: pinned, held: rec.Tools,
			leftOut: pinLeftOut(read.book(), c.l.Folder, project.TakeOf(c.l.Pin, read.book().Rules), c.l.Pin.Skips, dateOf(c.ask.Today)),
			levels:  c.l.Levels(), day: dateOf(c.ask.Today), waits: refilled(rec.Waits, read.book(), pinned),
			parted:   partedBy(read.book(), c.l.Folder, project.TakeOf(c.l.Pin, read.book().Rules), c.l.Pin.Skips, dateOf(c.ask.Today)),
			checkers: checkerSiteOf(l, *read, nil)}
		c.in.tracks, c.in.listed = trackedEndings(ctx, l.Root, c.ask.OpenHistory)
		c.in.changes, err = changesOf(l.PinPath, l.Pin, read.book(), c.in.day)
	}
	if err != nil {
		c.notHeldToRelease(err, kept, "the placed files were not held to release "+l.Pin.Version+": "+err.Error())
		return false, nil
	}
	c.waitsHeld(ctx, p)
	if nothing && len(c.from.builds) == 0 {
		c.out.OwnCounted = len(c.from.tools()) == 0
		return false, nil
	}
	c.built = map[string][]project.PlaceFile{}
	c.lines = map[string][]plugin.AddLine{}
	c.asBuilt = map[string]bool{}
	c.ruled = map[string]map[string][]string{}
	c.reads = map[string]*plugin.FileEndings{}
	if c.off == nil {
		c.off = map[string]bool{}
	}
	c.hookLines(repo, hookTiers(read.book(), packageScopes(ctx, p, l, ask, read.book())))
	// every other way out of this function leaves unsaid whether all was looked at
	looked, halt := c.eachTool(ctx, repo)
	c.sayEndings()
	c.namedFiles(ctx, repo)
	c.nearConfigs(ctx)
	c.dropped()
	c.weighRecord(ctx)
	c.unread(kept, c.beside)
	c.out.OwnCounted = looked
	return true, halt
}

// eachTool holds the files placed for each tool to what its plugin builds,
// the tools' turns side by side (turns). looked says whether every tool's own
// lines were looked at, and halt is a plugin's run this machine could not hold.
func (c *placedCheck) eachTool(ctx context.Context, repo fs.FS) (looked bool, halt error) {
	return c.eachToolBy(ctx, repo, (*placedCheck).tool)
}

// eachToolBy is eachTool with job as each tool's turn.
func (c *placedCheck) eachToolBy(ctx context.Context, repo fs.FS, job toolJob) (looked bool, halt error) {
	looked = true
	tools, was := c.from.tools(), c.size()
	turns, halt := c.turns(ctx, tools, job)
	for i, tool := range tools {
		if t := turns[i]; t.c == nil {
			c.unjudgedTool(tool, "the files placed for "+tool+" were not held: the release refuses the pin's places, and rules of "+tool+" fill from places")
			c.keepToolless(tool)
			looked = false
		} else {
			c.take(t.c, was)
			looked, halt = looked && t.all, errors.Join(halt, t.halt)
		}
		if !c.off[tool] {
			c.second(repo, tool)
			c.above(repo, tool)
		}
	}
	// a tool built to no file has no line that runs it
	*c.hooks = slices.DeleteFunc(*c.hooks, func(l model.WiringLine) bool { return c.off[l.Tool] })
	return looked, halt
}

// saidOneConfig lists what a tool with one config for the whole repository
// holds in every folder though a package's line parts it.
func (c *placedCheck) saidOneConfig(built toPlace) {
	if built.oneConfig != nil {
		c.unchecked(built.oneConfig(c.say))
	}
}
