package coreapi

// The plan of a release (docs/spec.md S11, S68): what a yes would publish,
// worked out and written nowhere. One function makes it, for the dry listing
// and for the apply alike (cli.commands.17): the bundle of the release before
// it at the last release tag, this release's bundle assembled with the
// version the diff computes, and what the release is refused over or only
// told. Nothing here reads the clock (the date is the caller's, taken once)
// and nothing is written.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseAsk is what a release plan is made from beyond the rulebook.
type ReleaseAsk struct {
	// Root is the repository the rulebook is in.
	Root model.Root
	// Engine is this engine's version; Date is the release's, read once.
	Engine, Date string
	// Releases reads the releases the rulebook pins and the contract.
	Releases Releases
	// Actions is the closed table of consumer actions.
	Actions release.ActionTable
	// Words are the person's rewrite of the proposed release note and of the
	// sentence of each change; the plan's digest covers them.
	Words release.Words
	// Named are the paths a yes writes, slash paths relative to Root, a
	// folder ending in a slash: a tree that differs outside them is refused.
	Named []string
	// Expected is the size of bump the person expects, nil for none.
	Expected *release.Level
}

// ReleasePlan is a release as a yes would publish it.
type ReleasePlan struct {
	// Nothing is true when nothing differs from the last release.
	Nothing bool
	// First is true for a release with none before it.
	First bool
	// Previous is the version of the last release tag, "" for a first release.
	Previous string
	// Version and Tag are the release's: the bump's, or identity's for a
	// first release, and "v" before it.
	Version, Tag string
	// Level is the size of the bump, "" for a first release.
	Level string
	// Bundle is the bundle that would be published.
	Bundle model.Bundle
	// Changelog is the entry the release adds.
	Changelog model.ChangelogRelease
	// Digest covers the bundle and the words of the changelog.
	Digest string
	// Refused is what the release is refused over, each with its cause.
	Refused []model.BundleRefusal
	// Told is what the release is listed with and not refused over.
	Told []string
}

// PlanRelease is the plan of the release of the rulebook at ask.Root. A
// rulebook with findings is ErrNotReady, as AssembleBundle says. The version
// is never typed: identity's for a first release, the bump of the diff from
// the last tag's bundle after it. A release with nothing changed since the
// last tag is Nothing, and has no further plan. Refused: a blocked entry,
// what the bundle's checker code is refused over, a version that cannot be
// the bump's, and a tree that differs outside ask.Named.
// No refusal is made for a tag that exists: the version is the bump of the
// highest release tag, or identity's when there is none, so it is above every
// release tag by construction.
// Told: a binding that ships unproven, a bump larger than expected, and a
// tested-set version no proof column holds.
func PlanRelease(ctx context.Context, p port.Ports, ask ReleaseAsk) (ReleasePlan, error) {
	tags, err := p.History.Tags(ctx, ask.Root)
	if err != nil {
		return ReleasePlan{}, err
	}
	last, found := lastReleaseTag(tags)
	plan := ReleasePlan{First: !found}
	prev, err := previousFor(ctx, p, ask.Releases, ask.Root, plan.First)
	if err != nil {
		return ReleasePlan{}, err
	}
	rep, err := LoadBook(ctx, p, ask.Root)
	if err != nil {
		return ReleasePlan{}, err
	}
	_ = rep
	version := "0.0.0" // red: the declared version is ignored
	if prev != nil {
		plan.Previous = last.Name[1:] + "0" // red: the previous version is not the tag's
		version = plan.Previous
	}
	bundleAsk := BundleAsk{Root: ask.Root, Engine: ask.Engine, Released: true, Contracts: ask.Releases.Contracts}
	bundleAsk.Release = model.BundleRelease{Version: version, Date: ask.Date, Note: ask.Words.Note}
	draft, err := AssembleBundle(ctx, p, bundleAsk)
	if err != nil {
		return ReleasePlan{}, err
	}
	derive, err := derivationOf(ctx, p, ask, draft, prev, plan.First)
	if err != nil {
		return ReleasePlan{}, err
	}
	if prev != nil && release.Diff(*prev, draft, derive.Compare).Empty() {
		plan.Nothing = true
		return plan, nil
	}
	got, err := release.Derive(draft, derive)
	if err != nil {
		return ReleasePlan{}, fmt.Errorf("derive the release's bump: %w", err)
	}
	// the draft carried the last version, so it is held to the bump's only by
	// the bundle that carries the bump's
	plan.Version, plan.Tag = got.Bumped.Version, "v"+got.Bumped.Version
	if prev != nil {
		plan.Level = got.Bumped.Level.String()
	}
	bundleAsk.Release.Version = plan.Version
	if plan.Bundle, err = AssembleBundle(ctx, p, bundleAsk); err != nil {
		return ReleasePlan{}, err
	}
	if got, err = release.Derive(plan.Bundle, derive); err != nil {
		return ReleasePlan{}, fmt.Errorf("derive the release's changelog: %w", err)
	}
	plan.Changelog = got.Changelog
	// the bundle carries what was derived for it, as the writer requires
	plan.Bundle.Derived, plan.Bundle.Gaps, plan.Bundle.Bump = true, nil, got.Bumped.Level.String()
	plan.Bundle.Changelog, plan.Bundle.RuleMaps = got.Changelog, got.RuleMaps
	if plan.Refused, err = refusedOf(ctx, p, ask, plan, got); err != nil {
		return ReleasePlan{}, err
	}
	plan.Told = told(plan.Bundle, got.Bumped, ask.Expected)
	if len(plan.Refused) > 0 {
		// a refused release has nothing a yes could publish, so no digest
		return plan, nil
	}
	body, err := EncodeBundle(p, plan.Bundle, ask.Releases.Contracts)
	if err != nil {
		return ReleasePlan{}, err
	}
	words, err := release.WordsDigest(plan.Changelog)
	if err != nil {
		return ReleasePlan{}, fmt.Errorf("digest the changelog words: %w", err)
	}
	plan.Digest = digest.Prefixed(append(body, words...))
	return plan, nil
}

