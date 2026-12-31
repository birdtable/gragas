package coreapi

// gragas switch: moving a project from the rulebook it pins to another one
// (S28, S43, S71). The release left is read from the releases cache, held to
// its lock's fingerprint. The target is fetched from the source the switch is
// given, into the releases cache and nowhere else, and held to the content
// hash it is given. What the yes writes is made in switch_write.go.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// SwitchAsk is what a switch is asked: the project found from Start, its pin
// at PinFile, read through Project; and the release switched to, named as a
// pin names one: its rulebook, where it is fetched from, its version and its
// content hash.
type SwitchAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	Rulebook       string
	Source         string
	Version        string
	ContentHash    string
	// Publishers are those whose checks in the target the command says yes to.
	Publishers []string
	// HeldLine is the line to apply with the target's version and its
	// fingerprint typed; nil leaves the ask's line.
	HeldLine func(version, fingerprint string) (string, error)
	// Line makes a command line of the plan; without it the plan names no
	// install line.
	Line LineMaker

	// keep takes the weaker lines open to ask.
	keep *keeping
}

// switchWord is the command's own word, where it reads as an upgrade does.
const switchWord = "switch"

// switchStop is a project a switch will not plan for, in the form of an
// upgrade's stop, so what reads a release for either command ends in one.
type switchStop = upgradeStop

// errSwitched is the cause of the stop of a project that is at the target
// already, which under the lock is another run's switch made first.
var errSwitched = errors.New("the project is at the release switched to")

// switching is one reading of the project for a switch: what an upgrade's
// holds, and what the plan of a switch is made of.
type switching struct {
	upgrading
	move project.SwitchInput
}

// Switch is the change that moves the project sa names to the release sa
// names: the pin and its skips, the baselines, what the target's source
// withdraws, the files the target places, the harnesses' files, the lock, and
// the line of the yes in the project's history, last. The project is read again
// under the lock, and a file that changed after it was read is refused. A pin
// that names a folder, a target of the rulebook the project pins already, one
// that is not a version, one no pin can name, before its source is asked, one
// that is withdrawn or is not listed, and a release that is not the one its hash
// holds are refused. A target that lacks a part, a kind, a tag or a place the
// pin names is not ready, before anything is written. A yes to a publisher
// counts for the rulebook it was said for, so each check of the target wants
// one, and an apply without it is refused. A switch is hard to take back, so the
// apply asks for the target's name (cli.commands.3). Any of these stops is not
// ready instead where a run of the project is open. What the run says is masked
// by the names list, and one that cannot be read ends it first.
func Switch(ctx context.Context, p port.Ports, ask model.ChangeAsk, sa SwitchAsk) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	names, _, err := readBookNames(p.Owned, sa.Project.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	// the lock written is the one the release left is read at
	sa.Project.Files.Lock = project.LockPath
	sa.keep = newKeeping(p, "", names.Mask)
	first, err := readSwitch(ctx, p, who, sa, names)
	if err != nil {
		return switchStopped(ctx, p, ask, sa, err)
	}
	// a tag moved after the plan is refused by the line, not followed
	if sa.HeldLine != nil {
		if ask.Applies, err = sa.HeldLine(first.move.To.Version, first.move.Fingerprint); err != nil {
			return nil, nil, fmt.Errorf("the line to apply: %w", err)
		}
	}
	cur := first
	var ch *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: switchScope(first.folder, sa),
		Name:  sa.Rulebook,
		Plan: func(ctx context.Context) (model.Plan, error) {
			s, err := readSwitch(ctx, p, who, sa, names)
			if err != nil && !errors.Is(err, errSwitched) {
				return model.Plan{}, upgradePlanError(err)
			}
			pl := model.Plan{Command: ask.Command, Yes: &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: ask.Command}}
			if err != nil {
				// another run switched the project first: the plan is empty, so
				// this one ends done
				cur.targets = nil
				return pl, nil
			}
			cur = s
			if err := refusedOpen(ask.Applies, s.code, s.plugins); ch.applying && err != nil {
				return model.Plan{}, err
			}
			pl.Inputs = s.inputs
			pl.Delta, pl.Sections = s.planned(names.Mask)
			return pl, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.targets, nil },
		Record: func(y model.Yes) (model.Target, error) {
			return format.ProjectRecord(p.Tree, p.Schema, first.root, first.folder,
				format.Entry{Kind: switchWord, Entity: "release:" + sa.Rulebook + "@" + sa.Version}, cur.code.entries()...)(y)
		},
	}
	ch = NewChange(p, first.root, spec)
	ch.lateScope(func() []string {
		return append(rootScope(p.Tree, first.root, first.folder, sa.Project.Files.Lock), cur.folders...)
	})
	ch.ask(sa.keep)
	ch.closing = func() (string, string) {
		return cur.closing(ch.ran)
	}
	ch.notes = func() []string { return cur.notes }
	ch.moved = func() AskedLines { return cur.moved }
	ch.asked = func() []model.WiringLine { return cur.asked }
	ch.unanswered = func() (string, wayOn) { return firstOpen(cur.code, ask.Applies, cur.plugins) }
	return ch, nil, nil
}

