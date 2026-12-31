package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// files is the reading of an upgrade that read got: its plan's input, the
// files it depends on and the files it writes, the lock last.
func (w upgradeWrite) files(ctx context.Context, got upgradeGot) (upgrading, error) {
	l := w.r.l
	u := upgrading{root: l.Root, folder: l.Folder, in: got.in, code: got.code, plugins: w.brings, notes: w.notes, asked: w.asked, weaker: w.weaker, inputs: slices.Concat([]model.Input{w.pinAt.input(), w.lockAt.input()}, w.placedFrom, w.agents.inputs)}
	u.agents, u.folders, u.lost, u.kept = w.agentSections, w.folders, lostFiles(l.Folder, w.agents, w.r.say), w.kept
	u.in.Skips, u.in.Placed, u.held = l.Pin.Skips, w.placed, planHeld{l: l.WithPackages(w.packages), was: got.from.book(), now: got.to.book(), own: w.r.keep.own}
	scopes := packageScopes(ctx, w.r.p, l, w.r.ask, got.to.book())
	lines, err := upgradedRunLines(w.r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, w.r.say)
	if err != nil {
		return upgrading{}, refusedOver(err, advise(w.r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, got.to.pin.rulebook, err)
	}
	u.runLines = lines
	u.in.Files = project.UpgradeFiles{Pin: w.pinAt.file, Lock: w.lockAt.file, History: path.Join(l.Folder, format.ProjectHistoryFile)}
	u.in.Moved, u.in.Values, u.in.Words = w.moved, w.values, w.words
	moves := project.Rekeys(project.SkipMoves(u.in))
	rekeyed, err := w.lineMoves(ctx, got, &u)
	if err != nil {
		return upgrading{}, err
	}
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
	movesPin := slices.ContainsFunc(u.in.Lines, func(m project.LineMove) bool { return m.What != "comment" && m.File == w.pinAt.file })
	if u.in.Pin != nil || u.in.Publishers != nil || len(moves) > 0 || len(u.in.ChangeEdits()) > 0 || w.answered != nil || movesPin {
		pin, err := w.nextPin(u.in, got, moves)
		if err != nil {
			return upgrading{}, err
		}
		u.targets = append(u.targets, pin)
	}
	u.targets = append(u.targets, rekeyed...)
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
	next = project.Sourced(next, w.r.l.Pin)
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
		data, err = project.RekeyLines(w.pinAt.file, data, in.Lines)
	}
	if err == nil {
		data, err = project.EditChanges(data, project.EditsAfter(in.ChangeEdits(), w.pinAt.file, in.Lines))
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

// lineMoves finds the lines of the pins and the comments in the code that name a
// rule of the release got by an old id, and answers the packages' pins written
// under the ids of that release. The lines of a later rulebook of several are
// written <book>:<id>, and so are its rules' old ids among them.
func (w upgradeWrite) lineMoves(ctx context.Context, got upgradeGot, u *upgrading) ([]model.Target, error) {
	rules := got.to.book().Rules
	if !slices.ContainsFunc(rules, func(r model.Rule) bool { return len(r.Aliases) > 0 }) {
		return nil, nil
	}
	l := w.r.l
	if w.r.several != nil {
		l = w.r.several.whole
	}
	packages, err := packagePins(ctx, w.r, l, got.to.book())
	if err != nil {
		return nil, err
	}
	u.in.Lines = project.LineMoves(rules, w.pinAt.file, append([]project.PackagePin{{Path: w.pinAt.file, Pin: l.Pin}}, packages...))
	if w.seen != nil {
		u.in.CommentsUnread = w.seen.comments.why
		for _, c := range w.seen.comments.found {
			u.in.Lines = append(u.in.Lines, project.CommentMoves(rules, c.File, c.Line, c.Text)...)
		}
	}
	var out []model.Target
	for _, p := range packages {
		if !slices.ContainsFunc(u.in.Lines, func(m project.LineMove) bool { return m.What != "comment" && m.File == p.Path }) {
			continue
		}
		at, err := projectFile(w.r.p.Tree, l.Root, p.Path)
		if err != nil {
			return nil, err
		}
		data, err := project.RekeyLines(p.Path, at.data, u.in.Lines)
		if err != nil {
			return nil, fmt.Errorf("the pin of %s the upgrade would write is refused: %w", p.Folder, pinRefused(err))
		}
		written := at.target(data)
		u.inputs, out, u.pins = append(u.inputs, at.input()), append(out, written), append(u.pins, written.Path)
	}
	return out, nil
}
