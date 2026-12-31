package coreapi

// The plan of a release (docs/spec.md S11, S68): what a yes would write,
// worked out and written nowhere. One function makes it, for the dry listing
// and for the apply alike (cli.commands.17): the release before it, read from
// its folder, this release assembled with the version the diff computes,
// every file of the release folder, each input with its digest, the
// fingerprint the folder will have, and what the release is refused over or
// only told. Nothing here reads the clock (the date is the caller's, taken
// once), nothing reads git, and nothing is written but the scratch folder the
// fingerprint is taken in.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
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
	// Actions is the file of the closed table of consumer actions.
	Actions []byte
	// Note and Sentences are the person's rewrite of the proposed release note
	// and of the sentence of each change, by the entry's entity, a newline and
	// its change kind; the fingerprint covers them, as the changelog holds
	// them.
	Note      string
	Sentences map[string]string
	// Expected is the size of bump the person expects, patch, minor or major,
	// and empty for none.
	Expected string
	// Previous is the folder of the release before this one, "" for a first
	// release.
	Previous string
	// Inputs are what the owner built for the release.
	Inputs OwnerInputs
	// NamesFile is the names list the release may hold no name of, "" for none.
	NamesFile string
	// OpenHistory opens the git of Root, asked for only when a row of
	// checkers.jsonl names tests. nil: the history of the ports.
	OpenHistory func() port.History
}

// ReleasePlan is a release as a yes would publish it.
type ReleasePlan struct {
	// Nothing is true when nothing differs from the last release.
	Nothing bool
	// First is true for a release with none before it.
	First bool
	// Previous is the version of the previous release, "" for a first release.
	Previous string
	// Version is the release's: the bump's, or identity's for a first
	// release. It names the folder, <out>/<version>/.
	Version string
	// Identity is the name of the file the release writes the version into,
	// in the form the rulebook is kept in.
	Identity string
	// Level is the size of the bump, "" for a first release.
	Level string
	// Bundle is the release as assembled, which Files are made from.
	Bundle model.Bundle
	// Changelog is the entry the release adds.
	Changelog model.ChangelogRelease
	// Refused is what the release is refused over, each with its cause.
	Refused []model.BundleRefusal
	// Told is what it is listed with and not refused over, each line by its said.
	Told []string
	said []project.Said
	// Unproven is told's lines of the bindings that ship without a proof,
	// one a binding or more, so a surface may show a part of them.
	Unproven []string
	// LeftOut counts the proof results left out of the release because they
	// are out of date.
	LeftOut int
	// Inputs are the owner's inputs, each with its digest.
	Inputs []ReleaseInput
	// Names is what the names list was asked of, or that the names check did not
	// run.
	Names string
	// Files are the files of the release folder, sorted by path.
	Files []model.File
	// Fingerprint is go-files' treesum of the folder Files make: the
	// release's one name for its bytes.
	Fingerprint string
}

