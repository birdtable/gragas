package coreapi

// The nested projects an upgrade moves with the project it is run in: those
// that follow the same rulebook from the same source, to the same release and
// the same bytes. One plan holds them all and one yes writes them.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// upgradeRun reads what one upgrade moves: by who, asked with ua, and said
// through names.
type upgradeRun struct {
	p     port.Ports
	who   string
	ua    UpgradeAsk
	names *format.Names
}

// upgradingAll is one reading of every project an upgrade moves.
type upgradingAll struct {
	// each are the projects that move, the one the run is in first where it
	// moves, and then the nested ones in path order. It is never empty.
	each []upgrading
	// root and folder are those of the project the run is in, given beside
	// ErrNothingToUpgrade too.
	root   model.Root
	folder string
	// left says each project that stays as it is, and why.
	left []project.Said
	// done says that nothing is left to move, since another run moved it.
	done bool
}

// upgradeTo is the release every project moves to, by version and bytes, and
// the rulebook and source a nested one has to follow.
type upgradeTo struct{ rulebook, source, version, hash string }

// errYesAtLock is the cause of the refusal of a --publisher for a project that
// is at its target.
var errYesAtLock = errors.New("the project is at its release, so an upgrade records no yes")

// causedAtLock is the stop of yesAtLock with errYesAtLock as its cause.
func causedAtLock(err error) error {
	stop, ok := errors.AsType[*upgradeStop](err)
	if !ok {
		return err
	}
	out := *stop
	out.cause = errors.Join(errYesAtLock, stop.cause)
	return &out
}

// read reads the project the run is in, and each nested one it moves to that
// project's target. Any stop of a moving project stops the run, so no part of a
// plan is written alone. Where the project is at the target, the plan is of the
// nested ones behind it; with none, nothing to upgrade names those left alone.
func (r upgradeRun) read(ctx context.Context) (upgradingAll, error) {
	outer, idle := readUpgrade(ctx, r.p, r.who, r.ua, r.names)
	if idle != nil && !errors.Is(idle, ErrNothingToUpgrade) && !r.onlyYes(ctx, idle) {
		return upgradingAll{}, idle
	}
	l, err := loadPin(r.p, r.ua.Project.NamesFile, r.ua.Start, r.ua.PinFile)
	if err != nil {
		return upgradingAll{}, projectNotReady(err)
	}
	all := upgradingAll{root: l.Root, folder: l.Folder}
	if idle == nil && outer.listed {
		return r.alone(all, outer), nil
	}
	at, err := movingEntry(l, r.ua.Rulebook, r.names.Mask)
	if err != nil {
		return upgradingAll{}, err
	}
	moved := l.Pin.Entries()[at]
	to := upgradeTo{rulebook: moved.Rulebook, source: moved.Source, version: outer.in.To, hash: outer.in.Fingerprint}
	if idle == nil {
		all.each = []upgrading{outer}
	} else {
		rec, err := projectRecords(r.p, r.ua.Project.NamesFile, l, r.ua.Project.Files)
		if err != nil {
			return upgradingAll{}, projectNotReady(err)
		}
		l.Records = rec
		version, hash, locked := lockedAt(l.Of(at).Records.Lock)
		if moved.Version == "" || !locked {
			// a folder read as it stands: there is no release to move anyone to
			return upgradingAll{root: l.Root}, idle
		}
		to.version, to.hash = version, hash
	}
	if err := r.nested(ctx, l, to, &all); err != nil {
		return upgradingAll{}, err
	}
	switch {
	case len(all.each) == 0:
		return upgradingAll{root: l.Root}, leftBeside(idle, all.left, r.names.Mask)
	case idle != nil:
		all.left = append([]project.Said{func(say func(string) string) string {
			return "this project: it is at release " + say(to.version) + " already"
		}}, all.left...)
	}
	if r.ua.seen != nil {
		r.ua.seen(all)
	}
	return all, nil
}

// onlyYes says whether the publishers given are all that err, the stop of the
// project the run is in, is over: with none it has nothing to upgrade. The yes
// may be one a nested project needs.
func (r upgradeRun) onlyYes(ctx context.Context, err error) bool {
	if !errors.Is(err, errYesAtLock) {
		return false
	}
	ua := r.ua
	ua.Publishers = nil
	_, err = readUpgrade(ctx, r.p, r.who, ua, r.names)
	return errors.Is(err, ErrNothingToUpgrade)
}

// nested adds to all each project below l that moves to to, and why each other
// stays.
func (r upgradeRun) nested(ctx context.Context, l project.Loaded, to upgradeTo, all *upgradingAll) error {
	repo, err := r.p.Tree.FS(l.Root)
	if err != nil {
		return fmt.Errorf("look for nested projects: %w", err)
	}
	paths, _, err := repoPaths(ctx, repo, l.Root, l.Folder, r.ua.Project.OpenHistory)
	if err != nil {
		return fmt.Errorf("look for nested projects: %w", err)
	}
	found := project.NestedOf(r.p.Tree, r.p.FileNames, l, paths)
	for _, dir := range found.Projects {
		if why := r.stays(l, dir, to); why != nil {
			all.left = append(all.left, ofNested(dir, why))
			continue
		}
		ua, err := r.below(l, dir, to)
		if err != nil {
			return stoppedIn(err, saidBy("/", dir, r.names.Mask))
		}
		u, err := readUpgrade(ctx, r.p, r.who, ua, r.names)
		if errors.Is(err, ErrNothingToUpgrade) {
			all.left = append(all.left, ofNested(dir, byWords([]string{err.Error()})[0]))
			continue
		}
		if err != nil {
			return stoppedIn(err, saidBy("/", dir, r.names.Mask))
		}
		all.each = append(all.each, u)
	}
	for _, f := range found.Refused {
		all.left = append(all.left, ofNested(f.Path, func(say func(string) string) string {
			held := f
			held.Mask(say)
			return held.Msg
		}))
	}
	return nil
}