// switchStopped ends a switch whose first reading stopped on err: as err says,
// or not ready while a run of the project is open. The pin is written before the
// lock, so what a killed switch left reads as a pin to put back by hand or as a
// project that is at the target.
func switchStopped(ctx context.Context, p port.Ports, ask model.ChangeAsk, sa SwitchAsk, err error) (*Change, *model.Refusal, error) {
	if open, unread := openAtPin(ctx, p, ask, sa.Project.NamesFile, sa.Start, sa.PinFile); open != nil || unread != nil {
		return nil, open, unread
	}
	r, _, err := switchEnding(err)
	return nil, r, err
}

// closing is an upgrade's closing words over the one project a switch moves.
func (s switching) closing(run string) (what, next string) {
	return upgradingAll{each: []upgrading{s.upgrading}, folder: s.folder}.closing(run)
}

// switchScope are the files a switch of the project in folder may write: an
// upgrade's, and the baselines.
func switchScope(folder string, sa SwitchAsk) []string {
	out := upgradeScope(folder, UpgradeAsk{PinFile: sa.PinFile, Project: sa.Project})
	if file := sa.Project.Files.Baselines; file != "" {
		out = append(out, path.Join(folder, file))
	}
	return out
}

// planned is the plan of s, each section with the form a screen shows, its
// words through say.
func (s switching) planned(say func(string) string) (model.Delta, []model.Section) {
	delta, sections := project.PlanSwitch(s.move)
	for i, section := range sections {
		shown := model.Section{Title: section.Title}
		if section.Title == project.UpgradePlaced {
			shown.Lines = s.move.Placed.LinesSaid(say)
		} else {
			for _, line := range section.Lines {
				shown.Lines = append(shown.Lines, saidSentence(line, say))
			}
		}
		sections[i].Shown = &shown
	}
	delta.Changes = append(delta.Changes, s.agents.Delta.Changes...)
	sections = slices.Concat(sections, s.code.sections(), s.agents.Sections, s.plugins.sections(), s.places, s.onCI, s.weaker)
	if len(s.runLines.Lines) > 0 {
		sections = append(sections, s.runLines)
	}
	return delta, sections
}

// readSwitch is what readSwitched reads, a stop said with the names of the list
// and each login hidden.
func readSwitch(ctx context.Context, p port.Ports, who string, sa SwitchAsk, names *format.Names) (switching, error) {
	s, err := readSwitched(ctx, p, who, sa, func(word string) string { return upgradeWord(names, word) }, names.Mask)
	return s, saidStop(p.Owned, sa.Project.NamesFile, names, "gragas "+switchWord, err)
}

