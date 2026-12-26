package coreapi

// gragas switch: the plan of moving a project from the rulebook it pins to
// another one (S28, S43, S71). This build plans it and writes nothing. Both
// releases are read from the releases cache alone, through readPinned, each
// held as every reading command holds a release: the project's to its lock's
// fingerprint, the target's to the content hash the switch is given. Nothing
// is fetched.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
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
}

// switchStop is a project a switch will not plan for: the word it ends on,
// what it found, and what to do.
type switchStop struct {
	word model.Word
	msg  string
	wayOn
	// cause is the release refused that the stop is over, nil for none.
	cause error
}

func (e *switchStop) Error() string { return e.msg }
func (e *switchStop) Unwrap() error { return e.cause }

// switching is one reading of the project for a switch.
type switching struct {
	root   model.Root
	pin    string
	inputs []model.Input
	in     project.SwitchInput
	code   codeYes
}

// Switch is the change that plans moving the project sa names to the
// release sa names. A pin that names a folder, a target of the rulebook the
// project pins already, and a target that is not a version are refused; a
// release the cache does not hold, or holds unlike its content hash, is
// refused as readPinned says. A yes to a publisher counts for the rulebook it
// was said for, so each check of the target wants one, and an apply without it
// is refused. The thing a switch removes is the rulebook the
// project leaves for the target, so the apply asks for the target's name
// (cli.commands.3); this build plans and writes nothing.
func Switch(ctx context.Context, p port.Ports, ask model.ChangeAsk, sa SwitchAsk) (*Change, *model.Refusal, error) {
	first, err := readSwitch(ctx, p, sa)
	if r, stopped, err := switchEnding(err); stopped || err != nil {
		return nil, r, err
	}
	cur := first
	var ch *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.pin},
		Name:  sa.Rulebook,
		Plan: planRead(ask.Command, func(ctx context.Context) (project.SwitchInput, []model.Input, error) {
			s, err := readSwitch(ctx, p, sa)
			if err != nil {
				return project.SwitchInput{}, nil, err
			}
			cur = s
			return s.in, s.inputs, s.code.refused(ch)
		}, func(in project.SwitchInput) (model.Delta, []model.Section) {
			delta, sections := project.PlanSwitch(in)
			return delta, append(sections, cur.code.sections()...)
		}),
		// the plan writes nothing in this build
		Render: func(model.Delta) ([]model.Target, error) { return nil, nil },
	}
	ch = NewChange(p, first.root, spec)
	ch.unanswered = func() (string, wayOn) { return cur.code.unanswered(ask.Applies) }
	return ch, nil, nil
}

// switchEnding is err as the refusal a switch ends on: a stop in its own
// words. Any other error is returned as it is.
func switchEnding(err error) (*model.Refusal, bool, error) {
	if err == nil {
		return nil, false, nil
	}
	stop, ok := errors.AsType[*switchStop](err)
	if !ok {
		return nil, false, err
	}
	return stop.refusal(stop.word, stop.msg)
}

// readSwitch reads what a switch plans from: the project at its pin, its
// records, the release the pin names and the target, each from the cache
// and held, and the inputs the plan depends on.
func readSwitch(ctx context.Context, p port.Ports, sa SwitchAsk) (switching, error) {
	if err := ctx.Err(); err != nil {
		return switching{}, err
	}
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
	rec, err := projectRecords(p, sa.Project.NamesFile, l, sa.Project.Files)
	if err != nil {
		return switching{}, projectNotReady(err)
	}
	rs := sa.Project.Releases
	rs.Fetch = false
	// the lock loadLocked read the release at, whatever files the caller names
	lock, err := fetchLock(p, sa.Project.NamesFile, sa.Start, sa.PinFile)
	if err != nil {
		return switching{}, projectNotReady(err)
	}
	fromPin := pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source,
		hash: lock.Fingerprint, commit: lockCommit(l, lock), field: lockFingerprint}
	from, err := readPinned(ctx, p, rs, fromPin)
	if err != nil {
		return switching{}, heldOr(err, fromPin)
	}
	toPin := pinned{role: "target", rulebook: sa.Rulebook, version: sa.Version, source: sa.Source,
		hash: sa.ContentHash, field: "the switch's content hash"}
	to, err := readPinned(ctx, p, rs, toPin)
	if err != nil {
		return switching{}, heldOr(err, toPin)
	}
	fromBook, toBook := from.book, to.book
	if err := heldAs(fromBook.Identity.Name, fromPin); err != nil {
		return switching{}, err
	}
	if err := heldAs(toBook.Identity.Name, toPin); err != nil {
		return switching{}, err
	}
	code, err := answerCode(sa.Rulebook, sa.Version, project.CodeAsk{Given: sa.Publishers, Code: codeOf(to.code)}, sayer(rs.Say).say)
	if refused, ok := errors.AsType[*apply.RefusedError](err); ok {
		return switching{}, &switchStop{word: model.Refused, msg: refused.Reason, hint: refused.Hint, advice: refused.Advice, cause: err}
	}
	if err != nil {
		return switching{}, err
	}
	rank := newRankers(p.Plugins, l.Root).reading(fromBook.Identity).of(ctx)
	s := switching{root: l.Root, pin: l.PinPath, code: code, in: project.SwitchInput{
		From: project.SwitchSide{Rulebook: l.Pin.Rulebook, Version: l.Pin.Version, Rules: fromBook.Rules, Maps: from.maps},
		To:   project.SwitchSide{Rulebook: sa.Rulebook, Version: sa.Version, Rules: toBook.Rules, Maps: to.maps},
		Guess: func(left model.Rule, arrived []model.Rule) (model.RuleID, model.MapMark, bool) {
			return link.Guess(rank, left, arrived)
		},
		Waivers: rec.Waivers.Waivers, Baselines: rec.Baselines.Baselines,
	}}
	files := []string{l.PinPath}
	if f := sa.Project.Files.Lock; f != "" {
		files = append(files, path.Join(l.Folder, f))
	}
	for i, f := range files {
		data, err := p.Tree.Read(l.Root, f)
		if i > 0 && errors.Is(err, fs.ErrNotExist) {
			// no lock yet: the plan depends on its absence, which the
			// apply reads again
			continue
		}
		if err != nil {
			return switching{}, fmt.Errorf("read %s: %w", f, err)
		}
		s.inputs = append(s.inputs, model.Input{Path: f, Digest: apply.DigestBytes(data)})
	}
	return s, nil
}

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
			msg: l.PinPath + " names the rulebook's folder " + l.Pin.Source + ", read as it stands: a switch plans from a release, and there is none to leave"}
	case sa.Rulebook == l.Pin.Rulebook:
		return &switchStop{word: model.Refused, wayOn: toType("gragas status"),
			msg: fmt.Sprintf("%s pins %s already: moving to another release of the same rulebook is an upgrade, not a switch", l.PinPath, l.Pin.Rulebook)}
	}
	return nil
}