// below is what the nested project in dir is read with: the target by version
// and hash, the plugins installed in its own folder, as a run there has them,
// and a question of its own, which is never asked. Its weaker lines are named in
// the plan.
func (r upgradeRun) below(l project.Loaded, dir string, to upgradeTo) (UpgradeAsk, error) {
	ua := r.ua
	ua.Start, ua.InRulebook = path.Join(string(l.Root), dir), false
	ua.Version, ua.ContentHash, ua.Rulebook = to.version, to.hash, to.rulebook
	ua.keep = newKeeping(r.p, "", r.names.Mask)
	ua.values = nil
	// an answer of the command is given for the project it is run in
	ua.Project.Books = nil
	if ua.Project.Plugins.Root == "" {
		return ua, nil
	}
	root, err := r.p.Tree.OpenIn(l.Root, dir)
	if err != nil {
		return ua, fmt.Errorf("open the project's folder: %w", err)
	}
	ua.Project.Plugins.Root = root
	return ua, nil
}

// stays is why the project in dir, below l, is left alone, nil for one that
// moves to to. A lock at to's version with other bytes is not left: reading it
// is refused.
func (r upgradeRun) stays(outer project.Loaded, dir string, to upgradeTo) project.Said {
	files := r.ua.Project
	l, err := loadPin(r.p, files.NamesFile, path.Join(string(outer.Root), dir), r.ua.PinFile)
	switch {
	case err != nil:
		return byWords([]string{err.Error()})[0]
	case l.Root != outer.Root || l.Folder != dir:
		return plainly("it is in a repository of its own")
	}
	i := slices.IndexFunc(l.Pin.Entries(), func(e model.PinEntry) bool { return e.Rulebook == to.rulebook })
	if i < 0 {
		return func(say func(string) string) string { return "its pin names another rulebook, " + say(l.Pin.Rulebook) }
	}
	switch e := l.Pin.Entries()[i]; {
	case e.Version == "":
		return plainly("its pin names a folder, read as it stands")
	case e.Source != to.source:
		// the source is not said: an address can hold a login
		return plainly("its pin names another source")
	}
	rec, err := projectRecords(r.p, files.NamesFile, l, files.Files)
	if err != nil {
		return byWords([]string{err.Error()})[0]
	}
	l.Records = rec
	at, hash, locked := lockedAt(l.Of(i).Records.Lock)
	if !locked {
		return plainly("it has no lock")
	}
	switch {
	case !versionText(at):
		return nil
	case at == to.version && hash == to.hash:
		return func(say func(string) string) string { return "it is at release " + say(at) + " already" }
	case model.CompareVersions(at, to.version) > 0:
		return func(say func(string) string) string {
			return "it is at release " + say(at) + ", newer than " + say(to.version)
		}
	}
	return nil
}

// plainly is text that holds no word of the project's.
func plainly(text string) project.Said { return func(func(string) string) string { return text } }

// ofNested is said of the project in dir.
func ofNested(dir string, said project.Said) project.Said {
	return func(say func(string) string) string { return saidBy("/", dir, say) + ": " + said(say) }
}

// leftBeside is idle, nothing to upgrade, with each project left alone after
// it.
func leftBeside(idle error, left []project.Said, mask func(string) string) error {
	done, ok := errors.AsType[*upToDate](idle)
	if !ok || len(left) == 0 {
		return idle
	}
	return &upToDate{said: func(say func(string) string) string {
		lines := make([]string, len(left))
		for i, said := range left {
			lines[i] = said(mask)
		}
		return done.said(say) + "; nested projects left alone: " + strings.Join(lines, "; ")
	}}
}

// stoppedIn is err, the stop of the nested project in the folder said, naming
// that folder. The way on is words: a line to type is for that folder, and not
// for the one the run is in.
func stoppedIn(err error, said string) error {
	way := func(hint string, advice bool) string {
		if hint == "" {
			hint = statusLine
		}
		if advice {
			return "in the folder " + said + ": " + hint
		}
		return "run `" + hint + "` in the folder " + said
	}
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		out := *stop
		out.msg, out.wayOn = said+": "+stop.msg, advise(way(stop.hint, stop.advice))
		return &out
	}
	if ref, ok := errors.AsType[*apply.RefusedError](err); ok {
		return &apply.RefusedError{Reason: said + ": " + ref.Reason, Hint: way(ref.Hint, ref.Advice), Advice: true}
	}
	if nr, ok := errors.AsType[*apply.NotReadyError](err); ok {
		return &apply.NotReadyError{Reason: said + ": " + nr.Reason, Hint: way(nr.Hint, nr.Advice), Advice: true}
	}
	return fmt.Errorf("%s: %w", said, err)
}

// lockedAt is the release a project's lock names and its fingerprint, and
// whether there is a lock.
func lockedAt(held *model.LockRecord) (version, hash string, locked bool) {
	if held == nil || len(held.Rulebooks) == 0 {
		return "", "", false
	}
	return held.ReleaseVersion(), held.First().Fingerprint, true
}
