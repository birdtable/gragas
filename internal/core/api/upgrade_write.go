package coreapi

// What an upgrade's yes writes in the project (spec flow 4 step 2, S71), made
// from the releases as they were read and held: the skip lines the move re-keys
// or closes, what the source withdraws, the pin when it names another
// release, the files the target places, and the lock. The write path writes
// them in that order and appends the line of the yes last.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// upgradeScope are the files an upgrade of the project in folder may write.
func upgradeScope(folder string, ua UpgradeAsk) []string {
	out := []string{placeScope(folder), path.Join(folder, stateIgnorePath), path.Join(folder, recordsAttributesPath), path.Join(folder, weakerRecordPath)}
	for _, name := range []string{ua.PinFile, ua.Project.Files.Lock, ua.Project.Files.State, format.ProjectHistoryFile} {
		if name != "" {
			out = append(out, path.Join(folder, name))
		}
	}
	return out
}

// upgradeWrite makes an upgrade's files: the reading r, who says the yes and
// on what day, each file as read saw it, and
// what place made of the files the target places, with what it was decided
// from.
type upgradeWrite struct {
	// answered is the pin with what the command answered for its rulebooks, nil
	// for no answer, and bookRows what the plan says of their settings.
	answered             *commandAnswers
	bookRows             []string
	r                    upgradeRead
	by                   model.Stamp
	pinAt, lockAt, state ledgerFile
	placed               project.Placing
	notes                []string
	// asked is said of built, what the builds of placed files ask to be added.
	asked, built []model.WiringLine
	weaker       []model.Section
	// seen is what the record of weaker lines is written from
	seen       *weakerSeen
	placedFrom []model.Input
	// packages are the pins of the project's packages.
	packages []project.PackagePin
	// installed is the package the next lock names.
	installed string
	// changesWere are the pin's lines of change as it holds them, and moved and
	// values what the move does with them (judgeChanges).
	changesWere []model.PinChange
	moved       []project.ChangeMove
	values      []project.ChangeValue
	words       []project.WordsQuestion
	openRows    []string
	// held are the rules that wait, as the next lock has them.
	held []model.LockWait
	// off are the tools the target builds to no file, and waits those whose first
	// build waits for an approval, so that no one can tell yet.
	off, waits map[string]bool
	// shipped are the plugins of the release the upgrade moves to, and each
	// those of each entry's where the pin lists several.
	shipped []releasedPlugin
	each    []releasePlugged
	// yes are the publishers of the moved rulebook's checks as the yes leaves
	// them.
	yes []string
	// brings is the approvals those want on this machine.
	brings *pluginsYes
	// agents is what becomes of the harnesses' files, agentSections what the
	// plan says of them, and folders where they are written.
	agents        agentFiles
	agentSections model.Plan
	folders, kept []string
	// book is the target's rulebook with the project's own rules.
	book model.Book
}

// read reads the files the yes may write, as they are before the source is
// asked anything.
func (w *upgradeWrite) read() error {
	l, names := w.r.l, w.r.ask.Files
	for _, f := range []struct {
		at   *ledgerFile
		file string
	}{
		{&w.pinAt, l.PinPath}, {&w.lockAt, w.r.lockFile},
		{&w.state, besidePin(l, names.State)},
	} {
		if f.file == "" {
			continue
		}
		var err error
		if *f.at, err = projectFile(w.r.p.Tree, l.Root, f.file); err != nil {
			return err
		}
	}
	return nil
}

