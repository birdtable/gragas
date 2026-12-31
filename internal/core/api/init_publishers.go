package coreapi

// The yes of init to the publishers of a release's checks: with the project it
// sets up, and alone in a project that is set up already.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// answering is f with what its publishers come to over got, the release read.
func (f ProjectInit) answering(p port.Ports, root model.Root, got pinnedRelease) (ProjectInit, error) {
	var err error
	f.code, err = f.answerEach(p, root, got)
	return f, err
}

// publishersThere are the publishers the pin in root names, where that pin
// follows the form's rulebook from the form's source: a yes to a publisher is
// for one rulebook from one source. A pin that says another, that is refused
// or that can't be read gives none, so each check is asked for.
func (f ProjectInit) publishersThere(p port.Ports, root model.Root) []string {
	data, err := p.Tree.Read(root, projectPinPath)
	if err != nil {
		return nil
	}
	pin, err := project.ParsePin(p.FileNames, projectPinPath, data)
	if err != nil {
		return nil
	}
	for _, e := range pin.Entries() {
		if e.Rulebook == f.Rulebook && e.Source == f.Source {
			return e.Publishers
		}
	}
	return nil
}

// PublishersIn says yes to the publishers given in the project set up in root,
// for the checks of the release its pin and its lock hold: it writes those names
// to the pin and a history line for each check, and nothing else. A pin and a
// lock that hold two releases are refused, as the upgrade between them asks.
func PublishersIn(p port.Ports, root model.Root, ask ProjectAsk, l Lines, run, engine string) *Change {
	var targets []model.Target
	var code codeYeses
	var at model.Pin
	var ch *Change
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		say, err := planWords(p.Owned, ask.NamesFile)
		if err != nil {
			return model.Plan{}, err
		}
		held, err := heldPin(p, root, ask.Publishers, say)
		if err != nil {
			return model.Plan{}, err
		}
		at = held.pin
		code, err = answerPublishers(ctx, p, ask, held, runAs{l.Command, engine}, say)
		if err != nil {
			return model.Plan{}, err
		}
		if ch.applying {
			if err := code.refusal(ch.spec.Applies); err != nil {
				return model.Plan{}, err
			}
		}
		pl := model.Plan{Inputs: held.inputs, Yes: &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: l.Command}}
		if targets, pl.Delta, err = held.taking(code); err != nil {
			return model.Plan{}, err
		}
		pl.Sections = code.sections()
		return pl, nil
	}
	ch = NewChange(p, root, Spec{
		Command: l.Command, Applies: l.Applies, Engine: engine, Run: run,
		Scope:  []string{projectPinPath, format.ProjectHistoryFile},
		Plan:   plan,
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
		Record: func(y model.Yes) (model.Target, error) {
			taken := publisherEntries(at, code)
			return format.ProjectRecord(p.Tree, p.Schema, root, "", taken[0], taken[1:]...)(y)
		},
	})
	ch.unanswered = func() (string, wayOn) { return code.unanswered(l.Applies) }
	return ch
}

// runAs is the command a run was typed as, and the engine that runs it.
type runAs struct{ command, engine string }

// answerPublishers is what the publishers given answer of the code each entry
// of the held pin has checks by.
func answerPublishers(ctx context.Context, p port.Ports, ask ProjectAsk, held heldProject, as runAs, say func(string) string) (codeYeses, error) {
	at := held.pin
	command, engine := as.command, as.engine
	var asked []entryCode
	for i, e := range at.Entries() {
		one := project.Loaded{Pin: at}.Of(i).Pin
		got, err := readHeld(ctx, p, ask.Releases, one, held.hashes[i], engine)
		if err != nil {
			f := ProjectInit{Rulebook: say(e.Rulebook), Version: say(e.Version), say: say}
			return nil, f.refusedPlan(planRefusal(err, sourceOf(one, held.hashes[i], lockFingerprint), command), command, say)
		}
		asked = append(asked, entryCode{e.Rulebook, e.Version, e.Publishers, codeOf(got.code)})
	}
	if len(asked) == 1 {
		y, err := answerCode(at.Rulebook, at.Version, project.CodeAsk{Recorded: at.Publishers, Given: ask.Publishers, Code: asked[0].code}, say)
		return codeYeses{y}, err
	}
	return answerEntries(asked, ask.Publishers, say)
}

