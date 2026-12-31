package coreapi

// The two releases of a switch, and what its yes writes in the project (S28,
// S71). The files are an upgrade's, made by the same functions from a pin that names the
// target: what the target's source withdraws, the pin, the files the target
// places, the harnesses' files and the lock. The baselines are written beside
// them. A rule map re-keys the skips, the lines of change and the baselines; a
// guess re-keys none.

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// switchWrite makes a switch's files. Its reading's pin is the pin as the yes
// leaves it, so everything made from it is made for the target.
type switchWrite struct {
	upgradeWrite
	// left is the project as it stands, at the release it leaves.
	left  project.Loaded
	moves project.SwitchMoves
	// ledger is the record of old findings, and record what it holds.
	ledger ledgerFile
	record project.WeakerRecord
}

// leftRelease is the release the project l leaves, as its lock holds it, read
// from the releases cache alone.
func leftRelease(ctx context.Context, p port.Ports, rs Releases, l project.Loaded) (pinnedRelease, error) {
	rs.Fetch = false
	pin := pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source,
		hash: l.Records.Lock.First().Fingerprint, commit: lockCommit(l, l.Records.Lock), field: lockFingerprint}
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return pinnedRelease{}, heldOr(err, pin)
	}
	return got, heldAs(got.book.Identity.Name, pin)
}

// made is the switch that moves the project to got, its files made.
func (w switchWrite) made(ctx context.Context, got upgradeGot) (switching, error) {
	r, left, to := w.r, w.left, w.r.l.Pin
	rank := newRankers(r.p.Plugins, left.Root).reading(got.from.book.Identity).of(ctx)
	s := switching{move: project.SwitchInput{
		From: project.SwitchSide{Rulebook: left.Pin.Rulebook, Version: left.Pin.Version, Rules: got.from.book.Rules, Maps: got.from.maps, Source: ShownWord(left.Pin.Source)},
		To:   project.SwitchSide{Rulebook: to.Rulebook, Version: to.Version, Rules: got.to.book.Rules, Maps: got.to.maps, Source: ShownWord(to.Source)},
		Guess: func(rule model.Rule, arrived []model.Rule) (model.RuleID, model.MapMark, bool) {
			return link.Guess(rank, rule, arrived)
		},
		Skips: left.Pin.Skips, Changes: left.Pin.Changes, Baselines: w.record.Findings, BaselinesFile: w.ledger.file,
		Fingerprint: got.to.held.Hash, Behind: vouched(got.to.held, to.Rulebook, to.Version, got.to.held.Hash),
		Engine: engineLines(got.to.held, r.ask.Engine, asIs), Bumped: left.Bumped, Taken: len(got.code.answer.Taken),
	}}
	if publishers := got.code.answer.Publishers; !slices.Equal(left.Pin.Publishers, publishers) {
		s.move.Publishers = &project.PublishersMove{File: left.PinPath, From: left.Pin.Publishers, To: publishers}
	}
	w.yes = got.code.answer.Publishers
	several := w.r.several
	if several != nil {
		var err error
		if got.from, got.to, err = several.join(ctx, r, got.from, got.to); err != nil {
			return switching{}, err
		}
		if err := r.judgedJoined(got.to); err != nil {
			return switching{}, err
		}
		s.move = project.SwitchOfSeveral(s.move, got.from.book.Rules, got.to.book.Rules)
		follow := project.FollowSwitch(s.move)
		s.move.Several = slices.Concat([]string{"only the rulebook " + left.Pin.Rulebook + " is left: every other rulebook of " + left.PinPath + " keeps its release"},
			project.Sharing(got.from.book.Rules, got.to.book.Rules, follow), project.Reassigned(got.from.book.Rules, got.to.book.Rules, follow, left.Pin.Rulebook))
	}
	w.moves = project.SwitchRecords(s.move)
	w.r.skips = rekeyed(left.Pin.Skips, w.moves.Skips)
	if several == nil {
		w.r.l.Pin.Skips, w.r.l.Pin.Publishers = w.r.skips, got.code.answer.Publishers
	} else {
		moved := w.r.moved()
		moved.Publishers = got.code.answer.Publishers
		whole, _ := several.project(several.whole.Records.Lock, moved.Rulebook, "")
		after := map[string]string{}
		for _, m := range w.moves.Skips {
			after[m.Skip.Rule] = string(m.To)
		}
		for _, m := range w.moves.Changes {
			after[m.Line.Rule] = string(m.To)
		}
		if err := several.readPackages(ctx, w.r, got.to.book); err != nil {
			return switching{}, err
		}
		if err := reboundStop(w.r, left.Pin.Rulebook, namingLines(several.whole, after), got.from, got.to, project.FollowSwitch(s.move)); err != nil {
			return switching{}, err
		}
		whole.Pin = pinWith(whole.Pin, several.at, moved)
		whole.Pin.Skips = w.r.skips
		w.r.l, w.r.at = whole, several.at
	}
	if err := w.judgeSwitched(w.moves.Changes, got.from, got.to); err != nil {
		return switching{}, err
	}
	s.move.Values, s.move.Words = w.values, w.words
	if err := w.place(ctx, got.from, got.to); err != nil {
		return switching{}, err
	}
	if err := w.harnesses(ctx, got.to); err != nil {
		return switching{}, err
	}
	s.move.Placed = w.placed
	if err := w.files(ctx, got, &s); err != nil {
		return switching{}, err
	}
	return s, w.said(ctx, got, &s)
}

