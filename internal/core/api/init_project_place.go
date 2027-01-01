package coreapi

import (
	"context"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// pinRead reads what init's build takes of pin: its lines of change under
// book on day, and the units and nested projects units finds.
func pinRead(pin model.Pin, book model.Book, day string, units func(model.Pin) ([]unit, project.Nested, error)) ([]project.Changed, []unit, project.Nested, error) {
	found, nested, err := units(pin)
	if err != nil {
		return nil, found, nested, err
	}
	// the lines of change are judged as check judges them
	changes, err := changesOf(projectPinPath, project.Loaded{Pin: pin}.WithPackages(nested.Pins).Pin, book, day)
	return changes, found, nested, err
}

// initPlanBelow is initPlan with the folder the project lies in below its
// repository's root, which a folder that is let go is counted from. An import
// path still counts from the root init was given.
func initPlanBelow(ctx context.Context, o ownSettings, f ProjectInit, got pinnedRelease, own []model.Input, units func(model.Pin) ([]unit, project.Nested, error)) ([]model.Target, model.Plan, []string, error) {
	above, err := o.above()
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	o.modules.folder = above
	return initPlan(ctx, o, f, got, own, units)
}

// initPlan is what a project init writes for the release got, and its plan:
// the files the release places, with the project's own settings merged in, the
// pin and the state file, and the lock last, which holds each placed file and
// each plugin of the release by its digest. own is what is at the files init writes itself. A project init
// already set up is planned only for a placed file that is gone, and otherwise
// for nothing. Either way the .gitignore of the state file is written where it
// is missing. o says where the project is, what a refusal of a placed file says
// to type after and how it says a word.
func initPlan(ctx context.Context, o ownSettings, f ProjectInit, got pinnedRelease, own []model.Input, units func(model.Pin) ([]unit, project.Nested, error)) ([]model.Target, model.Plan, []string, error) {
	made, err := projectOwn(f, own)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	// The pin and the state file come first: a folder that follows another
	// release is refused as that, not for the files that release placed.
	if _, err := f.held(own, made); err != nil {
		return nil, model.Plan{}, nil, err
	}
	book := releaseBook(got)
	if err := f.namesKnown(own, book); err != nil {
		return nil, model.Plan{}, nil, err
	}
	// a place the pin names that the release does not declare is said here:
	// no build need run to read it
	if _, err := newPlaceFill(book, f.pin().Places); err != nil {
		return nil, model.Plan{}, nil, &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say), Hint: "name in .gragas/pin.json only places the release declares", Advice: true}
	}
	// init's plan refuses two versions of one tool's plugin here. Other
	// commands refuse such a release where they first read its manifests,
	// which before the approval is also where a tool's rules are counted
	tools, err := releasedTools(o.tree, got.held)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	files, err := placesOf(o.tree, got, f.Parts, placedProject{root: o.root})
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	shipped, err := releasedPlugins(o.tree, got.held)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	lock := heldLock(o.tree, o.root)
	was := lockPlugins(lock)
	lock.Head().Plugins = lockedPlugins(shipped, lock)
	onCI, err := ciSections(was, lock.First().Plugins, o.say)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	locked := lock.Tools
	brings := o.release
	each, err := pluginRows(o.tree, got)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	err = f.askPlugins(ctx, brings, got, shipped, each)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	o = o.over(shipped, brings)
	in, built, nested, err := o.initBooked(ctx, f, got, book, lock, units)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	held := project.Loaded{Root: o.root, Folder: o.folder, Pin: f.pin(), Packages: nested.Pins, Records: project.Records{Lock: &model.LockRecord{Tools: locked, Waits: lock.Waits}}}
	in.levels = held.Levels()
	lines := held.WithPackages(nested.Pins).Pin
	in.leftOut = pinLeftOut(in.book, o.folder, project.TakeOf(lines, in.book.Rules), lines.Skips, o.day)
	in.parted = partedBy(in.book, o.folder, project.TakeOf(lines, in.book.Rules), lines.Skips, o.day)
	if files, err = o.built(ctx, files, in); err != nil {
		return nil, model.Plan{}, nil, err
	}
	o.noteEndings(in, &files)
	placed, inputs, err := brings.placing(o, files, locked, placeWords{again: o.again, say: o.say, noFresh: true})
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	f.gone = f.goneTools(book)
	targets, pl, err := projectPlan(f, got, each, made, placed, lock)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	// a move writes over the lock it read; every other plan makes one
	if f.moved != nil {
		targets[slices.IndexFunc(targets, isLock)].Before = digestIn(own, projectLockPath)
	}
	if digestIn(own, projectPinPath) == "" {
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, besideBook(o.tree, o.root)...)
	}
	if left := f.baseLeftOut(book); left != "" {
		pl.Sections[0].Lines = append(pl.Sections[0].Lines, left)
	}
	pl.Sections[0].Lines = append(pl.Sections[0].Lines, f.shown.lines(ctx, book, &got, in.units, nested)...)
	pl.Sections[0].Lines = append(pl.Sections[0].Lines, engineLines(got.held, f.Engine, o.say)...)
	pl.Inputs = slices.Concat(own, inputs)
	pl.Sections = slices.Concat(pl.Sections, offSection(shipped, lock), brings.sections(), onCI)
	places, err := placesOfBook(book, f, o.say)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	summary := summarySection(f, book, tools)
	summary.Lines = append(summary.Lines, tagsBring(f, book, o.say)...)
	pl.Sections = append(append(pl.Sections, summary), places...)
	added := newRoots(files, locked)
	same, err := f.heldBeside(own, targets, added)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	if same {
		// only what is gone is written, and with nothing gone the run ends
		// done and writes no yes
		pl.Delta.Changes, pl.Sections = placed.Changes, slices.Concat(placedSection(placed, o.say), f.code.sections(), brings.sections(), movedTagSections(f, got))
		lockToo(own, targets, added, &placed.Targets, &pl.Delta.Changes)
		targets = placed.Targets
	}
	seen := &weakerSeen{}
	untold := o.seeFromTop(seen)
	weaker := weakerLines{seen: seen, own: o, got: built, from: files, in: in.units, l: held.WithPackages(nested.Pins)}
	seen.comments = o.commentsFor(ctx, got.book(), in.units, f.pin())
	weaker.drafts = o.draftsFor(ctx, f.pin())
	pl.Sections = slices.Concat(pl.Sections, weaker.section(ctx), weaker.unrecorded(), cannotChange(files, o.say), weaker.saidSection(nestedTitle, initNested(nested)))
	targets, pl = withOwnWrites(o, targets, pl)
	targets, pl = weaker.withRecord(untold, targets, pl)
	notes := weaker.withLaterStep(weaker.withUnmade(saidNotes(placed, files.said, o.say)))
	notes = withUnwritten(notes, pl.Sections)
	notes = append(notes, o.ownConfigSteps(files, placed.Tools, seen)...)
	notes = append(notes, rowsSaid(initNested(nested), o.say)...)
	return targets, pl, notes, nil
}