// place decides what becomes of the files the release to places in the
// project, with the project's own settings merged in: the one placing init and
// preset do. A file someone changed or wrote is refused by name.
func (w *upgradeWrite) place(ctx context.Context, from, to pinnedRelease) error {
	r, l, held := w.r, w.r.l, w.r.lock.Tools
	moved := r.moved()
	// a file changed in this machine's cache is no fault of the release
	unfit := func(err error) error {
		if ref, refused := errors.AsType[*release.Refused](err); refused && ref.Cause == release.FileChanged {
			return r.manifestsUnread(to, err)
		}
		return refusedOver(err, advise(r.maintainer("to mend release "+to.pin.version)), "release %s of %s: %v", to.pin.version, to.pin.rulebook, err)
	}
	// read first: what is no refusal here is a copy that cannot be read
	var err error
	if w.shipped, err = releasedPlugins(r.p.Tree, to.held); err != nil {
		if _, refused := errors.AsType[*release.Refused](err); refused {
			return unfit(err)
		}
		return r.manifestsUnread(to, err)
	}
	files, err := placesOf(r.p.Tree, to, l.Pin.Parts(), placedProject{root: l.Root, folder: l.Folder})
	if err != nil {
		return unfit(err)
	}
	words := placeWords{again: r.command(), say: r.say}
	w.brings = &pluginsYes{trust: r.p.Trust, line: r.ask.Line, say: r.say}
	if err := w.approvals(ctx, to, moved); err != nil {
		return err
	}
	own := r.ask.own(r.p.Tree, l.Root, l.Folder, words).over(w.shipped, w.brings)
	own.keep = r.keep
	r.keep.pin, r.keep.say = w.pinAt.file, own.say
	over := l.Pin.Changes
	if l.Pin, w.bookRows, err = answeredPin(ctx, r.p, l, answeredOver{day: dateOf(r.ask.Today), book: to.book, say: own.say}, r.ask.Books); err != nil {
		return err
	}
	if r.ask.Books.given() {
		w.answered = &commandAnswers{pin: l.Pin, over: over}
	}
	in, err := bookedAt(ctx, r.p, l, r.ask, to, projectBooked{pinned: l.Pin.Places, held: held})
	if err != nil {
		return inOneCommit(err, from.book)
	}
	// a place the pin names that the release does not declare is said as init
	// says it: a release that places no file builds nothing that would read it
	if _, err := newPlaceFill(in.book, l.Pin.Places); err != nil {
		return &apply.NotReadyError{Reason: saidSentence(err.Error(), r.say), Hint: "name in .gragas/pin.json only places the release declares", Advice: true}
	}
	in.checkers = w.checkers(l, to)
	in.checkers.place = w.installed
	if w.held, err = w.heldRules(ctx, own, from, to, in, files); err != nil {
		return err
	}
	in.waits = w.held
	if files, err = own.built(ctx, files, in); err != nil {
		if _, changed := errors.AsType[*release.Refused](err); changed {
			return unfit(err)
		}
		return err
	}
	files.fresh = r.ask.Fresh
	w.off, w.waits = files.off, w.firstBuilds(&files)
	w.placed, w.placedFrom, err = w.brings.placing(own, files, held, words)
	w.notes, w.built = saidNotes(w.placed, files.said, words.say), files.asked
	if len(w.notes) > 0 {
		w.asked = askedSaid(words.say, files.asked)
	}
	w.packages = in.packages
	at := l.WithPackages(in.packages)
	moved.Version = to.pin.version
	at.Pin, at.Records.Lock = pinWith(at.Pin, r.at, moved), &model.LockRecord{Tools: held, Waits: w.held}
	if r.several != nil {
		at.Records.Lock.Rulebooks = l.Records.Lock.Rulebooks
	}
	w.seen = &weakerSeen{}
	// the project's lines, and what agents are told of them, are read with its
	// own rules among the release's
	owned := to
	owned.book, w.book = in.book, in.book
	compare := weakerLines{seen: w.seen, own: own, l: at, got: owned, from: files, in: in.units}
	// a run that moves the release runs no tool, and a switch always does
	if to.pin.version == r.lock.ReleaseVersion() && r.word != switchWord {
		run := r.ask
		run.Plugins.Command = "upgrade"
		compare.run = &run
	}
	w.seen.comments = commentsSeen(ctx, commentsRead{tree: own.tree, root: l.Root, folder: l.Folder, open: r.ask.OpenHistory, rows: r.ask.Readers.Rows,
		book: in.book, units: in.units, pin: l.Pin, day: dateOf(r.ask.Today), say: own.say})
	w.weaker = slices.Concat(compare.section(ctx), compare.unrecorded(), cannotChange(files, words.say))
	w.notes = compare.withLaterStep(w.notes)
	return err
}