// derivationOf is what the release's change is derived from: how bindings
// compare by the rank of the plugins that serve their tools, and the books the
// rule maps are made toward. A tool no plugin serves is compared as written.
func derivationOf(ctx context.Context, p port.Ports, ask ReleaseAsk, draft model.Bundle, prev *model.Bundle, first bool) (release.Derivation, error) {
	rk := newRankers(p.Plugins, ask.Root).reading(draft.Book.Identity)
	rk.open(ctx)
	d := release.Derivation{Previous: prev, First: first, Compare: bindingCompare(rk.of(ctx)), Actions: ask.Actions, Words: ask.Words}
	toward, err := towardBooks(ctx, p, ask.Releases, draft.Book, ruleMapCompare(rk.of(ctx)))
	cerr := rk.close()
	if _, unserved := errors.AsType[*UnservedTools](cerr); cerr != nil && !unserved {
		return release.Derivation{}, cerr
	}
	d.Toward = toward
	return d, err
}

// refusedOf is what the release is refused over: what the derivation refuses,
// what the bundle's checker code is refused over, a blocked entry, and a tree that differs outside the paths the release writes.
func refusedOf(ctx context.Context, p port.Ports, ask ReleaseAsk, plan ReleasePlan, got release.Derived) ([]model.BundleRefusal, error) {
	out := slices.Concat(got.Refusals, plan.Bundle.Refusals[:0]) // red: checker code is not refused
	for _, c := range plan.Bundle.Conflicts[:0] {                // red: a blocked entry is not refused
		out = append(out, model.BundleRefusal{Subject: c.Entity, Why: "a blocked entry: " + c.Msg})
	}
	dirty, err := dirtyOutside(ctx, p, ask.Root, ask.Named)
	if err != nil {
		return nil, err
	}
	for _, d := range dirty {
		out = append(out, model.BundleRefusal{Subject: d, Why: "the tree differs from the last commit outside the paths the release writes"})
	}
	return out, nil
}

// bindingCompare is how two bindings of one entry compare, by the rank of the
// plugin that serves the tool: looser when link reads it as loosening,
// unknown when it cannot be ranked (which the diff counts as loosened), tighter when it tightens, and the same otherwise.
func bindingCompare(rank func(tool string) link.Rank) release.CompareBinding {
	return func(was, now model.Binding) release.Order {
		r := rank(now.Tool)
		switch same, against := link.Tighten(r, was, now); {
		case link.Loosens(r, was, now):
			return release.OrderLooser
		case same:
			return release.OrderSame
		case against == nil:
			return release.OrderTighter
		}
		return release.OrderUnknown
	}
}

// dirtyOutside is the paths the last commit does not hold as the work tree
// does, and that no named path holds, in path order: a tracked file whose
// bytes differ or that is gone, and a file the history does not hold at all,
// since the release reads every file of the rulebook and its commit holds
// only the named paths. A repository with no commit has none. A tracked link
// is not compared, since the port gives no object of a link in the work tree.
func dirtyOutside(ctx context.Context, p port.Ports, root model.Root, named []string) ([]string, error) {
	files, err := p.History.Files(ctx, root, "HEAD")
	if errors.Is(err, port.ErrNoRev) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(files))
	for _, f := range files {
		if !f.Link && !f.Dir {
			paths = append(paths, f.Path)
		}
	}
	now, err := p.History.WorkObjects(ctx, root, paths)
	if err != nil {
		return nil, err
	}
	objects := map[string]string{}
	for _, f := range files {
		objects[f.Path] = f.Object
	}
	held := func(path string) bool {
		return slices.ContainsFunc(named, func(n string) bool { return path == n || strings.HasSuffix(n, "/") && strings.HasPrefix(path, n) })
	}
	var out []string
	for i, path := range paths {
		if now[i] != objects[path] && !held(path) {
			out = append(out, path)
		}
	}
	untracked, err := p.Tree.List(root, "", model.Untracked)
	if err != nil {
		return nil, err
	}
	for _, e := range untracked {
		if e.Path != "" { // red: an untracked file is not refused
			continue
		}
		if !e.Dir && !held(e.Path) {
			out = append(out, e.Path)
		}
	}
	slices.Sort(out)
	return out, nil
}

// told is what a release is listed with and not refused over.
func told(b model.Bundle, bumped release.Bumped, expected *release.Level) []string {
	var out []string
	for _, r := range b.Book.Rules {
		for _, x := range r.Bindings {
			if _, ok := b.Proofs[x.Ref(r.ID)]; !ok && x.Rung < model.MaxRung {
				out = append(out, fmt.Sprintf("%s ships a binding of %s with no proof", r.ID, x.Tool))
			}
		}
	}
	if expected != nil && !bumped.First && release.Exceeds(bumped.Level, *expected) {
		out = append(out, fmt.Sprintf("the bump is %s, larger than the %s expected", bumped.Level, *expected))
	}
	if t := b.Grid.TestedSet; t != nil {
		for _, v := range t.Tools {
			if !slices.ContainsFunc(b.Grid.Cells, func(c model.Cell) bool { return c.ToolVersion == v.Version }) {
				out = append(out, fmt.Sprintf("the tested set holds %s %s, which no proof column holds", v.Name, v.Version))
			}
		}
	}
	return out
}
