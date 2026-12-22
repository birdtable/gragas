package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BaseRefKey is the settings key that names the base ref, and BaseRefVar
// the variable that names it over the key. The gate holds HEAD's history
// against the merge base of HEAD and it; with none named it does not guess
// one, and check is not ready.
const (
	BaseRefKey = "base-ref"
	BaseRefVar = "GRAGAS_BASE_REF"
)

// CheckAsk is one check in a rulebook: the repository's root, the base ref
// the settings name, "" for none, the names file validate reads and the
// opener of the repository's history. OpenHistory is called only once the folder is
// known to hold one rulebook: a folder with none is the old check's, which
// needs no git.
type CheckAsk struct {
	Root        model.Root
	BaseRef     string
	NamesFile   string
	OpenHistory func() (port.History, error)
	// Contracts is the Schema port over the contract's schemas, which the
	// proof grid is read by. A nil Contracts refuses a rulebook that holds a
	// grid, and reads one that holds none as the empty grid.
	Contracts port.Schema
	// Cache is the releases cache folder the parent and the imports are read
	// from, "" for none. check fetches nothing: a release the cache
	// does not hold keeps its not-fetched notice.
	Cache string
}

// CheckRulebook is gragas check in a rulebook (S14, S40, A38): validate's
// findings of the working folder, then the gate over HEAD's history against
// the merge base of HEAD and the base ref, read through History and never
// from the disk (cli.process.2). The listing and its word come from this one function
// (cli.commands.17). No base ref, no git, a shallow clone, or a base ref with
// no one merge base with HEAD is a refusal, not ready, naming what to set or
// fetch. The error is a folder with no rulebook, or one not ready to read,
// as Validate's, or a repository that cannot be read.
//
// A working folder with no rulebook.yaml, or more than one, is the old
// check's (ErrNoBook, ErrTwoBooks) only when no base ref is named or the
// merge base holds no one rulebook either: where it holds one, the branch
// has removed or doubled it, and that is the gate's finding, so what the
// branch holds never switches the gate off. With a base ref named, a merge
// base that cannot be found is not ready here too.
func CheckRulebook(ctx context.Context, p port.Ports, ask CheckAsk) (model.RulebookCheck, *model.Refusal, error) {
	// The one rulebook first, before the names file or the journal is read.
	if _, err := format.Find(p.Tree, ask.Root); err != nil {
		if !noOneBook(err) || ask.BaseRef == "" || ask.OpenHistory == nil {
			return model.RulebookCheck{}, nil, fmt.Errorf("find the rulebook: %w", err)
		}
		return checkGone(ctx, p, ask, err)
	}
	rep, v, err := validated(ctx, p, ask.Root, ask.NamesFile, Releases{Cache: ask.Cache, Contracts: ask.Contracts})
	if err != nil {
		return model.RulebookCheck{}, nil, err
	}
	out := model.RulebookCheck{Validation: withUnionNotice(p.Tree, ask.Root, v), BaseRef: ask.BaseRef, Unavailable: release.NotAvailable()}
	if err := proofFindings(p, ask, rep, &out); err != nil {
		return out, nil, err
	}
	if ask.BaseRef == "" {
		r, err := model.NewRefusal(model.NotReady,
			"no base ref is named, so there is no merge base to hold the history to: set "+BaseRefKey+" in the settings file, or "+BaseRefVar, nil,
			"base-ref: origin/main")
		if err != nil {
			err = fmt.Errorf("make the refusal: %w", err)
		}
		return out, &r, err
	}
	if ask.OpenHistory == nil {
		return out, nil, errors.New("check needs a history")
	}
	h, err := ask.OpenHistory()
	if r, ok := AsRefusal(err); ok {
		return out, r, nil
	}
	if err != nil {
		return out, nil, err
	}
	p.History = h
	in, ref, err := gateIn(ctx, p, ask, &out)
	if ref != nil || err != nil {
		return out, ref, err
	}
	if err := gateLink(ctx, p, ask.Root, rep, &in, &out); err != nil {
		return out, nil, err
	}
	out.Gate = release.Gate(in)
	return out, nil, ctx.Err()
}