// readSwitched reads what a switch plans from, and makes the files its yes
// writes, by who: the project at its pin, its records, the release it leaves,
// what the target's source lists and withdraws, and the target. The files' own
// digests are taken before the source is read, so one changed during the fetch
// is one the plan does not hold.
func readSwitched(ctx context.Context, p port.Ports, who string, sa SwitchAsk, said sayer, say func(string) string) (switching, error) {
	if err := ctx.Err(); err != nil {
		return switching{}, err
	}
	// neither is ever an address: each is refused below
	sa.Version, sa.ContentHash = ShownWord(sa.Version), ShownWord(sa.ContentHash)
	l, err := loadLocked(ctx, p, readersOf(p), sa.Project.NamesFile, sa.Start, sa.PinFile)
	if hint, refused := copyHint(err); refused {
		return switching{}, &switchStop{word: model.Refused, msg: Reason(err), wayOn: toType(hint), cause: err}
	}
	if err != nil {
		return switching{}, projectNotReady(err)
	}
	if err := switchable(l, sa); err != nil {
		return switching{}, err
	}
	if l.Records, err = projectRecords(p, sa.Project.NamesFile, l, sa.Project.Files); err != nil {
		return switching{}, projectNotReady(err)
	}
	from, err := leftRelease(ctx, p, sa.Project.Releases, l)
	if err != nil {
		return switching{}, err
	}
	to := l.Pin
	to.Rulebook, to.Source, to.Version = sa.Rulebook, sa.Source, sa.Version
	w := switchWrite{left: l,
		by: model.Stamp{By: who, On: p.Clock.Now().UTC().Format(time.DateOnly)},
		r: upgradeRead{word: switchWord, p: p, lock: l.Records.Lock, lockFile: path.Join(l.Folder, project.LockPath),
			l:   project.Loaded{Root: l.Root, Pin: to, PinPath: l.PinPath, Folder: l.Folder, Records: l.Records},
			ask: sa.Project, publishers: sa.Publishers, keep: sa.keep, said: said, say: say, line: sa.Line},
	}
	if err := w.read(); err != nil {
		return switching{}, err
	}
	if file := besidePin(l, sa.Project.Files.Baselines); file != "" {
		if w.ledger, err = projectFile(p.Tree, l.Root, file); err != nil {
			return switching{}, err
		}
	}
	if w.ledger.exists {
		if w.record, err = parseRecord(p.Owned, sa.Project.NamesFile, w.ledger.file, w.ledger.data); err != nil {
			return switching{}, projectNotReady(err)
		}
	}
	// a source with a secret in it is one no pin holds, and is not asked
	if _, err := w.nextPin(); err != nil {
		return switching{}, err
	}
	got, err := w.r.switchedTo(ctx, sa.ContentHash)
	if err != nil {
		return switching{}, err
	}
	got.from = from
	return w.made(ctx, got)
}

// switchEnding is how a switch that read err ends, as an upgrade ends: nothing
// for nil, a refusal and that it is one for a stop, and err itself otherwise.
func switchEnding(err error) (*model.Refusal, bool, error) { return upgradeEnding(err) }

// heldOr is err as a switch ends on it: a release refused, one whose copy
// is not held to the fingerprint wanted or whose bundle changed after it was,
// ends refused, naming the field to hold to its maintainer's hash, since
// fetching it again does not mend it; one that does not show it was
// built ends refused on wayOut's words. Any other error is itself.
func heldOr(err error, pin pinned) error {
	if !RefusedRelease(err) {
		return err
	}
	return &switchStop{word: model.Refused, msg: err.Error(), cause: err,
		wayOn: advise(wayOut(err, pin, holdHint(pin)))}
}

// heldAs is nil when the release read for pin is the rulebook pin names: a
// stop, refused, when its bundle names another. The name picks the map a
// switch reads and is the rulebook its pin will name, so it is held to the
// bundle's identity, never taken as typed; with both sides held, the stop
// for the same rulebook (switchable) holds of the identities too.
func heldAs(name string, pin pinned) error {
	if name == pin.rulebook {
		return nil
	}
	return &switchStop{word: model.Refused,
		msg:   fmt.Sprintf("the %s read for %s %s is the rulebook %s", pin.role, pin.rulebook, pin.version, name),
		wayOn: advise(holdHint(pin))}
}

// switchable is nil when the project l can be switched to the release sa
// names: a stop when its pin names a folder, which has no release to leave,
// the target is the rulebook it pins already, which is an upgrade, or the
// target names no version.
func switchable(l project.Loaded, sa SwitchAsk) error {
	switch {
	case !versionText(sa.Version):
		return &switchStop{word: model.Refused, wayOn: advise("name the release to switch to by its version, as 1.2.0"),
			msg: fmt.Sprintf("the switch names %s at %q, which is not a version", ShownWord(sa.Rulebook), ShownWord(sa.Version))}
	case l.Pin.Version == "":
		return &switchStop{word: model.Refused, wayOn: toType("gragas status"),
			msg: l.PinPath + " names the rulebook's folder " + l.Pin.Source + ", read as it stands: a switch moves from a release, and there is none to leave"}
	case sa.Rulebook == l.Pin.Rulebook:
		var made error
		if l.Pin.Version == sa.Version && l.Records.Lock.ReleaseFingerprint() == sa.ContentHash {
			made = errSwitched
		}
		return &switchStop{word: model.Refused, wayOn: toType("gragas status"), cause: made,
			msg: fmt.Sprintf("%s pins %s already: moving to another release of the same rulebook is an upgrade, not a switch", l.PinPath, l.Pin.Rulebook)}
	}
	return nil
}