// rekeyed is skips with the rule each of moves gives, never nil.
func rekeyed(skips []model.Skip, moves []project.SkipMove) []model.Skip {
	out := append([]model.Skip{}, skips...)
	for _, m := range moves {
		out[m.At].Rule = string(m.To)
	}
	return out
}

// files puts into s the files the yes writes, the lock last, and the files its
// plan depends on.
func (w switchWrite) files(ctx context.Context, got upgradeGot, s *switching) error {
	l := w.r.l
	s.upgrading = upgrading{books: bookSections(w.bookRows, w.r.say), root: l.Root, folder: l.Folder, code: got.code, plugins: w.brings, notes: w.notes, asked: w.asked, weaker: w.weaker,
		in:     project.UpgradeInput{Rulebook: w.r.moved().Rulebook, To: w.r.moved().Version, Say: w.r.say, Moved: w.moved, Values: w.values, Words: w.words},
		open:   w.openRows,
		inputs: slices.Concat([]model.Input{w.pinAt.input(), w.lockAt.input()}, w.placedFrom, w.agents.inputs),
		agents: w.agentSections, folders: w.folders, lost: lostFiles(l.Folder, w.agents, w.r.say), kept: w.kept}
	s.move.Files = project.UpgradeFiles{Pin: w.pinAt.file, Lock: w.lockAt.file, History: path.Join(l.Folder, format.ProjectHistoryFile)}
	state, write, err := w.withdrawals(got.src)
	if err != nil {
		return err
	}
	if write {
		s.move.Files.State = w.state.file
		s.inputs = append(s.inputs, w.state.input())
		s.targets = append(s.targets, state)
	}
	if w.ledger.file != "" {
		s.inputs = append(s.inputs, w.ledger.input())
	}
	if w.moves.Rekeyed+w.moves.Dropped > 0 {
		baselines, err := w.nextBaselines()
		if err != nil {
			return err
		}
		s.targets = append(s.targets, baselines)
	}
	pin, err := w.nextPin(s.in.ChangeEdits())
	if err != nil {
		return err
	}
	lock, err := w.nextLock(s.in, got)
	if err != nil {
		return err
	}
	was := *w.r.lock
	if several := w.r.several; several != nil {
		was = *several.whole.Records.Lock
	}
	if s.onCI, err = ciSections(lockPlugins(was), lockPlugins(lock), w.r.say); err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	s.targets = slices.Concat(s.targets, []model.Target{pin}, w.placed.Targets, w.agents.targets, []model.Target{w.lockAt.target(data)})
	s.writeOwn(w.r.p.Tree, l.Root, l.Folder)
	s.writeWeaker(w.seen, w.r.p.Tree, l.Root, l.Folder, w.r.say)
	if err := w.oneRecord(s); err != nil {
		return err
	}
	s.move.Own = s.in.Own
	return nil
}

// withdrawals is the write of what the source of src withdraws into this
// machine's state file, and whether there is one to make.
func (w upgradeWrite) withdrawals(src upgradeSource) (model.Target, bool, error) {
	kept := src.kept
	if !kept.own {
		return model.Target{}, false, nil
	}
	next := kept.held.Read(w.r.moved().Source, w.by.On, release.Releases(src.list), release.StateArchive(src.list))
	data, write, err := project.StateWrite(kept.file, w.state.data, w.state.exists, next)
	if err != nil {
		return model.Target{}, false, projectNotReady(err)
	}
	return w.state.target(data), write, nil
}

// nextBaselines is the record with each old finding the switch re-keys or
// drops, its other lines as they were.
func (w switchWrite) nextBaselines() (model.Target, error) {
	record := w.record
	record.Findings = w.moves.Baselines
	data, err := recordBytes(w.ledger.file, record)
	if err != nil {
		return model.Target{}, fmt.Errorf("switch: %w", err)
	}
	return w.ledger.target(data), nil
}

