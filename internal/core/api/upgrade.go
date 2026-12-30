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
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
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
	// Publishers are the publishers of checks the command says yes to.
	Publishers []string
	// Checksums is the text of the named file of this gragas release's sums,
	// nil for none, which leaves the lock's gragas row as it is.
	Checksums []byte
	// Build is this build's version as it was stamped, which the ask's Engine
	// is not: that one holds the commit and the toolchain too.
	Build   string
	Project ProjectAsk
	// HeldLine is the line to apply with the release version and its
	// fingerprint typed; nil leaves the ask's line.
	HeldLine func(version, fingerprint string) (string, error)
	// Line makes a command line of the plan; without it the plan names no
	// install line.
	Line LineMaker

	// packages holds what the tags said in this run; Upgrade makes it.
	packages *upgradePackages
	// keep takes the weaker lines open to ask.
	keep *keeping
}

// ErrNothingToUpgrade is an upgrade whose lock already holds its target, or
// whose pin names a folder: it ends done, saying why.
var ErrNothingToUpgrade = errors.New("nothing to upgrade")

// upgradeStop is a project an upgrade will not plan for: the word it ends on,
// what it found, and what to do.
type upgradeStop struct {
	word model.Word
	msg  string
	wayOn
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
	code    codeYes
	plugins *pluginsYes
	// onCI says the line CI approves the lock's plugins with, where it changes.
	onCI []model.Section
	// weaker names each of the project's lines that is weaker than a rule.
	weaker  []model.Section
	targets []model.Target
	// agents is what the plan says of the harnesses' files, and folders where
	// those are written.
	agents model.Plan
	// runLines is what the plan says of the lines a CI job runs.
	runLines model.Section
	// row is what the plan says of the lock's gragas row.
	row model.Section
	// ci is what init says of the project's CI, where the lock gets its first
	// row, names hidden.
	ci model.ProjectWiring
	// moved are the lines that differ between the releases, and places what the
	// plan says of the places not named.
	moved  AskedLines
	places []model.Section
	// warning says that the tag of the release the lock keeps has moved.
	warning []model.Section
	// notes are the notes on the placed files, for the applied run.
	notes               []string
	asked               []model.WiringLine
	folders, lost, kept []string
}

// Upgrade is the change that moves the project ua names from the release its
// lock holds to its target: the skip lines the move re-keys, what the
// source withdraws, the pin when it names another release, the files the
// target places, the lock, and the line of the yes in the project's history,
// last. The project is read again under the lock, and a file that changed
// after it was read is refused. A project with no lock is not ready, offering
// init, and so is one whose source, plugins or releases cannot be read. A lock
// that names another rulebook, a target that is older, withdrawn or not
// listed, an installed build that is not the release chosen, a release or an
// installed file that is not the one a record holds, and a placed file someone
// changed or wrote are refused. A target the
// lock holds, or a pin that names a folder, is ErrNothingToUpgrade. What the run
// says is masked by the names list, and one that cannot be read ends it first.
func Upgrade(ctx context.Context, p port.Ports, ask model.ChangeAsk, ua UpgradeAsk) (*Change, *model.Refusal, error) {
	who, err := recorded(ask.Who)
	if err != nil {
		return nil, nil, err
	}
	names, _, err := readBookNames(p.Owned, ua.Project.NamesFile)
	if err != nil {
		return nil, nil, unreadNotReady(err)
	}
	ua.packages, ua.keep = &upgradePackages{}, newKeeping(p, "", names.Mask)
	first, err := readUpgrade(ctx, p, who, ua, names)
	if r, stopped, err := upgradeEnding(err); stopped || err != nil {
		return nil, r, err
	}
	// the line to apply names the release the plan is of and its fingerprint,
	// so a tag moved after the plan is refused by it, not followed
	if ua.HeldLine != nil {
		if ask.Applies, err = ua.HeldLine(first.in.To, first.in.Fingerprint); err != nil {
			return nil, nil, fmt.Errorf("the line to apply: %w", err)
		}
	}
	cur := first
	var ch *Change
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: append(upgradeScope(first.folder, ua), first.folders...),
		Plan: func(ctx context.Context) (model.Plan, error) {
			u, err := readUpgrade(ctx, p, who, ua, names)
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
			if err := refusedOpen(ask.Applies, u.code, u.plugins); ch.applying && err != nil {
				return model.Plan{}, err
			}
			pl.Inputs = u.inputs
			pl.Delta, pl.Sections = project.PlanUpgrade(u.in)
			pl.Delta.Changes = append(pl.Delta.Changes, u.agents.Delta.Changes...)
			pl.Sections = slices.Concat(pl.Sections, u.code.sections(), u.agents.Sections, u.plugins.sections(), u.places, u.onCI, []model.Section{u.row}, u.warning, u.weaker)
			if len(u.runLines.Lines) > 0 {
				pl.Sections = append(pl.Sections, u.runLines)
			}
			return pl, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return cur.targets, nil },
		Record: func(y model.Yes) (model.Target, error) {
			return format.ProjectRecord(p.Tree, p.Schema, first.root, first.folder,
				format.Entry{Kind: "upgrade", Entity: "release:" + cur.in.Rulebook + "@" + cur.in.To}, cur.code.entries()...)(y)
		},
	}
	ch = NewChange(p, first.root, spec)
	ch.ask(ua.keep)
	ch.closing = func() (string, string) { return cur.closing(ch.ran) }
	ch.notes = func() []string { return cur.notes }
	ch.ci = func() model.ProjectWiring { return cur.ci }
	ch.moved = func() AskedLines { return cur.moved }
	ch.asked = func() []model.WiringLine { return cur.asked }
	ch.unanswered = func() (string, wayOn) { return firstOpen(cur.code, ask.Applies, cur.plugins) }
	return ch, nil, nil
}