// publisherEntries are the history's rows of the publishers taken.
func publisherEntries(at model.Pin, code codeYeses) []format.Entry {
	var taken []format.Entry
	for i, e := range at.Entries() {
		if code[i].moves() || len(at.More) == 0 {
			taken = append(taken, format.Entry{Kind: "init", Entity: "release:" + e.Rulebook + "@" + e.Version})
		}
	}
	taken = append(taken, code.entries()...)
	if len(taken) == 0 {
		// a yes the pin already holds: the record is asked for all the same
		e := at.Entries()[0]
		taken = []format.Entry{{Kind: "init", Entity: "release:" + e.Rulebook + "@" + e.Version}}
	}
	return taken
}

// readHeld is the release pin names, held to the lock's fingerprint and to the
// gragas it asks for.
func readHeld(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, hash, engine string) (pinnedRelease, error) {
	of := sourceOf(pin, hash, lockFingerprint)
	of.engine = &engine
	return readPinned(ctx, p, rs, of)
}

// heldProject is a project whose pin and lock hold one release of each
// rulebook.
type heldProject struct {
	pin    model.Pin
	was    []byte   // the pin's bytes
	hashes []string // the fingerprint the lock holds for each entry
	inputs []model.Input
}

// heldPin is the project in root, whose lock must hold each release its pin
// names. given are the publishers of the line an upgrade would take.
func heldPin(p port.Ports, root model.Root, given []string, say func(string) string) (heldProject, error) {
	if err := publishersFormed(given); err != nil {
		return heldProject{}, err
	}
	data, err := p.Tree.Read(root, projectPinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return heldProject{}, &apply.NotReadyError{Reason: "the project has no " + projectPinPath, Hint: statusLine}
	}
	if err != nil {
		return heldProject{}, fmt.Errorf("%s could not be read: %w", projectPinPath, err)
	}
	if missing := project.MissingRulebooks(projectPinPath, data); missing != nil {
		return heldProject{}, planAnew(missing)
	}
	pin, ok := releasePin(p.FileNames, data)
	if !ok {
		return heldProject{}, &apply.NotReadyError{Reason: projectPinPath + " names no release, so there is no check of one to say yes to", Hint: statusLine}
	}
	lock, before, err := projectLockRecord(p.Tree, root)
	if err != nil {
		return heldProject{}, err
	}
	hashes := make([]string, 0, len(pin.Entries()))
	for i := range pin.Entries() {
		one := project.Loaded{Pin: pin, Records: project.Records{Lock: &lock}}.Of(i)
		held := one.Records.Lock
		if held.First().Release != one.Pin.Rulebook || held.ReleaseVersion() != one.Pin.Version {
			way := advise("take the pin's release with gragas upgrade and the same " + publisherFlag)
			if flags, whole := project.PublisherFlags(given, say); whole {
				way = toType("gragas upgrade" + flags)
			}
			return heldProject{}, &apply.RefusedError{Reason: projectPinPath + " and " + projectLockPath + " hold two releases, and a yes is for the checks of one", Hint: way.hint, Advice: way.advice}
		}
		hashes = append(hashes, held.First().Fingerprint)
	}
	return heldProject{pin: pin, was: data, hashes: hashes, inputs: []model.Input{{Path: projectPinPath, Digest: apply.DigestBytes(data)}, {Path: projectLockPath, Digest: before}}}, nil
}

// taking is the pin with the publishers of code's yes, and the change it is: no
// file and no change where the pin names them all.
func (a heldProject) taking(code codeYeses) ([]model.Target, model.Delta, error) {
	if !code.moves() {
		return nil, model.Delta{}, nil
	}
	var pin model.Pin
	if len(code) == 1 {
		pin = a.pin
		pin.Publishers = code.publishersOf(0)
	} else {
		pin = code.on(a.pin)
	}
	data, err := plannedPin(projectPinPath, a.was, pin)
	if err != nil {
		return nil, model.Delta{}, err
	}
	var changes []model.Change
	for i := range code {
		if !code[i].moves() {
			continue
		}
		move := project.PublishersMove{File: projectPinPath, From: a.pin.Entries()[i].Publishers, To: pin.Entries()[i].Publishers}
		change := move.Change()
		if len(code) > 1 {
			change.Field += " of " + code[i].rulebook
		}
		changes = append(changes, change)
	}
	return []model.Target{{Path: projectPinPath, Before: a.inputs[0].Digest, Data: data}}, model.Delta{Changes: changes}, nil
}