// approvals asks this machine for the approval of the plugins of the release
// to, of every entry's where the pin lists several.
func (w *upgradeWrite) approvals(ctx context.Context, to pinnedRelease, moved model.PinEntry) error {
	s := w.r.several
	if s == nil {
		return w.brings.ask(ctx, w.shipped, harnessRelease{rulebook: moved.Rulebook, source: moved.Source, version: to.pin.version, hash: to.held.Hash})
	}
	var err error
	if w.each, err = pluginRows(w.r.p.Tree, to); err != nil {
		return err
	}
	var of [][]releasedPlugin
	var each []harnessRelease
	for i, at := range s.tos {
		of, each = append(of, w.each[i].shipped), append(each, harnessRelease{rulebook: at.pin.rulebook, source: at.pin.source, version: at.pin.version, hash: w.each[i].hash})
	}
	return w.brings.askEach(ctx, of, each)
}

// checkers is where the checkers of the release to come from. A yes on the
// command counts for the rulebook that moves alone.
func (w upgradeWrite) checkers(l project.Loaded, to pinnedRelease) checkerSite {
	if w.r.several == nil {
		return checkerSiteOf(l, to, w.r.publishers)
	}
	moved := w.r.moved()
	moved.Publishers = w.yes
	l.Pin = pinWith(l.Pin, w.r.at, moved)
	return checkerSiteOf(l, to, nil)
}

// besidePin is name in the project's folder, "" for no name.
func besidePin(l project.Loaded, name string) string {
	if name == "" {
		return ""
	}
	return path.Join(l.Folder, name)
}

// withPlugins is next, the lock of the rulebook that moves, with the plugins of
// its new release and the files the harnesses write; over a pin of several it is
// the whole lock.
func (w upgradeWrite) withPlugins(next model.LockRecord) model.LockRecord {
	s := w.r.several
	written := w.folders != nil
	if written {
		next.Written = w.agents.written
	}
	if s == nil {
		if written {
			next.Head().Plugins = w.agents.plugins
		}
		next.Head().Plugins = lockedPlugins(w.shipped, next)
		return next
	}
	held := s.whole.Records.Lock.First().Plugins
	if written {
		held = w.agents.plugins
	}
	return lockRows(s.withRow(next), w.each, held)
}

