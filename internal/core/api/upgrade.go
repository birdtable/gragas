package coreapi

// gragas upgrade: moving a project's lock from the release it holds to a newer
// one (spec 15.3, S43, S71): the installed build's, the one given, the pin's,
// or the newest its source lists (upgrade_target.go). Both releases are
// fetched from the pin's source into the releases cache, and each is held
// there. What the yes writes is made in upgrade_write.go.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// UpgradeAsk is what an upgrade is asked: the project found from Start, its
// pin at PinFile, read through Project.
type UpgradeAsk struct {
	Start, PinFile string
	// InRulebook says Start holds a rulebook of its own, so check reads that and
	// no pin there: the upgrade then sends nobody to init (notByInit).
	InRulebook bool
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
	// cause is what errors.Is finds in the stop, nil for none.
	cause error
}

// errNoLock is the cause of the stop of a project that has no lock.
var errNoLock = errors.New("the project has no lock")

func (e *upgradeStop) Error() string { return e.msg }
func (e *upgradeStop) Unwrap() error { return e.cause }

// statusLine is the line an upgrade refused on a project's own files names:
// status says what the pin and the lock hold.
const statusLine = "gragas status"

// upgrading is one reading of the project for an upgrade: the project, the
// files the plan depends on, what the plan is made of, and the files its yes
// writes.
type upgrading struct {
	root    model.Root
	folder  string
	inputs  []model.Input
	in      project.UpgradeInput
	targets []model.Target
	// agents is what the plan says of the harnesses' files, and folders where
	// those are written.
	agents              model.Plan
	folders, lost, kept []string
}

// Upgrade is the change that moves the project ua names from the release its
// lock holds to its target: the waivers the move re-keys or closes, what the
// source withdraws, the pin when it names another release, the files the
// target places, the lock, and the line of the yes in the project's history,
// last. The project is read again under the lock, and a file that changed
// after it was read is refused. A project with no lock is not ready, offering
// init, and so is one whose source, plugins or releases cannot be read. A lock
// that names another rulebook, a waivers file an earlier gragas wrote, a target
// that is older, withdrawn or not listed, an installed build that is not the
// release chosen, a release or an installed file that is not the one a record
// holds, and a placed file someone changed or wrote are refused. A target the
// lock holds, or a pin that names a folder, is ErrNothingToUpgrade.
func Upgrade(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua UpgradeAsk) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	first, err := readUpgrade(ctx, p, who, ua)
	if r, stopped, err := upgradeEnding(err); stopped || err != nil {
		return nil, r, err
	}
	cur := first
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: append(upgradeScope(first.folder, ua), first.folders...),
		Plan: func(ctx context.Context) (model.Plan, error) {
			u, err := readUpgrade(ctx, p, who, ua)
			if err != nil && !errors.Is(err, ErrNothingToUpgrade) {
				return model.Plan{}, upgradePlanError(err)
			}
			pl := model.Plan{Command: ask.Command, Yes: &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: ask.Command}}
			if err != nil {
				// another run moved the project first: the plan is empty, so
				// this one ends done
				cur.targets = nil
				return pl, nil
			}
			cur = u
			pl.Inputs = u.inputs
			pl.Delta, pl.Sections = project.PlanUpgrade(u.in)
			pl.Delta.Changes = append(pl.Delta.Changes, u.agents.Delta.Changes...)
			pl.Sections = append(pl.Sections, u.agents.Sections...)
			return pl, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.targets, nil },
		Record: func(y model.Yes) (model.Target, error) {
			return format.ProjectRecord(p.Tree, p.Schema, first.root, first.folder,
				format.Entry{Kind: "upgrade", Entity: "release:" + cur.in.Rulebook + "@" + cur.in.To})(y)
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) {
		return "the project is at release " + cur.in.To + " of " + cur.in.Rulebook + alsoLeft(cur.kept) + putBack(cur.lost, ch.ran), "gragas check"
	}
	return ch, nil, nil
}

