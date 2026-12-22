package coreapi

// gragas upgrade: the plan of moving a project's lock from the release it
// holds to a newer one (spec 15.3, S43, S71): the installed build's, the one
// given, the pin's, or the newest its source lists (upgrade_target.go). This
// build plans it and writes nothing in the project. Both releases are fetched
// from the pin's source into the releases cache, and each is held there.

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// UpgradeAsk is what an upgrade is asked: the project found from Start, its
// pin at PinFile, read through Project.
type UpgradeAsk struct {
	Start, PinFile string
	// Version is the release given on the command, "" for none, and
	// ContentHash the hash its tree must have, "" for none.
	Version, ContentHash string
	Project              ProjectAsk
}

// ErrNothingToUpgrade is an upgrade whose lock already holds its target, or
// whose pin names a folder: it ends done, saying why.
var ErrNothingToUpgrade = errors.New("nothing to upgrade")

// upToDate is ErrNothingToUpgrade with its words.
type upToDate struct{ msg string }

func (e *upToDate) Error() string { return e.msg }
func (e *upToDate) Unwrap() error { return ErrNothingToUpgrade }

// upgradeStop is a project an upgrade will not plan for: the word it ends on,
// what it found, and the line to type.
type upgradeStop struct {
	word      model.Word
	msg, hint string
}

func (e *upgradeStop) Error() string { return e.msg }

// statusLine is the line an upgrade refused on a project's own files names:
// status says what the pin and the lock hold.
const statusLine = "gragas status"

// upgrading is one reading of the project for an upgrade.
type upgrading struct {
	root   model.Root
	lock   string
	inputs []model.Input
	in     project.UpgradeInput
}

// Upgrade is the change that plans moving the project ua names from the
// release its lock holds to its target. A project with no lock is not ready,
// offering init, and so is one whose source, plugins or releases cannot be
// read. A lock that names another rulebook, a target that is older, withdrawn
// or not listed, an installed build that is not the release chosen, a release or
// an installed file that is not the one a record holds, and a placed file
// someone changed or wrote are refused.
// A target the lock holds, or a pin that names a folder, is
// ErrNothingToUpgrade.
func Upgrade(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua UpgradeAsk) (*Change, *model.Refusal, error) {
	first, err := readUpgrade(ctx, p, ua)
	if r, stopped, err := upgradeEnding(err); stopped || err != nil {
		return nil, r, err
	}
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.lock},
		Plan: planRead(ask.Command, func(ctx context.Context) (project.UpgradeInput, []model.Input, error) {
			u, err := readUpgrade(ctx, p, ua)
			return u.in, u.inputs, err
		}, project.PlanUpgrade),
		// the plan writes nothing in this build
		Render: func(model.Delta) ([]model.Target, error) { return nil, nil },
	}
	return NewChange(p, first.root, spec), nil, nil
}

