package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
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
	// Line makes the lines to paste; nil says them in words.
	Line LineMaker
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
//
// A file missing from a folder that went away reads as one never written, so
// an answer stands only while the rulebook's folder is the one opened before
// it was read; else the run ends on an error.
func CheckRulebook(ctx context.Context, p port.Ports, ask CheckAsk) (model.RulebookCheck, *model.Refusal, error) {
	// The one rulebook first, before the names file or the journal is read.
	book, err := findBook(p.Tree, ask.Root)
	if err != nil {
		if !noOneBook(err) || ask.BaseRef == "" || ask.OpenHistory == nil {
			return model.RulebookCheck{}, nil, fmt.Errorf("find the rulebook: %w", err)
		}
		return checkGone(ctx, p, ask, err)
	}
	folder, err := p.Tree.OpenIn(ask.Root, book.dir)
	if err != nil {
		return model.RulebookCheck{}, nil, MaskRefusal(p.Owned, ask.NamesFile, fmt.Errorf("open the rulebook's folder: %w", err))
	}
	out, ref, err := checkBook(ctx, p, ask, book.dir)
	if err != nil {
		return out, ref, err
	}
	if _, err := p.Tree.FS(folder); err != nil {
		return model.RulebookCheck{}, nil, MaskRefusal(p.Owned, ask.NamesFile, fmt.Errorf("the rulebook's folder went away or was replaced while it was checked: %w", err))
	}
	return out, ref, nil
}

