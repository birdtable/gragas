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
	f.code, err = answerCode(f.Rulebook, f.Version,
		project.CodeAsk{Recorded: f.publishersThere(p, root), Given: f.Publishers, Code: codeOf(got.code)}, f.say)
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
	if err != nil || pin.Rulebook != f.Rulebook || pin.Source != f.Source {
		return nil
	}
	return pin.Publishers
}

// PublishersIn says yes to the publishers given in the project set up in root,
// for the checks of the release its pin and its lock hold: it writes those names
// to the pin and a history line for each check, and nothing else. A pin and a
// lock that hold two releases are refused, as the upgrade between them asks.
func PublishersIn(p port.Ports, root model.Root, ask ProjectAsk, l Lines, run, engine string) *Change {
	var targets []model.Target
	var code codeYes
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
		got, err := readHeld(ctx, p, ask.Releases, at, held.hash, engine)
		if err != nil {
			f := ProjectInit{Rulebook: say(at.Rulebook), Version: say(at.Version), say: say}
			return model.Plan{}, f.refusedPlan(planRefusal(err, sourceOf(at, held.hash, lockFingerprint), l.Command), l.Command, say)
		}
		code, err = answerCode(at.Rulebook, at.Version, project.CodeAsk{Recorded: at.Publishers, Given: ask.Publishers, Code: codeOf(got.code)}, say)
		if err != nil {
			return model.Plan{}, err
		}
		if err := code.refused(ch); err != nil {
			return model.Plan{}, err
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
			return format.ProjectRecord(p.Tree, p.Schema, root, "",
				format.Entry{Kind: "init", Entity: "release:" + at.Rulebook + "@" + at.Version}, code.entries()...)(y)
		},
	})
	ch.unanswered = func() (string, wayOn) { return code.unanswered(l.Applies) }
	return ch
}

// readHeld is the release pin names, held to the lock's fingerprint and to the
// gragas it asks for.
func readHeld(ctx context.Context, p port.Ports, rs Releases, pin model.Pin, hash, engine string) (pinnedRelease, error) {
	of := sourceOf(pin, hash, lockFingerprint)
	of.engine = &engine
	return readPinned(ctx, p, rs, of)
}

// heldProject is a project whose pin and lock hold one release.
type heldProject struct {
	pin    model.Pin
	was    []byte // the pin's bytes
	hash   string // the fingerprint the lock holds
	inputs []model.Input
}

// heldPin is the project in root, whose lock must hold the release its pin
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
	if lock.Release != pin.Rulebook || lock.ReleaseVersion() != pin.Version {
		way := advise("take the pin's release with gragas upgrade and the same " + publisherFlag)
		if flags, whole := project.PublisherFlags(given, say); whole {
			way = toType("gragas upgrade" + flags)
		}
		return heldProject{}, &apply.RefusedError{Reason: projectPinPath + " and " + projectLockPath + " hold two releases, and a yes is for the checks of one", Hint: way.hint, Advice: way.advice}
	}
	return heldProject{pin: pin, was: data, hash: lock.Fingerprint, inputs: []model.Input{{Path: projectPinPath, Digest: apply.DigestBytes(data)}, {Path: projectLockPath, Digest: before}}}, nil
}

// taking is the pin with the publishers of code's yes, and the change it is: no
// file and no change where the pin names them all.
func (a heldProject) taking(code codeYes) ([]model.Target, model.Delta, error) {
	if !code.moves() {
		return nil, model.Delta{}, nil
	}
	pin := a.pin
	pin.Publishers = code.answer.Publishers
	data, err := plannedPin(projectPinPath, a.was, pin)
	if err != nil {
		return nil, model.Delta{}, err
	}
	move := project.PublishersMove{File: projectPinPath, From: a.pin.Publishers, To: pin.Publishers}
	return []model.Target{{Path: projectPinPath, Before: a.inputs[0].Digest, Data: data}}, model.Delta{Changes: []model.Change{move.Change()}}, nil
}