// files is the reading of an upgrade that read got: its plan's input, the
// files it depends on and the files it writes, the lock last.
func (w upgradeWrite) files(ctx context.Context, got upgradeGot) (upgrading, error) {
	l := w.r.l
	u := upgrading{root: l.Root, folder: l.Folder, in: got.in, code: got.code, plugins: w.brings, notes: w.notes, asked: w.asked, weaker: w.weaker, inputs: slices.Concat([]model.Input{w.pinAt.input(), w.lockAt.input()}, w.placedFrom, w.agents.inputs)}
	u.agents, u.folders, u.lost, u.kept = w.agentSections, w.folders, lostFiles(l.Folder, w.agents, w.r.say), w.kept
	u.in.Skips, u.in.Placed, u.held = l.Pin.Skips, w.placed, planHeld{l: l.WithPackages(w.packages), was: got.from.book, now: got.to.book, own: w.r.keep.own}
	scopes := packageScopes(ctx, w.r.p, l, w.r.ask, got.to.book)
	lines, err := upgradedRunLines(w.r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, w.r.say)
	if err != nil {
		return upgrading{}, refusedOver(err, advise(w.r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, got.to.pin.rulebook, err)
	}
	u.runLines = lines
	u.in.Files = project.UpgradeFiles{Pin: w.pinAt.file, Lock: w.lockAt.file, History: path.Join(l.Folder, format.ProjectHistoryFile)}
	u.in.Moved, u.in.Values, u.in.Words = w.moved, w.values, w.words
	moves := project.Rekeys(project.SkipMoves(u.in))
	state, write, err := w.withdrawals(got.src)
	if err != nil {
		return upgrading{}, err
	}
	if write {
		u.in.Files.State = w.state.file
		u.inputs = append(u.inputs, w.state.input())
		u.targets = append(u.targets, state)
	}
	u.books = bookSections(w.bookRows, w.r.say)
	if u.in.Pin != nil || u.in.Publishers != nil || len(moves) > 0 || len(u.in.ChangeEdits()) > 0 || w.answered != nil {
		pin, err := w.nextPin(u.in, got, moves)
		if err != nil {
			return upgrading{}, err
		}
		u.targets = append(u.targets, pin)
	}
	u.targets = append(append(u.targets, w.placed.Targets...), w.agents.targets...)
	next := w.nextLock(u.in, got.one.held)
	next.Head().Package = got.place
	u.warning = movedTagSection(u.in.To, got.one.moved)
	var rowLines []string
	if next.Gragas, rowLines, err = gragasRow(w.r.stamp, w.r.checksums, next.Gragas); err != nil {
		return upgrading{}, err
	}
	if u.in.Gragas, u.ci, err = w.gragasMoves(next.Gragas.Version, got.to, scopes); err != nil {
		return upgrading{}, err
	}
	was := *w.r.lock
	if s := w.r.several; s != nil {
		was = *s.whole.Records.Lock
	}
	next = w.withPlugins(next)
	if u.onCI, err = ciSections(lockPlugins(was), lockPlugins(next), w.r.say); err != nil {
		return upgrading{}, fmt.Errorf("upgrade: %w", err)
	}
	// no line of it holds a word of the project or its source, so the shown
	// form is the section itself
	u.row = model.Section{Title: "The gragas release the lock names", Lines: rowLines}
	shown := u.row
	u.row.Shown = &shown
	data, err := project.WriteLockRecord(next)
	if err != nil {
		return upgrading{}, fmt.Errorf("upgrade: %w", err)
	}
	u.targets = append(u.targets, w.lockAt.target(data))
	u.writeOwn(w.r.p.Tree, l.Root, l.Folder)
	u.writeWeaker(w.seen, w.r.p.Tree, l.Root, l.Folder, w.r.say)
	return u, nil
}

// nextPin is the pin with the publishers of the yes, and with the release got
// where the upgrade moves it.
func (w upgradeWrite) nextPin(in project.UpgradeInput, got upgradeGot, moves []project.SkipMove) (model.Target, error) {
	moved := w.r.moved()
	moved.Publishers = got.code.answer.Publishers
	if in.Pin != nil {
		moved.Version = in.To
	}
	pin := pinWith(w.r.l.Pin, w.r.at, moved)
	pin.Changes = w.changesWere
	// a pin that no longer reads is refused by RewritePin
	data, err := plannedPin(w.r.l.PinPath, w.pinAt.data, pin)
	if err != nil {
		return model.Target{}, err
	}
	if data, err = project.RekeySkips(data, moves); err == nil {
		data, err = project.EditChanges(data, in.ChangeEdits())
	}
	if err == nil {
		data, err = w.withAnswers(data)
	}
	if err != nil {
		return model.Target{}, fmt.Errorf("the pin the upgrade would write is refused: %w", pinRefused(err))
	}
	return w.pinAt.target(data), nil
}

// nextLock is the lock moved to the release held: its commit, its fingerprint
// and the digest of each of its files, and of each file it places. The other
// tool files and the plugins the lock names stay, since an upgrade installs
// neither; the entry and the list of a harness are files' to set. Where the
// release stays, so does the commit the lock names it at: a tag that moved is
// said (movedTagSaid), and never written over the lock's.
func (w upgradeWrite) nextLock(in project.UpgradeInput, held release.Fetched) model.LockRecord {
	next := *w.r.lock
	next.Rulebooks = slices.Clone(next.Rulebooks)
	next.Head().Provenance = w.upgraded(in)
	next.Head().Release, next.Head().Version, next.Head().Fingerprint = in.Rulebook, in.To, held.Hash
	next.Head().Commit = heldCommit(*w.r.lock, next.First().Release, next.First().Version, next.First().Fingerprint, held.Commit)
	next.Tools = slices.Concat([]model.LockFile{}, w.placed.Tools)
	next.Waits = w.held
	if in.From != in.To {
		next.Asked = in.Asked()
	}
	next.Head().Files = make([]model.LockFile, 0, len(held.List.Files))
	for _, f := range held.List.Files {
		next.Head().Files = append(next.First().Files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	return next
}