// checkBook is CheckRulebook's answer for the rulebook in dir, the one of the
// working folder.
func checkBook(ctx context.Context, p port.Ports, ask CheckAsk, dir string) (model.RulebookCheck, *model.Refusal, error) {
	say := SayBeforeCut(p.Owned, ask.NamesFile) // one func for the run, so the list is read once
	rep, v, err := validated(ctx, p, ask.Root, ask.NamesFile, Releases{Cache: ask.Cache, Contracts: ask.Contracts, Say: say})
	if err != nil {
		return model.RulebookCheck{}, nil, err
	}
	if rep.Dir != dir {
		return model.RulebookCheck{}, nil, errors.New("the rulebook moved while it was checked: run the check again")
	}
	out := model.RulebookCheck{Validation: withUnionNotice(p.Tree, ask.Root, v), BaseRef: ask.BaseRef, Unavailable: release.NotAvailable()}
	if rep.Refused {
		// There is no book to hold to anything: the finding is the answer.
		maskBook(rep.names, &out)
		return out, nil, ctx.Err()
	}
	if err := proofFindings(ctx, p, ask, rep, &out); err != nil {
		return out, nil, err
	}
	if ask.BaseRef == "" {
		r, err := model.NewRefusal(model.NotReady,
			"no base ref is named, so there is no merge base to hold the history to: set "+BaseRefKey+" in the settings file, or "+BaseRefVar, nil,
			"base-ref: origin/main")
		if err != nil {
			err = fmt.Errorf("make the refusal: %w", err)
		}
		maskBook(rep.names, &out)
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
	in, ref, err := gateIn(ctx, p, ask, say, &out)
	if ref != nil || err != nil {
		// Reading a book quotes its rows, which may hold a listed name.
		return out, ref, MaskRefusal(p.Owned, ask.NamesFile, err)
	}
	if err := gateLink(ctx, p, ask.Root, rep, &in, &out); err != nil {
		return out, nil, err
	}
	out.Gate = release.Gate(in)
	exported, unjudged, err := rulebookRenderings(ctx, p, ask, rep.names, say)
	if err != nil {
		return out, nil, err
	}
	out.Gate = append(out.Gate, exported...)
	out.Validation.Notices = append(out.Validation.Notices, unjudged...)
	if err := rulebookCitations(ctx, p, ask, rep, say, &out); err != nil {
		return out, nil, err
	}
	maskBook(rep.names, &out)
	return out, nil, ctx.Err()
}

// rulebookCitations adds to out what the rulebook's Markdown files cite that
// it never issued. Its ids.lock lists every id issued, so a file of rules that
// did not load hides none; without the file, any finding of the load does, and
// so does an identity that did not load, since it names the parents.
func rulebookCitations(ctx context.Context, p port.Ports, ask CheckAsk, rep BookReport, say func(string) string, out *model.RulebookCheck) error {
	data, err := p.Tree.ReadWithin(ask.Root, join(rep.Dir, format.LockFile), project.MaxToolFile, port.AnyName)
	if len(rep.Findings) > 0 && (err != nil || rep.Book.Identity.Name == "") {
		out.Validation.Notices = append(out.Validation.Notices,
			model.Notice{Msg: "cited rule ids were not checked: the rulebook did not load whole"})
		return nil
	}
	var issued []model.RuleID
	for line := range strings.SplitSeq(string(data), "\n") {
		if id := strings.TrimSpace(line); id != "" && !strings.HasPrefix(id, "#") {
			issued = append(issued, model.RuleID(id))
		}
	}
	found, unread, err := citedRules(ctx, p, citedAsk{root: ask.Root, open: ask.OpenHistory, names: rep.names, book: rep.Book,
		releases: Releases{Cache: ask.Cache, Contracts: ask.Contracts, Say: say}}, issued)
	out.Gate = append(out.Gate, found...)
	out.Validation.Notices = append(out.Validation.Notices, unread...)
	return err
}

// gateIn reads what the gate judges: the books and history.jsonl at HEAD and
// at the merge base, each commit since judged, and the releases.
func gateIn(ctx context.Context, p port.Ports, ask CheckAsk, say func(string) string, out *model.RulebookCheck) (release.GateIn, *model.Refusal, error) {
	in := release.GateIn{Say: say, Now: p.Clock.Now()}
	base, err := p.History.Base(ctx, ask.Root, ask.BaseRef, "HEAD")
	if r, ok := gitRefusal(err, ask.BaseRef); ok {
		return in, r, nil
	}
	if err != nil {
		return in, nil, err
	}
	out.Base = base
	head, err := newRevTree(ctx, p.Tree, p.History, ask.Root, "HEAD", false)
	if err != nil {
		return in, nil, err
	}
	at, err := newRevTree(ctx, p.Tree, p.History, ask.Root, base, false)
	if err != nil {
		return in, nil, err
	}
	now, ref, err := gateBooks(ctx, p, ask, sides{at: at, head: head, base: base}, &in, out)
	if ref != nil || err != nil || in.Gone != "" {
		return in, ref, err
	}
	hist := join(now.Dir, format.HistoryFile)
	in.Book, in.HistoryFile = now.Compared(), hist
	in.Beside = besideGovernance(at, head, now.Dir, in.Tables)
	if in.History, err = readOr(head, ask.Root, hist); err != nil {
		return in, nil, err
	}
	if in.WithdrawnList, err = readOr(head, ask.Root, release.WithdrawnPath); err != nil {
		return in, nil, err
	}
	in.Releases, out.Releases, err = releases(ctx, p, ask.Root, hist)
	if err == nil && out.Releases == 0 {
		out.Unavailable = append(out.Unavailable, release.NoReleaseRead())
	}
	return in, nil, err
}

// besideGovernance are the files head holds another way than at does, but for those a
// change of the governance writes in the rulebook at dir: its identity,
// decisions.jsonl and history.jsonl. A submodule is in neither tree.
func besideGovernance(at, head *revTree, dir string, tables bool) []string {
	identity := "rulebook.yaml"
	if tables {
		identity = format.RulebookFile
	}
	own := []string{join(dir, identity), join(dir, decisionsFile), join(dir, format.HistoryFile)}
	var out []string
	for _, p := range slices.Concat(at.paths(), head.paths()) {
		was, held := at.files[p]
		is, holds := head.files[p]
		if (held != holds || was.Object != is.Object || was.Exec != is.Exec || was.Link != is.Link) && !slices.Contains(own, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// releases are the repository's release tags, each with the digests of the
// entries history.jsonl holds at it, and how many release tags it read. A tag
// that is not of the release form (release.IsReleaseTag) is no release and
// is not read; a tag of a release folder is read at its commit's parent
// (parentHistory); any other with no history.jsonl at that path shipped no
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
			b, err = parentHistory(ctx, p, root, t, hist)
		}
		if errors.Is(err, port.ErrLinked) {
			return nil, 0, fmt.Errorf("the tag %s has a symbolic link at %s, so its history cannot be read: %w", t.Name, linkPath(err, hist), err)
		}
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
		why, hint = "there is no merge base of "+ref+" and HEAD to hold the history to: "+err.Error(), "git fetch origin, or set "+BaseRefKey+" to a ref this clone has, then gragas check again"
	case errors.Is(err, port.ErrNoBase):
		why, hint = "the base ref "+ref+" and HEAD have no one merge base: "+err.Error(), "set "+BaseRefKey+" to the branch this one was made from"
	default:
		return nil, false
	}
	out, nerr := model.NewRefusal(model.NotReady, why, nil, hint)
	return &out, nerr == nil
}
