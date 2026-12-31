package coreapi

// The two releases of a switch, and what its yes writes in the project (S28,
// S71). The files are an upgrade's, made by the same functions from a pin that names the
// target: what the target's source withdraws, the pin, the files the target
// places, the harnesses' files and the lock. The baselines are written beside
// them. A rule map re-keys the skips and the baselines; a guess re-keys none.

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
		hash: l.Records.Lock.Fingerprint, commit: lockCommit(l, l.Records.Lock), field: lockFingerprint}
	got, err := readPinned(ctx, p, rs, pin)
	if err != nil {
		return pinnedRelease{}, heldOr(err, pin)
	}
	return got, heldAs(got.book.Identity.Name, pin)
}

// switchedTo is the target the reading's pin names, held to hash, with the yes
// to its checks. Its source is asked first what it lists and withdraws, and
// before that a hash that holds nothing is refused.
func (r upgradeRead) switchedTo(ctx context.Context, hash string) (upgradeGot, error) {
	to := pinned{role: "target", rulebook: r.l.Pin.Rulebook, version: r.l.Pin.Version, source: r.l.Pin.Source,
		hash: hash, field: "the switch's content hash", engine: &r.ask.Engine, say: r.say}
	if refused := to.formRefused(""); refused != nil {
		return upgradeGot{}, heldOr(refused, to)
	}
	src, err := r.source(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	other := advise("name another release to switch to")
	if w, out := release.Listed(src.list, to.version); out {
		return upgradeGot{}, refusedUpgrade(other, "%s", withdrawnTarget(to.version, w.Date, "the one the switch names", r.said.say(w.Reason)))
	}
	if !slices.Contains(src.versions, to.version) {
		return upgradeGot{}, refusedUpgrade(other, "the source of %s lists no release %s", to.rulebook, to.version)
	}
	got, err := r.fetched(ctx, to, holdHint(to), readPinned)
	if err != nil {
		return upgradeGot{}, err
	}
	if err := heldAs(got.book.Identity.Name, to); err != nil {
		return upgradeGot{}, err
	}
	if err := r.judgedBy(got); err != nil {
		return upgradeGot{}, err
	}
	code, err := answerCode(to.rulebook, to.version, project.CodeAsk{Given: r.publishers, Code: codeOf(got.code)}, r.say)
	return upgradeGot{code: code, src: src, to: got}, err
}

// judgedBy is nil when the target to can judge the project, as check asks it of
// the rulebook a pin names, and a stop that is not ready otherwise.
func (r upgradeRead) judgedBy(to pinnedRelease) error {
	l, what := r.l, "release "+to.pin.version+" of "+to.pin.rulebook
	l.Tried = what
	err := bookReady(BookReport{Book: to.book, say: r.say}, l)
	if err == nil {
		return nil
	}
	way := r.maintainer("to mend release " + to.pin.version)
	if len(partsLacking(to.book, l.Pin.Parts()))+len(kindsLacking(to.book, l.Pin.Kinds()))+len(tagsLacking(to.book, l.Pin.Tags)) > 0 {
		way = "name in " + l.PinPath + " only parts, kinds and tags both rulebooks have, " + r.again()
	}
	return notReadyUpgrade(advise(way), "%s cannot judge the project: %v", what, err)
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
		Skips: left.Pin.Skips, Baselines: w.record.Findings, BaselinesFile: w.ledger.file,
		Fingerprint: got.to.held.Hash, Behind: vouched(got.to.held, to.Rulebook, to.Version, got.to.held.Hash),
		Engine: engineLines(got.to.held, r.ask.Engine, asIs), Bumped: left.Bumped, Taken: len(got.code.answer.Taken),
	}}
	if publishers := got.code.answer.Publishers; !slices.Equal(left.Pin.Publishers, publishers) {
		s.move.Publishers = &project.PublishersMove{File: left.PinPath, From: left.Pin.Publishers, To: publishers}
	}
	w.moves = project.SwitchRecords(s.move)
	w.r.skips = rekeyed(left.Pin.Skips, w.moves.Skips)
	w.r.l.Pin.Skips, w.r.l.Pin.Publishers = w.r.skips, got.code.answer.Publishers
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
	s.upgrading = upgrading{root: l.Root, folder: l.Folder, code: got.code, plugins: w.brings, notes: w.notes, asked: w.asked, weaker: w.weaker,
		in:     project.UpgradeInput{Rulebook: l.Pin.Rulebook, To: l.Pin.Version, Say: w.r.say},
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
	pin, err := w.nextPin()
	if err != nil {
		return err
	}
	lock, err := w.nextLock(s.in, got)
	if err != nil {
		return err
	}
	if s.onCI, err = ciSections(w.r.lock.Plugins, lock.Plugins, w.r.say); err != nil {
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
	next := kept.held.Read(w.r.l.Pin.Source, w.by.On, release.Releases(src.list), release.StateArchive(src.list))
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
// each skip a rule map re-keys. It is read back, so a pin the next command could
// not read is refused, and never written.
func (w switchWrite) nextPin() (model.Target, error) {
	pin := w.r.l.Pin
	pin.Skips = w.left.Pin.Skips // each is re-keyed in its own place below
	data, err := plannedPin(w.r.l.PinPath, w.pinAt.data, pin)
	if err != nil {
		return model.Target{}, err
	}
	if data, err = project.RekeySkips(data, w.moves.Skips); err == nil {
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
	next := w.upgradeWrite.nextLock(in, got.to.held)
	next.Package = ""
	next.Provenance = &model.LockProvenance{
		From: model.LockRelease{Release: w.left.Pin.Rulebook, Version: w.left.Pin.Version},
		To:   model.LockRelease{Release: in.Rulebook, Version: in.To}, On: w.by.On, Map: w.moves.Map}
	if w.folders != nil {
		next.Plugins, next.Written = w.agents.plugins, w.agents.written
	}
	next.Plugins = lockedPlugins(w.shipped, next)
	return next, nil
}

// said puts into s what the plan and the run say beside the files: the lines a
// person changes by hand, and the places the target leaves open.
func (w switchWrite) said(ctx context.Context, got upgradeGot, s *switching) error {
	r, l := w.r, w.r.l
	var err error
	scopes := packageScopes(ctx, r.p, l, r.ask, got.to.book)
	s.runLines, err = upgradedRunLines(r.p.Tree, got.to, scopes, func(tool string) bool { return w.off[tool] || w.waits[tool] }, r.say)
	if err != nil {
		return refusedOver(err, advise(r.maintainer("to mend release "+got.to.pin.version)), "release %s of %s: %v", got.to.pin.version, l.Pin.Rulebook, err)
	}
	got.in.From, got.in.To = w.left.Pin.Version+" of "+w.left.Pin.Rulebook, l.Pin.Version+" of "+l.Pin.Rulebook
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
	return nil
}
