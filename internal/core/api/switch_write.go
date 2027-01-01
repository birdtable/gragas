package coreapi

// The two releases of a switch, and what its yes writes in the project (S28,
// S71). The files are an upgrade's, made by the same functions from a pin that names the
// target: what the target's source withdraws, the pin, the files the target
// places, the harnesses' files and the lock. The baselines are written beside
// them. What a rule map or --same pairs is written as the pin's same, and a line
// is re-keyed only where the target gives its name to another rule; a hint pairs
// nothing.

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
	// packages are the packages' pins, for the lines of theirs that name a rule.
	packages []project.PackagePin
	// own are the project's own rules, which may name a rule of the rulebook.
	own []model.Rule
	// ledger is the record of old findings, and record what it holds.
	ledger ledgerFile
	record project.WeakerRecord
	// same are the pairs the command names.
	same []model.PinPair
}

// leftRelease is the release the project l leaves, as its lock holds it, read
// from the releases cache alone.
func leftRelease(ctx context.Context, p port.Ports, rs Releases, l project.Loaded) (pinnedRelease, error) {
	rs.Fetch = false
	pin := pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source,
		hash: l.Records.Lock.First().Fingerprint, commit: lockCommit(l, l.Records.Lock), field: lockFingerprint, marked: l.Pin.Private}
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return pinnedRelease{}, heldOr(err, pin)
	}
	return got, heldAs(got.book().Identity.Name, pin)
}

// placeByID places the files of got's target, then refuses the switch where a
// line names a rule by an old id: place reads the code's comments first.
func (w *switchWrite) placeByID(ctx context.Context, got upgradeGot, move *project.SwitchInput) error {
	if err := w.place(ctx, got.from, got.to); err != nil {
		return err
	}
	// every name is known once the code's comments are read
	named, err := w.everyName()
	if err != nil {
		return err
	}
	move.Named = named
	w.pair(*move)
	return w.oldIDStop(got.to.book().Rules, *move)
}

// pair takes the records and the pairs of the switch move into the pin that is
// read and written from here on.
func (w *switchWrite) pair(move project.SwitchInput) {
	w.moves = project.SwitchRecords(move)
	w.r.l.Pin.Same = w.moves.Pairs
}

// made is the switch that moves the project to got, its files made.
func (w switchWrite) made(ctx context.Context, got upgradeGot) (switching, error) {
	r, left, to := w.r, w.left, w.r.l.Pin
	s := switching{move: project.SwitchInput{
		From:  project.SwitchSide{Rulebook: left.Pin.Rulebook, Version: left.Pin.Version, Rules: got.from.book().Rules, Maps: got.from.maps, Source: ShownWord(left.Pin.Source)},
		To:    project.SwitchSide{Rulebook: to.Rulebook, Version: to.Version, Rules: got.to.book().Rules, Maps: got.to.maps, Source: ShownWord(to.Source)},
		Hint:  link.Hints,
		Skips: left.Pin.Skips, Changes: left.Pin.Changes, Baselines: w.record.Findings, Exits: w.record.Exits, Stages: w.record.Stages, BaselinesFile: w.ledger.file,
		Fingerprint: got.to.held.Hash, Behind: vouched(got.to.held, to.Rulebook, to.Version, got.to.held.Hash),
		Engine: engineLines(got.to.held, r.ask.Engine, asIs), Bumped: left.Bumped, Taken: len(got.code.answer.Taken),
		Same: w.same, Pinned: left.Pin.Same, Levels: left.Pin.Levels, Day: w.by.On,
	}}
	s.move.Publishers = publishersMove(left, got.code.answer.Publishers)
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
		s.move = project.SwitchOfSeveral(s.move, got.from.book().Rules, got.to.book().Rules)
		follow := project.FollowSwitch(s.move)
		s.move.Several = slices.Concat([]string{"only the rulebook " + left.Pin.Rulebook + " is left: every other rulebook of " + left.PinPath + " keeps its release"},
			project.Sharing(got.from.book().Rules, got.to.book().Rules, follow), project.Reassigned(got.from.book().Rules, got.to.book().Rules, follow, left.Pin.Rulebook))
	}
	if err := project.CheckSame(s.move); err != nil {
		return switching{}, refusedUpgrade(advise("name each pair once, as --same old=new, a rule of the rulebook left and one of the rulebook arrived at, then run "+w.r.command()+" again"),
			"%s", w.r.said.say(err.Error()))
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
		if err := several.readPackages(ctx, w.r, got.to.book()); err != nil {
			return switching{}, err
		}
		if err := reboundStop(w.r, left.Pin.Rulebook, namingLines(several.whole, after), got.from, got.to.paired(w.moves.Pairs), project.FollowSwitch(s.move)); err != nil {
			return switching{}, err
		}
		whole.Pin = pinWith(whole.Pin, several.at, moved)
		whole.Pin.Skips = w.r.skips
		w.r.l, w.r.at = whole, several.at
	}
	w.r.l.Pin.Same = w.moves.Pairs
	w.readSides(ctx, got, &s.move)
	if err := w.judgeSwitched(w.moves.Changes, w.moves.Judged, got.from, got.to); err != nil {
		return switching{}, err
	}
	s.move.Values, s.move.Words = w.values, w.words
	if err := w.placeByID(ctx, got, &s.move); err != nil {
		return switching{}, err
	}
	// from here the target is read as the pin written now reads it
	got.to = got.to.paired(w.r.l.Pin.Same)
	if err := w.harnesses(ctx, got.to); err != nil {
		return switching{}, err
	}
	s.move.Placed = w.placed
	if err := w.files(ctx, got, &s); err != nil {
		return switching{}, err
	}
	return s, w.said(ctx, got, &s)
}

// publishersMove is the move of the pin's publishers to publishers, nil where
// they stay.
func publishersMove(left project.Loaded, publishers []string) *project.PublishersMove {
	if slices.Equal(left.Pin.Publishers, publishers) {
		return nil
	}
	return &project.PublishersMove{File: left.PinPath, From: left.Pin.Publishers, To: publishers}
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