// upgradePlanError is err as the plan under the lock ends on it: a project
// that is not ready says so, and any other error is itself.
func upgradePlanError(err error) error {
	if stop, ok := errors.AsType[*upgradeStop](err); ok && stop.word == model.NotReady {
		return &apply.NotReadyError{Reason: stop.msg, Hint: stop.hint, Advice: stop.advice}
	}
	return err
}

// upgradeEnding is err as the refusal an upgrade ends on, a stop in its own
// words, and whether it is one; any other error is passed on.
func upgradeEnding(err error) (*model.Refusal, bool, error) {
	stop, ok := errors.AsType[*upgradeStop](err)
	if ref, refused := errors.AsType[*apply.RefusedError](err); refused {
		stop, ok = &upgradeStop{word: model.Refused, msg: ref.Reason, wayOn: wayOn{ref.Hint, ref.Advice}}, true
	}
	if nr, notReady := errors.AsType[*apply.NotReadyError](err); notReady {
		stop, ok = &upgradeStop{word: model.NotReady, msg: nr.Reason, wayOn: wayOn{nr.Hint, nr.Advice}}, true
	}
	if !ok {
		return nil, false, err
	}
	// A harness file's refusal may name no line, so status is the hint.
	way := stop.wayOn
	if way.hint == "" {
		way = toType(statusLine)
	}
	return way.refusal(stop.word, stop.msg)
}

// readUpgrade is what readMove reads. Where it stops on what init would cure, in
// a folder that holds a rulebook, the stop says so instead (notByInit). A stop
// is said with the names of the list and each login hidden, and nothing to
// upgrade with the names hidden.
func readUpgrade(ctx context.Context, p port.Ports, who string, ua UpgradeAsk, names *format.Names) (upgrading, error) {
	u, err := readMove(ctx, p, who, ua, func(word string) string { return upgradeWord(names, word) }, names.Mask)
	return u, saidStop(p.Owned, ua.Project.NamesFile, names, ua.notByInit(upToDateBy(err, names.Mask)))
}

// readMove reads what an upgrade plans from: the project's pin and records,
// the release its lock holds, what the source lists and withdraws, the
// installed builds, and the target those choose, held to every record of it;
// and it makes the files the yes writes, by who. The pin's and the records'
// digests are taken before the source is read, so a file changed during the
// fetch is one the plan does not hold.
func readMove(ctx context.Context, p port.Ports, who string, ua UpgradeAsk, said sayer, say func(string) string) (upgrading, error) {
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
	if err := upgradable(l, rec.Lock, lockFile, ua.Version, said); err != nil {
		if errors.Is(err, errNoLock) {
			err = unlocked(ctx, p, pask.Releases, l, err)
		}
		return upgrading{}, err
	}
	r := upgradeRead{p: p, l: l, lock: rec.Lock, lockFile: lockFile, ask: pask, given: ua.Version, givenHash: ua.ContentHash, publishers: ua.Publishers, packages: ua.packages, keep: ua.keep, said: said, say: say, line: ua.Line}
	r.stamp, r.checksums = ua.Build, ua.Checksums
	w := upgradeWrite{r: r, by: model.Stamp{By: who, On: p.Clock.Now().UTC().Format(time.DateOnly)}}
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
	u, err := w.files(ctx, got)
	if err != nil {
		return upgrading{}, err
	}
	if u.moved, err = w.movedLines(ctx, got, u.ci); err != nil {
		return upgrading{}, err
	}
	opened, err := openedSection(got.from.book, got.to.book, l.Pin, say)
	if err != nil {
		return upgrading{}, fmt.Errorf("upgrade: %w", err)
	}
	if len(opened.Lines) > 0 {
		u.places = []model.Section{opened}
	}
	return u, nil
}