// PlanRelease is the plan of the release of the rulebook at ask.Root. A
// rulebook with findings is ErrNotReady, as AssembleBundle says. The version
// is never typed: identity's for a first release, the bump of the diff from
// the previous release after it. A release with nothing changed since the
// previous one is Nothing, and has no further plan. A rulebook on a base is
// released over the base's release, and one that is not read here is not ready;
// another release of a base under it is a change. Refused: a blocked entry,
// an entry conflict a decision settles (nothing assembled says which rule
// won), a chain that does not resolve, what the checker code is
// refused over, a version
// that cannot be the bump's, and a declared version that is neither the
// previous release's nor this one's. A name on the names list, in the rulebook or
// in a file the release would write, is an error that refuses it, and a list that
// is set and cannot be read or holds no name is one that is not ready. A refused release has no files and no
// fingerprint. Told: a binding that ships unproven, a bump larger than
// expected, and a tested-set version no proof column holds.
func PlanRelease(ctx context.Context, p port.Ports, ask ReleaseAsk) (ReleasePlan, error) {
	actions, err := release.ReadActions(ask.Actions)
	if err != nil {
		return ReleasePlan{}, fmt.Errorf("read the consumer actions: %w", err)
	}
	expected, err := expectedLevel(ask.Expected)
	if err != nil {
		return ReleasePlan{}, err
	}
	base := release.Derivation{Actions: actions, Words: release.Words{Note: ask.Note, Sentences: ask.Sentences}}
	plan := ReleasePlan{First: ask.Previous == ""}
	p, before, taken, err := releaseStart(ctx, p, ask)
	if err != nil {
		return ReleasePlan{}, err
	}
	rep, err := bookToRelease(ctx, p, ask)
	if err != nil {
		return ReleasePlan{}, err
	}
	if plan.Identity, err = identityName(p.Tree, ask.Root); err != nil {
		return ReleasePlan{}, err
	}
	if err := namesMinEngine(p, ask, rep); err != nil {
		return ReleasePlan{}, err
	}
	if err := saysPrivate(taken, rep); err != nil {
		return ReleasePlan{}, err
	}
	version := rep.Book.Identity.Version
	prev := before.bundle
	if prev != nil {
		plan.Previous = prev.Release.Version
		version = plan.Previous
	}
	base.Previous, base.First = prev, plan.First
	bundleAsk := BundleAsk{Root: ask.Root, Say: ask.Releases.Say, Engine: ask.Engine, Released: true, Contracts: ask.Releases.Contracts, Shipped: before.trial}
	bundleAsk.Release = model.BundleRelease{Version: version, Date: ask.Date, Note: ask.Note}
	folders, code, err := plannedCheckers(ctx, p, ask, rep.Dir, taken)
	if err != nil {
		return ReleasePlan{}, err
	}
	ask.Inputs.Checkers, bundleAsk.Code = append(ask.Inputs.Checkers, folders...), code
	bundleAsk.taken, bundleAsk.under = taken, taken.under
	draft, err := AssembleBundle(ctx, p, bundleAsk)
	if err != nil {
		return ReleasePlan{}, err
	}
	derive, err := derivationOf(ctx, p, ask, draft, base)
	if err != nil {
		return ReleasePlan{}, err
	}
	if derive.Plugins, err = shippedSteps(ctx, p, ask, rep.Dir, draft, derive); err != nil {
		return ReleasePlan{}, err
	}
	if sameRelease(prev, draft, derive) {
		plan.Nothing = true
		return plan, nil
	}
	got, err := release.Derive(draft, derive)
	if err != nil {
		return ReleasePlan{}, fmt.Errorf("derive the release's bump: %w", err)
	}
	// the draft carried the last version, so it is held to the bump's only by
	// the bundle that carries the bump's
	plan.Version = got.Bumped.Version
	if prev != nil {
		plan.Level = got.Bumped.Level.String()
	}
	bundleAsk.Release.Version = plan.Version
	var aged proofAge
	var notes []project.Said
	bundleAsk.aged, bundleAsk.notes = &aged, &notes
	if plan.Bundle, err = AssembleBundle(ctx, p, bundleAsk); err != nil {
		return ReleasePlan{}, err
	}
	if got, err = release.Derive(plan.Bundle, derive); err != nil {
		return ReleasePlan{}, fmt.Errorf("derive the release's changelog: %w", err)
	}
	got.Changelog = withListed(got.Changelog, plan.Bundle)
	plan.Changelog = got.Changelog
	// the bundle carries what was derived for it, as the writer requires
	plan.Bundle.Derived, plan.Bundle.Gaps, plan.Bundle.Bump = true, nil, got.Bumped.Level.String()
	plan.Bundle.Changelog, plan.Bundle.RuleMaps = got.Changelog, got.RuleMaps
	won, err := wonOverLocks(ctx, p.Plugins, ask.Root, plan.Bundle.Book, taken.under)
	if err != nil {
		return ReleasePlan{}, err
	}
	plan.Refused = slices.Concat(refusedOf(plan, got), lockRefusals(won), versionRefusals(rep, plan), noteRefusals(plan), renamedRefusals(prev, plan.Bundle))
	plan.LeftOut = len(aged.stale)
	plan.Unproven = unproven(plan.Bundle, aged)
	plan.said = append(byWords(told(plan.Bundle, aged, got.Bumped, expected)), notes...)
	plan.said = append(plan.said, slices.Concat(stepsSaid(derive.Plugins), atBaseSaid(aged.atBase), taken.said(plan.Bundle.Book))...)
	plan.Told = eachSaid(plan.said, asIs)
	if len(plan.Refused) > 0 {
		// a refused release has nothing a yes could write, so no folder
		return plan, nil
	}
	return withFolder(ctx, p, rep, plan, folderAsk{ask: ask, taken: taken, proven: aged.atBase, judged: code, dir: rep.Dir, maps: got.Maps, before: before.changelog})
}

