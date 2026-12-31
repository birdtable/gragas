package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// pinRead reads what init's build takes of pin: its lines of change under
// rules on day, and the units and nested projects units finds.
func pinRead(pin model.Pin, rules []model.Rule, day string, units func(model.Pin) ([]unit, project.Nested, error)) ([]project.Changed, []unit, project.Nested, error) {
	changes, err := changesOf(projectPinPath, pin, rules, day)
	if err != nil {
		return nil, nil, project.Nested{}, err
	}
	found, nested, err := units(pin)
	return changes, found, nested, err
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
	was := lock.Plugins
	lock.Plugins = lockedPlugins(shipped, lock)
	onCI, err := ciSections(was, lock.Plugins, o.say)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	locked := lock.Tools
	brings := o.release
	if err := brings.ask(ctx, shipped, harnessRelease{rulebook: f.Rulebook, source: f.Source, version: f.Version, hash: got.held.Hash}); err != nil {
		return nil, model.Plan{}, nil, err
	}
	o = o.over(shipped, brings)
	in, built, nested, err := o.initBooked(ctx, f, got, book, lock, units)
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	held := project.Loaded{Root: o.root, Folder: o.folder, Pin: f.pin(), Packages: nested.Pins, Records: project.Records{Lock: &model.LockRecord{Tools: locked, Waits: lock.Waits}}}
	in.levels = held.Levels()
	if files, err = o.built(ctx, files, in); err != nil {
		return nil, model.Plan{}, nil, err
	}
	placed, inputs, err := brings.placing(o, files, locked, placeWords{again: o.again, say: o.say, noFresh: true})
	if err != nil {
		return nil, model.Plan{}, nil, err
	}
	f.gone = f.goneTools(book)
	targets, pl, err := projectPlan(f, got.held, made, placed, lock)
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
		pl.Delta.Changes, pl.Sections = placed.Changes, slices.Concat(placedSection(placed, o.say), f.code.sections(), brings.sections(), movedTagSection(f.Version, got.held.Moved))
		lockToo(own, targets, added, &placed.Targets, &pl.Delta.Changes)
		targets = placed.Targets
	}
	seen := &weakerSeen{}
	weaker := weakerLines{seen: seen, own: o, got: built, from: files, in: in.units, l: held}
	seen.comments = o.commentsFor(ctx, got.book, in.units, f.pin())
	weaker.drafts = o.draftsFor(ctx, f.pin())
	pl.Sections = slices.Concat(pl.Sections, weaker.section(ctx), weaker.unrecorded(), cannotChange(files, o.say), weaker.saidSection(nestedTitle, initNested(nested)))
	targets, pl = withOwnWrites(o, targets, pl)
	t, c, read, ok, unmade := seen.weakerRecordWrite(o.tree, o.root, "", o.say)
	pl.Sections = slices.Concat(pl.Sections, unmade)
	if ok {
		targets = slices.Insert(targets, 0, t)
		pl.Delta.Changes, pl.Inputs = append(pl.Delta.Changes, c), append(pl.Inputs, read)
	}
	notes := weaker.withLaterStep(saidNotes(placed, files.said, o.say))
	notes = append(notes, rowsSaid(initNested(nested), o.say)...)
	return targets, pl, notes, nil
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

// besideBook is what a first pin changes in a folder that keeps a rulebook in
// its rulebook/ folder, one line, and none where no rulebook is there: check read
// that rulebook from here, and reads the project once there is a pin. Inside
// rulebook/ it still reads the rulebook, but not one in the old layout, which has
// no identity file there.
func besideBook(tree port.Tree, root model.Root) []string {
	const reads = "gragas check in this folder reads the project from then on"
	for _, at := range []struct{ file, line string }{
		{"rulebook/rulebook.json", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/rulebook.jsonl", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/rulebook.yaml", reads + ", and the rulebook from inside rulebook/"},
		{"rulebook/parts.yaml", reads + ", and not the rulebook in rulebook/"},
	} {
		if _, err := tree.Stat(root, at.file); err == nil {
			return []string{at.line}
		}
	}
	return nil
}

// heldLock is the lock in the root, the zero record when there is none or it
// does not read: heldAlready then refuses it by name.
func heldLock(tree port.Tree, root model.Root) model.LockRecord {
	b, err := tree.Read(root, projectLockPath)
	if err != nil {
		return model.LockRecord{}
	}
	lock, err := project.ReadLockRecord(projectLockPath, b)
	if err != nil {
		return model.LockRecord{}
	}
	return lock
}

// otherLockForm is the refusal of init over a pin of a release whose lock is of
// another form than this gragas reads, with the way out, and nil for any other
// lock. init does not make the lock anew over one that is there: a person takes
// it away.
func otherLockForm(p port.Ports, root model.Root) error {
	lock, err := p.Tree.Read(root, projectLockPath)
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", projectLockPath, err)
	}
	why := project.OtherLockForm(lock)
	if why == "" {
		return nil
	}
	pin, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	if _, ok := releasePin(p.FileNames, pin); !ok {
		return nil
	}
	return &release.Refusal{Msg: projectLockPath + ": " + why, Hint: "use the gragas that wrote it, or " + project.LockAnew, Advice: true}
}

// placedSection is the plan's section on the files the release places, none
// when nothing becomes of them, and where say is given as say shows it: each
// word is masked before a long line is cut.
func placedSection(placed project.Placing, say func(string) string) []model.Section {
	if len(placed.Lines) == 0 {
		return nil
	}
	s := model.Section{Title: "files the release places", Lines: placed.Lines}
	if say != nil {
		s.Shown = &model.Section{Title: s.Title, Lines: placed.LinesSaid(say)}
	}
	return []model.Section{s}
}

func isLock(t model.Target) bool { return t.Path == projectLockPath }

// initBooked is what init builds the placed files from, the release it compares
// the project's own lines with, and the pin's nested folders. Both hold the
// project's own rules, as every build does.
func (o ownSettings) initBooked(ctx context.Context, f ProjectInit, got pinnedRelease, book model.Book, lock model.LockRecord,
	units func(model.Pin) ([]unit, project.Nested, error),
) (projectBooked, pinnedRelease, project.Nested, error) {
	built := got
	var err error
	if built.book, err = o.join(ctx, f.pin(), book); err != nil {
		return projectBooked{}, built, project.Nested{}, err
	}
	in := projectBooked{release: got.held, book: built.book, pinned: f.pin().Places, held: lock.Tools,
		leftOut: pinLeftOut(built.book, o.folder, f.pin().Take, f.pin().Skips, o.day),
		day:     o.day, waits: lock.Waits,
		checkers: checkerSite{rulebook: f.Rulebook, version: f.Version, listed: got.code,
			publishers: slices.Concat(f.pin().Publishers, f.Publishers), place: f.taken.over(lock.Package)}}
	var nested project.Nested
	if in.changes, in.units, nested, err = pinRead(f.pin(), built.book.Rules, o.day, units); err != nil {
		return in, built, nested, projectNotReady(err)
	}
	return in, built, nested, nil
}