// oneRecord makes one write of the record where s has two, that of its weaker
// lines, which comes first, and that of the old findings the switch moves: a
// plan writes a file once.
func (w switchWrite) oneRecord(s *switching) error {
	of := func(t model.Target) bool { return t.Path == w.ledger.file }
	first := slices.IndexFunc(s.targets, of)
	if first < 0 {
		return nil
	}
	moved := slices.IndexFunc(s.targets[first+1:], of)
	if moved < 0 {
		return nil
	}
	record, err := project.ParseWeakerRecord(w.ledger.file, s.targets[first].Data)
	if err == nil {
		record.Findings = w.moves.Baselines
		s.targets[first].Data, err = recordBytes(w.ledger.file, record)
	}
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	s.targets = slices.Delete(s.targets, first+1+moved, first+moved+2)
	return nil
}

// nextPin is the pin that names the target, with the publishers of the yes and
// each skip and line of change a rule map re-keys, and edits made to the
// latter. It is read back, so a pin the next command could
// not read is refused, and never written.
func (w switchWrite) nextPin(edits []project.ChangeEdit) (model.Target, error) {
	pin := w.r.l.Pin
	if s := w.r.several; s != nil {
		pin = pinWith(s.whole.Pin, s.at, w.r.moved())
	}
	// each line is re-keyed in its own place below
	pin.Skips, pin.Changes = w.left.Pin.Skips, w.left.Pin.Changes
	// the order given again, as the one written may name the rulebook left,
	// which the pin is not read back with
	if w.answered != nil {
		pin.Prefer = w.answered.pin.Prefer
	}
	data, err := plannedPin(w.r.l.PinPath, w.pinAt.data, pin)
	if err != nil {
		return model.Target{}, err
	}
	if data, err = project.RekeySkips(data, w.moves.Skips); err == nil {
		data, err = project.EditChanges(data, edits)
	}
	if err == nil {
		data, err = w.withAnswers(data)
	}
	if err == nil {
		_, err = project.ParsePin(w.r.p.FileNames, w.r.l.PinPath, data)
	}
	if err != nil {
		way, why := "name a release to switch to that a pin can hold", err.Error()
		// the reader's own words for such a source name a login, and a text that
		// does is not said
		if fault := model.SecretFault(pin.Source); fault != "" {
			way = "write an ssh:// source with no secret in it, or a clone's absolute path"
			why = w.r.l.PinPath + ": source " + fault + ", so it is not shown"
		}
		return model.Target{}, refusedOver(err, advise(way), "the pin the switch would write is refused: %s", why)
	}
	return w.pinAt.target(data), nil
}

// nextLock is the lock moved to the target, as an upgrade moves it, with where
// the project came from. It names no package: the one before was of the
// rulebook left.
func (w switchWrite) nextLock(in project.UpgradeInput, got upgradeGot) (model.LockRecord, error) {
	next := w.upgradeWrite.nextLock(in, got.one.held)
	next.Head().Package = ""
	next.Head().Provenance = &model.LockProvenance{
		From: model.LockRelease{Release: w.left.Pin.Rulebook, Version: w.left.Pin.Version},
		To:   model.LockRelease{Release: in.Rulebook, Version: in.To}, On: w.by.On, Map: w.moves.Map}
	return w.withPlugins(next), nil
}

// said puts into s what the plan and the run say beside the files: the lines a
// person changes by hand, and the places the target leaves open.
func (w switchWrite) said(ctx context.Context, got upgradeGot, s *switching) error {
	r, l := w.r, w.r.l
	var err error
	scopes := packageScopes(ctx, r.p, l, r.ask, got.to.book)
	s.runLines, err = upgradedRunLines(r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, r.say)
	if err != nil {
		return refusedOver(err, advise(r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, got.to.pin.rulebook, err)
	}
	moved := r.moved()
	got.in.From, got.in.To = w.left.Pin.Version+" of "+w.left.Pin.Rulebook, moved.Version+" of "+moved.Rulebook
	if s.moved, err = w.movedLines(ctx, got, model.ProjectWiring{}); err != nil {
		return err
	}
	opened, err := openedSection(got.from.book, got.to.book, l.Pin, r.say)
	if err != nil {
		return fmt.Errorf("switch: %w", err)
	}
	if len(opened.Lines) > 0 {
		s.places = []model.Section{opened}
	}
	s.places = append(s.places, waitSections(w.held, r.say)...)
	return nil
}