// upgradePlanError is err as the plan under the lock ends on it: a project
// that is not ready says so, and any other error is itself.
func upgradePlanError(err error) error {
	if stop, ok := errors.AsType[*upgradeStop](err); ok && stop.word == model.NotReady {
		return &apply.NotReadyError{Reason: stop.msg, Hint: stop.hint}
	}
	return err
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
	// A harness file's refusal may name no line, so status is the hint.
	hint := stop.hint
	if hint == "" {
		hint = statusLine
	}
	r, nerr := model.NewRefusal(stop.word, stop.msg, nil, hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// readUpgrade is what readMove reads. Where it stops on what init would cure, in
// a folder that holds a rulebook, the stop says so instead (notByInit).
func readUpgrade(ctx context.Context, p port.Ports, who string, ua UpgradeAsk) (upgrading, error) {
	u, err := readMove(ctx, p, who, ua)
	return u, ua.notByInit(err)
}

// readMove reads what an upgrade plans from: the project's pin and records,
// the release its lock holds, what the source lists and withdraws, the
// installed builds, and the target those choose, held to every record of it;
// and it makes the files the yes writes, by who. The pin's and the records'
// digests are taken before the source is read, so a file changed during the
// fetch is one the plan does not hold.
func readMove(ctx context.Context, p port.Ports, who string, ua UpgradeAsk) (upgrading, error) {
	if err := ctx.Err(); err != nil {
		return upgrading{}, err
	}
	// neither a version nor a hash is ever an address: each is refused below
	ua.Version, ua.ContentHash = ShownWord(ua.Version), ShownWord(ua.ContentHash)
	pask := ua.Project
	if pask.Files.Lock == "" {
		return upgrading{}, errors.New("the command names no lock file")
	}
	l, err := loadPin(p, pask.NamesFile, ua.Start, ua.PinFile)
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	rec, err := projectRecords(p, pask.NamesFile, l, pask.Files)
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	lockFile := path.Join(l.Folder, pask.Files.Lock)
	if err := upgradable(l, rec.Lock, lockFile, ua.Version); err != nil {
		if errors.Is(err, errNoLock) {
			err = unlocked(ctx, p, pask.Releases, l, err)
		}
		return upgrading{}, err
	}
	if old, there := oldRecord(p.Tree, l, pask.Files.Waivers); there {
		return upgrading{}, refusedUpgrade(carryOver(old, besidePin(l, pask.Files.Waivers)), "%s, so the waivers in it are not among those the upgrade re-keys or closes", unread(old))
	}
	r := upgradeRead{p: p, l: l, lock: rec.Lock, lockFile: lockFile, ask: pask, given: ua.Version, givenHash: ua.ContentHash}
	w := upgradeWrite{r: r, by: model.Stamp{By: who, On: p.Clock.Now().UTC().Format(time.DateOnly)}, waivers: rec.Waivers}
	if err := w.read(); err != nil {
		return upgrading{}, err
	}
	got, err := r.input(ctx)
	if err != nil {
		return upgrading{}, err
	}
	if err := w.place(ctx, got.to); err != nil {
		return upgrading{}, err
	}
	if err := w.harnesses(ctx, got.to); err != nil {
		return upgrading{}, err
	}
	return w.files(got)
}

// upgradeGot is what an upgrade read of the two releases: what its plan is
// made from, the waivers and the files aside, the source's word, and the
// target, read and held.
type upgradeGot struct {
	in  project.UpgradeInput
	src upgradeSource
	to  pinnedRelease
}

// input is what the plan is made from: the release the lock holds and the
// target, each read and held, and how the target was chosen.
func (r upgradeRead) input(ctx context.Context) (upgradeGot, error) {
	from, err := r.locked(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	src, err := r.source(ctx)
	if err != nil {
		return upgradeGot{}, err
	}
	builds, err := r.installed(ctx, from)
	if err != nil {
		return upgradeGot{}, err
	}
	t, err := r.choose(builds, src)
	if err != nil {
		return upgradeGot{}, err
	}
	if err := r.open(t, src); err != nil {
		return upgradeGot{}, err
	}
	newer := src.newest()
	if model.CompareVersions(newer, t.version) <= 0 {
		newer = ""
	}
	if t.version == r.lock.ReleaseVersion() {
		return upgradeGot{}, r.atLock(t, builds, newer)
	}
	to, err := r.target(ctx, t, builds)
	if err != nil {
		return upgradeGot{}, err
	}
	log, err := r.changelog(to)
	if err != nil {
		return upgradeGot{}, err
	}
	in := project.UpgradeInput{
		Rulebook: r.l.Pin.Rulebook, From: r.lock.ReleaseVersion(), To: t.version,
		Old: from.book.Rules, New: to.book.Rules,
		OldCode: codeOf(from.code), NewCode: codeOf(to.code), Changelog: log,
		Withdrawn: "release " + t.version + " is not withdrawn, as the source's list says now",
		Chosen:    t.how, Newer: newer,
	}
	if r.l.Pin.Version != t.version {
		in.Pin = &project.PinMove{File: r.l.PinPath, From: r.l.Pin.Version, FromHash: r.l.Pin.ContentHash, Hash: to.held.Hash, By: project.BySource}
		if r.givenHash != "" {
			in.Pin.By = project.ByCommand
		}
	}
	return upgradeGot{in: in, src: src, to: to}, nil
}

// codeOf is the checker code a release ships, by name, publisher and digest.
func codeOf(code []mc.CheckerCode) []project.CheckerCode {
	out := make([]project.CheckerCode, 0, len(code))
	for _, c := range code {
		out = append(out, project.CheckerCode{Name: string(c.Name), Publisher: string(c.Publisher), Digest: string(c.Digest)})
	}
	return out
}
