package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// refReleaseNotHeld is a ref whose lock names a release this machine does not
// hold. It ends on advice, Advice, since the folder to fetch it in is the
// person's choice.
type refReleaseNotHeld struct{ Ref, Version, Rulebook string }

func (e *refReleaseNotHeld) Error() string {
	return fmt.Sprintf("release %s of %s, which the lock at %s names, is not in the releases cache", e.Version, e.Rulebook, e.Ref)
}

// Unwrap says the run is not ready, and nothing of the loader's own error,
// whose line would fetch the release of the working tree.
func (e *refReleaseNotHeld) Unwrap() error { return ErrNotReady }

// Advice is how the ref's release is brought.
func (e *refReleaseNotHeld) Advice() string {
	return fmt.Sprintf("open %s in a folder of its own with git worktree add, and run %s there", e.Ref, project.FetchLine)
}

// standingsAt is how each rule stood at the commit ref names, by that
// commit's pin and lock and the release they name: no tool is run, and nothing
// is fetched. A ref whose release is not held here is ErrNotReady, with no
// shorter list.
func standingsAt(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, from holdsFrom, ref string) (map[model.RuleID]model.RuleStanding, string, error) {
	fail := func(what string, err error) (map[model.RuleID]model.RuleStanding, string, error) {
		// err is said and not wrapped: its next line would be about the file
		// of the working tree, not the one at the ref
		return nil, "", fmt.Errorf("%w: %s at %s: %s", ErrNotReady, what, from.mask(ref), from.mask(err.Error()))
	}
	if ask.OpenHistory == nil {
		return nil, "", fmt.Errorf("%w: this build reads no git history", ErrNotReady)
	}
	h, err := ask.OpenHistory()
	if err != nil {
		return fail("the history could not be opened", err)
	}
	commit, err := h.Base(ctx, l.Root, ref, ref)
	if err != nil {
		return fail("no commit is found", err)
	}
	data, err := h.Blob(ctx, l.Root, commit, l.PinPath)
	if err != nil {
		return fail("the pin could not be read", err)
	}
	then := l
	then.Sum = model.TreeSum{}
	then.Pin, err = project.ParsePin(p.FileNames, l.PinPath, data)
	if err != nil {
		return fail("the pin is refused", err)
	}
	lockPath := path.Join(l.Folder, project.LockPath)
	data, err = h.Blob(ctx, l.Root, commit, lockPath)
	if err != nil {
		return fail("no lock beside the pin can be read, so no release is known,", err)
	}
	lock, err := project.ReadLockRecord(lockPath, data)
	if err != nil {
		return fail("the lock is refused", err)
	}
	then.Records.Lock = &lock
	if then.Pin.Version == "" {
		return nil, "", fmt.Errorf("%w: the pin at %s names a folder, whose rules of then are not held", ErrNotReady, from.mask(ref))
	}
	// the release is loaded as the run loads its own, bundle or source files
	read, err := atLock(ctx, p, ask.readers(p), ask.NamesFile, then, &lock)
	if err != nil {
		if unread := (*entryUnread)(nil); errors.As(err, &unread) && errors.Is(err, port.ErrNotFetched) {
			missing := then.Of(unread.at)
			return nil, "", &refReleaseNotHeld{Ref: from.mask(ref), Version: missing.Records.Lock.ReleaseVersion(), Rulebook: missing.Records.Lock.First().Release}
		}
		return fail("the release is not read", err)
	}
	then = read
	rep, _, err := projectBook(ctx, p, then, ask)
	if err != nil {
		return fail("the release is not read", err)
	}
	book := rep.Book
	packages, err := packagePinsAt(ctx, p, h, l, commit)
	if err != nil {
		return fail("a package's pin is not read", err)
	}
	then = then.WithPackages(packages)
	skips := project.LineSkips(project.TakeOf(then.Pin, book.Rules), then.Pin.Skips, book.Rules)
	from.claimProofs = nil
	differences, err := pinDifferences(then, book, from)
	if err != nil {
		return fail("the pin is refused", err)
	}
	return fromOf(book, project.Standings(book.Rules, then.Pin.Parts(), project.TakeOf(then.Pin, book.Rules),
		func(id model.RuleID) bool { return leftOutForGood(skips, id) },
		differences)), commit, nil
}

// packagePinsAt are the pins of l's packages at commit.
func packagePinsAt(ctx context.Context, p port.Ports, h port.History, l project.Loaded, commit string) ([]project.PackagePin, error) {
	entries, err := h.Files(ctx, l.Root, commit)
	if err != nil {
		return nil, fmt.Errorf("list the files: %w", err)
	}
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	at := func(file string) ([]byte, error) { return h.Blob(ctx, l.Root, commit, file) }
	nested, err := project.NestedAt(p.FileNames, l, paths, at)
	if err != nil {
		return nil, fmt.Errorf("find the nested projects: %w", err)
	}
	pins, err := project.PackagePinsAt(p.FileNames, l, nested, paths, at)
	if err != nil {
		return nil, fmt.Errorf("read them: %w", err)
	}
	return pins, nil
}

// standingsNow is how each rule stands in the run's own release and pin.
func standingsNow(l project.Loaded, from holdsFrom) (map[model.RuleID]model.RuleStanding, error) {
	// a proof is of this tree, so it is no difference from another one
	from.claimProofs = nil
	skips := project.LineSkips(project.TakeOf(l.Pin, from.book.Rules), l.Pin.Skips, from.book.Rules)
	differences, err := pinDifferences(l, from.book, from)
	if err != nil {
		return nil, err
	}
	return fromOf(from.book, project.Standings(releasedRules(from), l.Pin.Parts(), project.TakeOf(l.Pin, from.book.Rules),
		func(id model.RuleID) bool { return leftOutForGood(skips, id) },
		differences)), nil
}

// fromOf names on each standing the rulebook of book its rule is taken from.
func fromOf(book model.Book, stand map[model.RuleID]model.RuleStanding) map[model.RuleID]model.RuleStanding {
	for id, s := range stand {
		s.From = ruleFrom(book, id)
		stand[id] = s
	}
	return stand
}

// listRules fills what check --list says: the pin, each rule once and, with
// --since, only the rules that stand otherwise than at the ref.
func listRules(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, from holdsFrom, out *model.ProjectCheck) error {
	out.PinRulebook, out.PinVersion = l.Pin.Rulebook, l.Pin.Version
	listed, err := listedRules(l, from)
	if err != nil {
		return err
	}
	out.Listed = listed
	if ask.Since == "" {
		return nil
	}
	was, commit, err := standingsAt(ctx, p, l, ask, from, ask.Since)
	if err != nil {
		return err
	}
	unasked := out.Listed == nil
	now, err := standingsNow(l, from)
	if err != nil {
		return err
	}
	out.Listed = project.Since(out.Listed, now, was)
	out.ListedSince = &model.ListedSince{Ref: from.mask(ask.Since), Commit: commit, Unasked: unasked}
	return nil
}