// upgradeEnding is err as the refusal an upgrade ends on, a stop in its own
// words, and whether it is one; any other error is passed on.
func upgradeEnding(err error) (*model.Refusal, bool, error) {
	stop, ok := errors.AsType[*upgradeStop](err)
	if ref, refused := errors.AsType[*apply.RefusedError](err); refused {
		stop, ok = &upgradeStop{word: model.Refused, msg: ref.Reason, hint: ref.Hint}, true
	}
	if nr, notReady := errors.AsType[*apply.NotReadyError](err); notReady {
		stop, ok = &upgradeStop{word: model.NotReady, msg: nr.Reason, hint: nr.Hint}, true
	}
	if !ok {
		return nil, false, err
	}
	r, nerr := model.NewRefusal(stop.word, stop.msg, nil, stop.hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// readUpgrade reads what an upgrade plans from: the project's pin and records,
// the release its lock holds, what the source lists and withdraws, the
// installed builds, and the target those choose, held to every record of it.
func readUpgrade(ctx context.Context, p port.Ports, ua UpgradeAsk) (upgrading, error) {
	if err := ctx.Err(); err != nil {
		return upgrading{}, err
	}
	pask := ua.Project
	if pask.Files.Lock == "" {
		return upgrading{}, errors.New("the command names no lock file")
	}
	l, err := project.LoadPin(p.Tree, p.FileNames, ua.Start, ua.PinFile)
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	rec, err := project.ReadRecords(p.Tree, l, project.Names(pask.Files))
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	lockFile := path.Join(l.Folder, pask.Files.Lock)
	if err := upgradable(l, rec.Lock, lockFile, ua.Version); err != nil {
		return upgrading{}, err
	}
	r := upgradeRead{p: p, l: l, lock: rec.Lock, lockFile: lockFile, ask: pask, given: ua.Version, givenHash: ua.ContentHash}
	in, to, err := r.input(ctx)
	if err != nil {
		return upgrading{}, err
	}
	in.Waivers = rec.Waivers.Waivers
	files, err := placesOf(p.Tree, to)
	if err != nil {
		return upgrading{}, refusedUpgrade(r.maintainer("to mend release "+in.To), "release %s of %s: %v", in.To, in.Rulebook, err)
	}
	const again = "gragas upgrade"
	if files, err = pask.own(p.Tree, l.Root, l.Folder, again).into(ctx, files, rec.Lock.Tools); err != nil {
		return upgrading{}, err
	}
	var placed []model.Input
	if in.Placed, placed, err = placing(p.Tree, l.Root, l.Folder, files, rec.Lock.Tools, again); err != nil {
		return upgrading{}, err
	}
	u := upgrading{root: l.Root, lock: lockFile, in: in, inputs: placed}
	for _, f := range []string{l.PinPath, lockFile} {
		data, err := p.Tree.Read(l.Root, f)
		if err != nil {
			return upgrading{}, fmt.Errorf("read %s: %w", f, err)
		}
		u.inputs = append(u.inputs, model.Input{Path: f, Digest: apply.DigestBytes(data)})
	}
	return u, nil
}

// input is what the plan is made from, the waivers aside: the release the lock
// holds and the target, each read and held, and how the target was chosen; and
// the target itself.
func (r upgradeRead) input(ctx context.Context) (project.UpgradeInput, pinnedRelease, error) {
	from, err := r.locked(ctx)
	if err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	src, err := r.source(ctx)
	if err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	builds, err := r.installed(ctx, from)
	if err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	t, err := r.choose(builds, src)
	if err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	if err := r.open(t, src); err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	newer := src.newest()
	if model.CompareVersions(newer, t.version) <= 0 {
		newer = ""
	}
	if t.version == r.lock.ReleaseVersion() {
		return project.UpgradeInput{}, pinnedRelease{}, r.atLock(t, builds, newer)
	}
	to, err := r.target(ctx, t, builds)
	if err != nil {
		return project.UpgradeInput{}, pinnedRelease{}, err
	}
	in := project.UpgradeInput{
		Rulebook: r.l.Pin.Rulebook, From: r.lock.ReleaseVersion(), To: t.version,
		Old: bundleBook(from.doc).Rules, New: bundleBook(to.doc).Rules,
		OldCode: codeOf(from.doc), NewCode: codeOf(to.doc),
		Withdrawn: "release " + t.version + " is not withdrawn, as the source's list says now",
		Chosen:    t.how, Newer: newer,
	}
	if r.l.Pin.Version != t.version {
		in.Pin = &project.PinMove{File: r.l.PinPath, From: r.l.Pin.Version, FromHash: r.l.Pin.ContentHash, Hash: to.held.Hash, By: project.BySource}
		if r.givenHash != "" {
			in.Pin.By = project.ByCommand
		}
	}
	return in, to, nil
}

// codeOf is the checker code doc ships, by name, publisher and digest.
func codeOf(doc mc.BundleDocument) []project.CheckerCode {
	out := make([]project.CheckerCode, 0, len(doc.CheckerCode))
	for _, c := range doc.CheckerCode {
		out = append(out, project.CheckerCode{Name: string(c.Name), Publisher: string(c.Publisher), Digest: string(c.Digest)})
	}
	return out
}