// askPlugins asks for the plugins of the release, or of each rulebook's where
// each holds them apart.
func (f ProjectInit) askPlugins(ctx context.Context, brings *pluginsYes, got pinnedRelease, shipped []releasedPlugin, each []releasePlugged) error {
	if each == nil {
		return brings.ask(ctx, shipped, harnessRelease{rulebook: f.Rulebook, source: f.Source, version: f.Version, hash: got.held.Hash})
	}
	var of [][]releasedPlugin
	var to []harnessRelease
	for i, v := range f.each() {
		of, to = append(of, each[i].shipped), append(to, harnessRelease{rulebook: v.Rulebook, source: v.Source, version: v.Version, hash: each[i].hash})
	}
	return brings.askEach(ctx, of, to)
}

// saidNotes are the notes on the placed files, which are lines of the plan's
// sections, for an applied run, which shows none: the plan holds none where no
// file has a line.
func saidNotes(placed project.Placing, said []project.Said, say func(string) string) []string {
	if len(placed.Lines) == 0 {
		return nil
	}
	return rowsSaid(said, say)
}

// rowsSaid is each row of said in the words say gives.
func rowsSaid(said []project.Said, say func(string) string) []string {
	out := make([]string, 0, len(said))
	for _, row := range said {
		out = append(out, row(say))
	}
	return out
}

// namesKnown is f's unknownNames for book where f makes the pin or changes it. A
// pin that stands is not judged here.
func (f ProjectInit) namesKnown(own []model.Input, book model.Book) error {
	if digestIn(own, projectPinPath) != "" && f.replaced == nil && f.moved == nil {
		return nil
	}
	return f.unknownNames(book)
}

