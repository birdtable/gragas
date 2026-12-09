package coreapi

// gragas upgrade: the plan of moving a project's lock from the release it
// holds to the release its pin names (spec 15.3, S43, S71). This build plans
// it and writes nothing. Both releases are read from the releases cache
// alone, each held as every reading command holds it: the pin's to its
// content_hash, the lock's to its bundle_digest. Nothing is fetched; gragas
// fetch --apply brings the pin's release.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// UpgradeAsk is what an upgrade is asked: the project found from Start, its
// pin at PinFile, read through Project.
type UpgradeAsk struct {
	Start, PinFile string
	Project        ProjectAsk
}

// ErrNothingToUpgrade is an upgrade whose lock already holds the release the
// pin names, or whose pin names a folder: it ends done, saying why.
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
// release its lock holds to the one its pin names. A project with no lock is
// not ready, offering init; a lock that names another rulebook, or a newer
// release, than the pin is refused; a cached copy not held to the pin or the
// lock is refused, offering the fetch that replaces it. A lock that holds the
// pin's release, or a pin that names a folder, is ErrNothingToUpgrade.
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

// upgradeEnding is err as the refusal an upgrade ends on: a stop in its own
// words, and a cached copy not held to the pin or the lock refused, with the
// fetch that replaces it as the line to type.
func upgradeEnding(err error) (*model.Refusal, bool, error) {
	if err == nil {
		return nil, false, nil
	}
	word, msg, hint := model.Refused, err.Error(), project.FetchLine
	stop, isStop := errors.AsType[*upgradeStop](err)
	_, copyRefused := errors.AsType[*project.CopyRefused](err)
	_, releaseRefused := errors.AsType[*release.Refused](err)
	switch {
	case isStop:
		word, hint = stop.word, stop.hint
	case !copyRefused && !releaseRefused:
		return nil, false, err
	}
	r, nerr := model.NewRefusal(word, msg, nil, hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// readUpgrade reads what an upgrade plans from: the project at its pin, its
// records, the release the lock holds and the one the pin names, each from
// the cache and held, and what this machine's withdrawn list says of the
// pin's.
func readUpgrade(ctx context.Context, p port.Ports, ua UpgradeAsk) (upgrading, error) {
	if err := ctx.Err(); err != nil {
		return upgrading{}, err
	}
	pask := ua.Project
	if pask.Files.Lock == "" {
		return upgrading{}, errors.New("the command names no lock file")
	}
	to, err := project.Load(ctx, p.Tree, p.FileNames, p.Remote, ua.Start, ua.PinFile)
	if err != nil {
		return upgrading{}, loadedRefusal(err)
	}
	rec, err := project.ReadRecords(p.Tree, to, project.Names(pask.Files))
	if err != nil {
		return upgrading{}, projectNotReady(err)
	}
	lockFile := path.Join(to.Folder, pask.Files.Lock)
	if err := movable(to, rec.Lock, lockFile); err != nil {
		return upgrading{}, err
	}
	from, err := project.AtLock(ctx, p.Tree, p.Remote, to, rec.Lock, heldToLock(p.Tree, rec.Lock))
	if err != nil {
		return upgrading{}, loadedRefusal(err)
	}
	oldDoc, err := releaseDoc(ctx, p, pask, from)
	if err != nil {
		return upgrading{}, err
	}
	newDoc, err := releaseDoc(ctx, p, pask, to)
	if err != nil {
		return upgrading{}, err
	}
	u := upgrading{root: to.Root, lock: lockFile, in: project.UpgradeInput{
		Rulebook: to.Pin.Rulebook, From: from.Pin.Version, To: to.Pin.Version,
		Old: bundleBook(oldDoc).Rules, New: bundleBook(newDoc).Rules,
		Actions: consumerActions(changelogOf(newDoc), from.Pin.Version, to.Pin.Version), OldCode: codeOf(oldDoc), NewCode: codeOf(newDoc),
		Waivers: rec.Waivers.Waivers, Withdrawn: withdrawnWord(ctx, p, to, pask, to.Pin.Version),
	}}
	for _, f := range []string{to.PinPath, lockFile} {
		data, err := p.Tree.Read(to.Root, f)
		if err != nil {
			return upgrading{}, fmt.Errorf("read %s: %w", f, err)
		}
		u.inputs = append(u.inputs, model.Input{Path: f, Digest: apply.DigestBytes(data)})
	}
	return u, nil
}

// loadedRefusal is an error project.Load or project.AtLock answered: a copy
// not held to the pin or the lock stays itself, refused (spec 15.4), and
// any other is not ready, as for every command that reads the project.
func loadedRefusal(err error) error {
	if _, ok := errors.AsType[*project.CopyRefused](err); ok {
		return err
	}
	return projectNotReady(err)
}

// movable is nil when the lock beside l's pin can move to the pin's release:
// a stop when there is no lock, or it names another rulebook or a newer
// release; upToDate when the pin names a folder, or the lock holds the pin's
// release already.
func movable(l project.Loaded, lock *model.ProjectLock, file string) error {
	to := l.Pin.Version
	switch {
	case to == "":
		return &upToDate{msg: l.PinPath + " names the rulebook's folder " + l.Pin.Source + ", read as it stands: there is no release to upgrade"}
	case lock == nil:
		return &upgradeStop{word: model.NotReady, hint: project.InitLine,
			msg: "no " + file + " beside " + l.PinPath + ": the project holds no release to upgrade from"}
	case lock.Release.Rulebook != "" && lock.Release.Rulebook != l.Pin.Rulebook:
		return &upgradeStop{word: model.Refused, hint: statusLine,
			msg: fmt.Sprintf("%s holds the rulebook %s, and %s names %s: moving to another rulebook is a switch, not an upgrade", file, lock.Release.Rulebook, l.PinPath, l.Pin.Rulebook)}
	}
	from := lock.ReleaseVersion()
	switch c := model.CompareVersions(to, from); {
	case c == 0:
		return &upToDate{msg: fmt.Sprintf("%s holds release %s of %s, the release %s names: nothing to upgrade", file, from, l.Pin.Rulebook, l.PinPath)}
	case c < 0:
		return &upgradeStop{word: model.Refused, hint: statusLine,
			msg: fmt.Sprintf("%s names release %s of %s, older than %s, which %s holds: an upgrade moves a project forward", l.PinPath, to, l.Pin.Rulebook, from, file)}
	}
	return nil
}

// releaseDoc is the bundle of the release l's pin names, read from the
// cache alone through readPinned, the one path: held to the pin's content
// hash and the copy's digest list. A copy refused stays refused.
func releaseDoc(ctx context.Context, p port.Ports, ask ProjectAsk, l project.Loaded) (mc.BundleDocument, error) {
	rs := ask.Releases
	rs.Fetch = false
	pin := pinned{role: "release", rulebook: l.Pin.Rulebook, version: l.Pin.Version, source: l.Pin.Source, hash: l.Pin.ContentHash,
		field: l.PinPath + ": content_hash"}
	got, err := readPinned(ctx, p, rs, pin)
	if _, refused := errors.AsType[*release.Refused](err); refused {
		return mc.BundleDocument{}, err
	}
	if errors.Is(err, port.ErrNotFetched) {
		return mc.BundleDocument{}, &upgradeStop{word: model.NotReady, hint: project.FetchLine,
			msg: fmt.Sprintf("%s: release %s of %s is not in the releases cache, and upgrade fetches nothing", l.PinPath, l.Pin.Version, l.Pin.Rulebook)}
	}
	if err != nil {
		return mc.BundleDocument{}, fmt.Errorf("%w: the release %s of %s: %w", ErrNotReady, l.Pin.Version, l.Pin.Rulebook, err)
	}
	return got.doc, nil
}

// changelogOf is the changelog of doc, every field display only
// (arch.ports.19): each entry is copied whole for the plan to show, and
// nothing here reads one to choose what happens.
func changelogOf(doc mc.BundleDocument) []model.ChangelogEntry {
	entries := doc.Changelog
	out := make([]model.ChangelogEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, model.ChangelogEntry{Release: string(e.Release), Entity: string(e.Entity), Change: model.ChangeKind(e.Change),
			Sentence: string(e.Sentence), ConsumerAction: string(e.ConsumerAction), Remedy: string(e.Remedy), Diff: urlText(e.Diff)})
	}
	return out
}

// consumerActions are the entries of the changelog for the releases after
// from, up to to, that name an action for a project, each with its remedy
// and its diff when the entry gives them: the plan's lines, built here and
// not in the project package, whose check decides on no display-only field
// (arch.ports.19). Display only: the release window chooses what the plan
// shows, and nothing the move writes.
func consumerActions(entries []model.ChangelogEntry, from, to string) []string {
	var out []string
	for _, e := range entries {
		if e.ConsumerAction == "" || model.CompareVersions(e.Release, from) <= 0 || model.CompareVersions(e.Release, to) > 0 {
			continue
		}
		line := e.Release + " " + e.Entity + " " + string(e.Change) + ": " + e.ConsumerAction
		if e.Remedy != "" {
			line += "; remedy: " + e.Remedy
		}
		if e.Diff != "" {
			line += "; diff: " + e.Diff
		}
		out = append(out, line)
	}
	return out
}

// urlText is the text of an optional URL, empty when there is none.
func urlText(u *mc.URL) string {
	if u == nil {
		return ""
	}
	return string(*u)
}

// codeOf is the checker code doc ships, by name, publisher and digest.
func codeOf(doc mc.BundleDocument) []project.CheckerCode {
	out := make([]project.CheckerCode, 0, len(doc.CheckerCode))
	for _, c := range doc.CheckerCode {
		out = append(out, project.CheckerCode{Name: string(c.Name), Publisher: string(c.Publisher), Digest: string(c.Digest)})
	}
	return out
}

// withdrawnWord is what this machine's withdrawn list says of release to,
// read from the state file alone, with nothing fetched. The file speaks
// only when it is this machine's own: git does not track it. A list of any
// age that names to says it is withdrawn, since a withdrawal is never taken
// back (A9); one past ask.WithdrawnDays that does not name it says nothing
// of it, and the line says why.
func withdrawnWord(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, to string) string {
	notChecked := func(why string) string {
		return project.NotCheckedWithdrawn + ": " + why
	}
	if ask.Files.State == "" {
		return notChecked("no state file is named")
	}
	file := path.Join(l.Folder, ask.Files.State)
	data, err := p.Tree.Read(l.Root, file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return notChecked(file + " is not there: gragas fetch --apply reads the list")
	case err != nil:
		return notChecked("read " + file + ": " + err.Error())
	}
	s, err := project.ParseState(file, data)
	if err != nil {
		return notChecked(err.Error())
	}
	tracked, err := trackedAt(ctx, l.Root, file, ask.OpenHistory)
	if why := notOwn(file, tracked, err); why != "" {
		return notChecked(why)
	}
	// the list of the pin's own rulebook alone speaks for its release
	own := s.For(l.Pin.Source)
	asOf := "as the list read on " + own.LastFetch + " says"
	if slices.Contains(s.Releases(l.Pin.Source), to) {
		return "release " + to + " is withdrawn, " + asOf
	}
	if stale := project.Stale(file, own, true, p.Clock.Now().UTC().Format(time.DateOnly), ask.WithdrawnDays); stale != "" {
		return notChecked(stale)
	}
	return "release " + to + " is not withdrawn, " + asOf
}