// withFolder is plan with the files of the folder f says, the names held to
// what they may not say and the folder's fingerprint.
func withFolder(ctx context.Context, p port.Ports, rep BookReport, plan ReleasePlan, f folderAsk) (ReleasePlan, error) {
	var err error
	if plan.Files, plan.Inputs, err = folderFiles(ctx, p, plan, f); err != nil {
		return ReleasePlan{}, err
	}
	plan.said = append(plan.said, byWords(harnessesTold(plan.Files))...)
	plan.Told = eachSaid(plan.said, asIs)
	if plan.Names, err = holdsNoName(rep, plan.Files); err != nil {
		return ReleasePlan{}, err
	}
	if plan.Fingerprint, err = fingerprintOf(ctx, p, plan.Files); err != nil {
		return ReleasePlan{}, err
	}
	return plan, nil
}

// releasedBefore is the release ask names before this one, none for a first.
func releasedBefore(ctx context.Context, p port.Ports, ask ReleaseAsk) (previousRelease, error) {
	if ask.Previous == "" {
		return previousRelease{}, nil
	}
	return readPrevious(ctx, p, ask.Previous, ask.Releases.Contracts)
}

// WriteRelease writes the folder plan makes to <out>/<version>/, and holds
// the folder written to the plan's fingerprint. A plan of nothing, or a
// refused one, writes nothing and is refused.
func WriteRelease(ctx context.Context, p port.Ports, out string, plan ReleasePlan) error {
	if plan.Nothing || len(plan.Refused) > 0 || plan.Fingerprint == "" {
		return &release.Refusal{Msg: "the plan has no release folder to write", Hint: "make a plan that is not refused, with a change since the previous release", Advice: true}
	}
	return writeFolder(ctx, p, out, plan.Version, plan.Files, plan.Fingerprint)
}

// releaseStart reads the release before this one, and answers the ports the
// rulebook is then read through: for one on a base, its folder holds the base's
// files under its own.
func releaseStart(ctx context.Context, p port.Ports, ask ReleaseAsk) (port.Ports, previousRelease, takenCode, error) {
	before, err := releasedBefore(ctx, p, ask)
	if err != nil {
		return p, before, takenCode{}, err
	}
	p, taken, err := onBase(ctx, p, ask.Releases, ask.Root)
	return p, before, taken, err
}

// derivationOf is what the release's change is derived from: how bindings
// compare by the rank of the plugins that serve their tools, and the books the
// rule maps are made toward. A tool no plugin serves is compared as written.
// It says too which tools have no warning level, and which have lost it.
func derivationOf(ctx context.Context, p port.Ports, ask ReleaseAsk, draft model.Bundle, d release.Derivation) (release.Derivation, error) {
	rk := newRankers(p.Plugins, ask.Root).reading(draft.Book.Identity)
	rk.open(ctx)
	d.NoWarning, d.NoPlugin = warningsOf(rk.by)
	d.Compare = bindingCompare(rk.of(ctx))
	toward, err := towardBooks(ctx, p, ask.Releases, draft.Book, ruleMapCompare(rk.of(ctx)))
	cerr := rk.close()
	if _, unserved := errors.AsType[*UnservedTools](cerr); cerr != nil && !unserved {
		return release.Derivation{}, cerr
	}
	d.Toward = toward
	if err != nil {
		return d, err
	}
	d.LostWarning, err = lostWarningOf(p, ask, d.Previous, d.NoWarning)
	return d, err
}

// refusedOf is what the release is refused over: what the derivation refuses,
// what the bundle's checker code and its resolved chain are refused over, and
// each open entry conflict of the book, its base's lines with it.
// One a decision settles passes: the release holds the decision, and a project
// takes the winner from it.
func refusedOf(plan ReleasePlan, got release.Derived) []model.BundleRefusal {
	out := slices.Concat(got.Refusals, plan.Bundle.Refusals)
	for _, c := range plan.Bundle.Chain.Conflicts {
		if c.Open() {
			out = append(out, link.ConflictRefusal(c))
		}
	}
	return out
}

// lockRefusals are the findings on locked rules as what a release is refused
// over.
func lockRefusals(found []model.Finding) []model.BundleRefusal {
	out := make([]model.BundleRefusal, len(found))
	for i, f := range found {
		out[i] = model.BundleRefusal{Subject: f.Entity, Why: f.Msg}
	}
	return out
}

// noteRefusals is the refusal of an empty note on a release that is not the
// first: a note of blanks takes the place of the proposed one and says nothing.
func noteRefusals(plan ReleasePlan) []model.BundleRefusal {
	if plan.First || strings.TrimSpace(plan.Changelog.Note) != "" {
		return nil
	}
	return []model.BundleRefusal{{
		Subject: "release " + plan.Version,
		Why:     "its note is empty: write what the release changes, or give no note and take the proposed one",
	}}
}
