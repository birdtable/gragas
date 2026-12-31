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
	"io/fs"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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
	// installed is the package the next lock names.
	installed string
	// held are the rules that wait, as the next lock has them.
	held []model.LockWait
	// off are the tools the target builds to no file, and waits those whose first
	// build waits for an approval, so that no one can tell yet.
	off, waits map[string]bool
	// shipped are the plugins of the release the upgrade moves to.
	shipped []releasedPlugin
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

// projectFile reads file in root, which may be absent.
func projectFile(tree port.Tree, root model.Root, file string) (ledgerFile, error) {
	out := ledgerFile{root: root, file: file}
	data, err := tree.Read(root, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return out, nil
	case err != nil:
		return out, fmt.Errorf("read %s: %w", file, err)
	}
	out.data, out.exists = data, true
	return out, nil
}

// target is the file replaced whole by data, held to the bytes it was read as.
func (r ledgerFile) target(data []byte) model.Target {
	return model.Target{Path: r.file, Data: data, Before: r.input().Digest}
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
	// a file changed in this machine's cache is no fault of the release
	unfit := func(err error) error {
		if ref, refused := errors.AsType[*release.Refused](err); refused && ref.Cause == release.FileChanged {
			return r.manifestsUnread(to, err)
		}
		return refusedOver(err, advise(r.maintainer("to mend release "+to.pin.version)), "release %s of %s: %v", to.pin.version, l.Pin.Rulebook, err)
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
	if err := w.brings.ask(ctx, w.shipped, harnessRelease{rulebook: l.Pin.Rulebook, source: l.Pin.Source, version: to.pin.version, hash: to.held.Hash}); err != nil {
		return err
	}
	own := r.ask.own(r.p.Tree, l.Root, l.Folder, words).over(w.shipped, w.brings)
	own.keep = r.keep
	r.keep.pin, r.keep.say = w.pinAt.file, own.say
	in, err := bookedAt(ctx, r.p, l, r.ask, to, projectBooked{pinned: l.Pin.Places, held: held})
	if err != nil {
		return inOneCommit(err, from.book)
	}
	// a place the pin names that the release does not declare is said as init
	// says it: a release that places no file builds nothing that would read it
	if _, err := newPlaceFill(in.book, l.Pin.Places); err != nil {
		return &apply.NotReadyError{Reason: saidSentence(err.Error(), r.say), Hint: "name in .gragas/pin.json only places the release declares", Advice: true}
	}
	in.checkers = checkerSiteOf(l, to, r.publishers)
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
	at := l
	at.Packages = in.packages
	at.Pin.Version, at.Records.Lock = to.pin.version, &model.LockRecord{Tools: held, Waits: w.held}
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

// besidePin is name in the project's folder, "" for no name.
func besidePin(l project.Loaded, name string) string {
	if name == "" {
		return ""
	}
	return path.Join(l.Folder, name)
}

// files is the reading of an upgrade that read got: its plan's input, the
// files it depends on and the files it writes, the lock last.
func (w upgradeWrite) files(ctx context.Context, got upgradeGot) (upgrading, error) {
	l := w.r.l
	u := upgrading{root: l.Root, folder: l.Folder, in: got.in, code: got.code, plugins: w.brings, notes: w.notes, asked: w.asked, weaker: w.weaker, inputs: slices.Concat([]model.Input{w.pinAt.input(), w.lockAt.input()}, w.placedFrom, w.agents.inputs)}
	u.agents, u.folders, u.lost, u.kept = w.agentSections, w.folders, lostFiles(l.Folder, w.agents, w.r.say), w.kept
	u.in.Skips, u.in.Placed, u.held = l.Pin.Skips, w.placed, planHeld{l: l, was: got.from.book, now: got.to.book, own: w.r.keep.own}
	scopes := packageScopes(ctx, w.r.p, l, w.r.ask, got.to.book)
	lines, err := upgradedRunLines(w.r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, w.r.say)
	if err != nil {
		return upgrading{}, refusedOver(err, advise(w.r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, l.Pin.Rulebook, err)
	}
	u.runLines = lines
	u.in.Files = project.UpgradeFiles{Pin: w.pinAt.file, Lock: w.lockAt.file, History: path.Join(l.Folder, format.ProjectHistoryFile)}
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
	if u.in.Pin != nil || u.in.Publishers != nil || len(moves) > 0 {
		pin, err := w.nextPin(u.in, got, moves)
		if err != nil {
			return upgrading{}, err
		}
		u.targets = append(u.targets, pin)
	}
	u.targets = append(append(u.targets, w.placed.Targets...), w.agents.targets...)
	next := w.nextLock(u.in, got.to.held)
	next.Package = got.place
	u.warning = movedTagSection(u.in.To, got.to.moved)
	var rowLines []string
	if next.Gragas, rowLines, err = gragasRow(w.r.stamp, w.r.checksums, next.Gragas); err != nil {
		return upgrading{}, err
	}
	if u.in.Gragas, u.ci, err = w.gragasMoves(next.Gragas.Version, got.to, scopes); err != nil {
		return upgrading{}, err
	}
	if w.folders != nil {
		next.Plugins, next.Written = w.agents.plugins, w.agents.written
	}
	next.Plugins = lockedPlugins(w.shipped, next)
	if u.onCI, err = ciSections(w.r.lock.Plugins, next.Plugins, w.r.say); err != nil {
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
	pin := w.r.l.Pin
	pin.Publishers = got.code.answer.Publishers
	if in.Pin != nil {
		pin.Version = in.To
	}
	// a pin that no longer reads is refused by RewritePin
	data, err := plannedPin(w.r.l.PinPath, w.pinAt.data, pin)
	if err != nil {
		return model.Target{}, err
	}
	data, err = project.RekeySkips(data, moves)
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
	next.Provenance = w.upgraded(in)
	next.Release, next.Version, next.Fingerprint = in.Rulebook, in.To, held.Hash
	next.Commit = heldCommit(*w.r.lock, next.Release, next.Version, next.Fingerprint, held.Commit)
	next.Tools = slices.Concat([]model.LockFile{}, w.placed.Tools)
	next.Waits = w.held
	next.Files = make([]model.LockFile, 0, len(held.List.Files))
	for _, f := range held.List.Files {
		next.Files = append(next.Files, model.LockFile{Path: f.Path, Digest: digest.Prefix + f.Digest})
	}
	return next
}