// gateIn reads what the gate judges: the books and history.jsonl at HEAD and
// at the merge base, each commit since judged, and the releases.
func gateIn(ctx context.Context, p port.Ports, ask CheckAsk, out *model.RulebookCheck) (release.GateIn, *model.Refusal, error) {
	base, err := p.History.Base(ctx, ask.Root, ask.BaseRef, "HEAD")
	if r, ok := gitRefusal(err, ask.BaseRef); ok {
		return release.GateIn{}, r, nil
	}
	if err != nil {
		return release.GateIn{}, nil, err
	}
	out.Base = base
	head, err := newRevTree(ctx, p.Tree, p.History, ask.Root, "HEAD", false)
	if err != nil {
		return release.GateIn{}, nil, err
	}
	at, err := newRevTree(ctx, p.Tree, p.History, ask.Root, base, false)
	if err != nil {
		return release.GateIn{}, nil, err
	}
	var in release.GateIn
	was, err := format.Load(ctx, at, p.Schema, ask.Root)
	switch {
	case noOneBook(err):
		// No book, or two (the old format, or two fixtures tying at one
		// depth): there is no one base book to hold HEAD to.
		in.NoBase = true
	case err != nil:
		return in, nil, fmt.Errorf("the merge base's rulebook could not be read: %w", err)
	default:
		in.Base = was.Book
		if err := histories(ctx, p, ask, at, join(was.Dir, format.HistoryFile), &in); err != nil {
			return in, nil, err
		}
	}
	now, err := format.Load(ctx, head, p.Schema, ask.Root)
	if noOneBook(err) && !in.NoBase {
		// The working folder holds one, HEAD none or two: committed so.
		in.Gone, in.GoneFile = "HEAD "+holds(err), join(was.Dir, format.IdentityFile)
		return in, nil, nil
	}
	if err != nil {
		return in, nil, fmt.Errorf("HEAD's rulebook could not be read: %w", err)
	}
	if !in.NoBase && now.Dir != was.Dir {
		// The shallowest book wins, so a branch can move the book by adding a
		// shallower one: the gate judges the one book of the merge base.
		in.Gone, in.GoneFile = "HEAD's rulebook is "+join(now.Dir, format.IdentityFile)+", so the old one is no longer judged", join(was.Dir, format.IdentityFile)
		return in, nil, nil
	}
	hist := join(now.Dir, format.HistoryFile)
	in.Book, in.HistoryFile = now.Book, hist
	if in.History, err = readOr(head, ask.Root, hist); err != nil {
		return in, nil, err
	}
	in.Releases, out.Releases, err = releases(ctx, p, ask.Root, hist)
	if err == nil && out.Releases == 0 {
		out.Unavailable = append(out.Unavailable, release.NoReleaseRead())
	}
	return in, nil, err
}

// releases are the repository's release tags, each with the digests of the
// entries history.jsonl holds at it, and how many release tags it read. A tag
// that is not of the release form (release.IsReleaseTag) is no release and
// is not read; a release tag with no history.jsonl at that path shipped no
// entry, and is read but left out of the list.
func releases(ctx context.Context, p port.Ports, root model.Root, hist string) ([]release.Release, int, error) {
	tags, err := p.History.Tags(ctx, root)
	if err != nil {
		return nil, 0, err
	}
	var out []release.Release
	read := 0
	for _, t := range tags {
		if !release.IsReleaseTag(t.Name) {
			continue
		}
		read++
		b, err := p.History.Blob(ctx, root, t.Commit, hist)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, 0, err
		}
		r := release.Release{Name: t.Name}
		for _, e := range release.ReadFile(b).Entries {
			r.Entries = append(r.Entries, e.Digest)
		}
		out = append(out, r)
	}
	return out, read, ctx.Err()
}

// AsRefusal is err as a refusal when an adapter made it one: git's not
// ready (no git, one too old, a shallow clone) or refused (git at a path it
// will not run). Core never imports the adapter, so it is known by its
// methods. One that carries its fix as Steps, as every model.Refusal does,
// keeps them as they are; one with a Hint alone has the one step.
func AsRefusal(err error) (*model.Refusal, bool) {
	r, ok := errors.AsType[interface {
		error
		Word() model.Word
		Observed() string
		Hint() string
	}](err)
	if !ok {
		return nil, false
	}
	steps := []string{r.Hint()}
	if s, ok := r.(interface{ Steps() []string }); ok {
		steps = s.Steps()
	}
	out, nerr := model.NewRefusal(r.Word(), r.Observed(), nil, steps...)
	return &out, nerr == nil
}

// gitRefusal is err as the refusal check ends on, when it is one: git's own
// not ready or refused, which names what to set, a base ref the repository
// does not have, or one with no one merge base with HEAD.
func gitRefusal(err error, ref string) (*model.Refusal, bool) {
	if err == nil {
		return nil, false
	}
	if r, ok := AsRefusal(err); ok {
		return r, true
	}
	var why, hint string
	switch {
	case errors.Is(err, port.ErrNoRev):
		why, hint = "the base ref "+ref+" is not in this repository, so there is no merge base to hold the history to", "git fetch origin, then gragas check again"
	case errors.Is(err, port.ErrNoBase):
		why, hint = "the base ref "+ref+" and HEAD have no one merge base: "+err.Error(), "set "+BaseRefKey+" to the branch this one was made from"
	default:
		return nil, false
	}
	out, nerr := model.NewRefusal(model.NotReady, why, nil, hint)
	return &out, nerr == nil
}