// placesOfBook is what a plan of f says of the places book names, nothing for a
// book that names none.
func placesOfBook(book model.Book, f ProjectInit, say func(string) string) ([]model.Section, error) {
	if len(book.Vocabulary.Places) == 0 {
		return nil, nil
	}
	places, err := placesSection(book, nil, f.pin().Places, nil, say)
	if err != nil {
		return nil, &apply.RefusedError{Reason: saidSentence(err.Error(), say)}
	}
	for _, line := range markLines(book, f.pin(), f.look) {
		places.Lines = append(places.Lines, saidSentence(line, say))
	}
	return []model.Section{places}, nil
}

// withOwnWrites is targets and pl with each of the files gragas keeps of its own
// that is to be written.
func withOwnWrites(o ownSettings, targets []model.Target, pl model.Plan) ([]model.Target, model.Plan) {
	for _, write := range ownWrites() {
		if t, c, ok := write(o.tree, o.root, ""); ok {
			targets = slices.Insert(targets, 0, t)
			pl.Delta.Changes = append(pl.Delta.Changes, c)
			pl.Inputs = append(pl.Inputs, model.Input{Path: t.Path})
		}
	}
	return targets, pl
}

// draftsFor are the drafts of a plan for pin, nil where the own folder is not
// asked for its ids.
func (o ownSettings) draftsFor(ctx context.Context, pin model.Pin) *drafts {
	if o.ownIDs == nil {
		return nil
	}
	return newDrafts(pin.Name, o.ownIDs(ctx, pin))
}

// initBooked is what init builds the placed files from, the release it compares
// the project's own lines with, and the pin's nested folders. Both hold the
// project's own rules, as every build does.
func (o ownSettings) initBooked(ctx context.Context, f ProjectInit, got pinnedRelease, book model.Book, lock model.LockRecord,
	units func(model.Pin) ([]unit, project.Nested, error),
) (projectBooked, pinnedRelease, project.Nested, error) {
	built := got
	own, err := o.join(ctx, f.pin(), book)
	built.built = &own
	if err != nil {
		return projectBooked{}, built, project.Nested{}, err
	}
	in := projectBooked{release: got.held, book: built.book(), pinned: f.pin().Places, held: lock.Tools,
		day: o.day, waits: lock.Waits,
		checkers: checkerSite{rulebook: f.Rulebook, version: f.Version, listed: got.code,
			publishers: slices.Concat(f.pin().Publishers, f.Publishers), place: f.taken.over(lock.First().Package)}}
	in.tracks, in.listed = trackedEndings(ctx, o.root, f.OpenHistory)
	if got.entries != nil {
		// each check is its own entry's, as at every later build
		l := project.Loaded{Root: o.root, Pin: f.pin()}
		of := lock
		of.Rulebooks = nil
		for _, v := range f.each() {
			of.Rulebooks = append(of.Rulebooks, model.LockRulebook{Release: v.Rulebook, Version: v.Version, Package: f.packageOf(lock, v.Rulebook)})
		}
		l.Records.Lock = &of
		in.checkers = checkerSiteOf(l, got, f.Publishers)
	}
	var nested project.Nested
	if in.changes, in.units, nested, err = pinRead(f.pin(), built.book(), o.day, units); err != nil {
		return in, built, nested, projectNotReady(err)
	}
	return in, built, nested, nil
}

// withRecord is targets and pl with the write of the record of weaker lines in
// front, and why there is none where it cannot be written, untold among the
// reasons.
func (w weakerLines) withRecord(untold []project.Said, targets []model.Target, pl model.Plan) ([]model.Target, model.Plan) {
	if len(untold) > 0 {
		pl.Sections = slices.Concat(pl.Sections, w.saidSection(unwrittenTitle, untold))
		return targets, pl
	}
	t, c, read, ok, unmade := w.seen.weakerRecordWrite(w.own.tree, w.own.root, "", w.own.say)
	pl.Sections = slices.Concat(pl.Sections, unmade)
	if ok {
		targets = slices.Insert(targets, 0, t)
		pl.Delta.Changes, pl.Inputs = append(pl.Delta.Changes, c), append(pl.Inputs, read)
	}
	return targets, pl
}

// seeFromTop has seen name the recorded files from the repository's root, and
// answers why the record cannot be written where that cannot be told.
func (o ownSettings) seeFromTop(seen *weakerSeen) []project.Said {
	below, err := o.above()
	if err == nil && below != "" {
		seen.below = below
		seen.top, err = o.tree.Locate(string(o.root), ".git")
	}
	if err == nil {
		return nil
	}
	return []project.Said{func(say func(string) string) string { return saidSentence(err.Error(), say) }}
}
