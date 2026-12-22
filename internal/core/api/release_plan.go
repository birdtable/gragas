package coreapi

// The plan of a release (docs/spec.md S11, S68): what a yes would write,
// worked out and written nowhere. One function makes it, for the dry listing
// and for the apply alike (cli.commands.17): the bundle of the release before
// it, read from that release's folder, this release's bundle assembled with
// the version the diff computes, every file of the release folder, each
// input with its digest, the fingerprint the folder will have, and what the
// release is refused over or only told. Nothing here reads the clock (the
// date is the caller's, taken once), nothing reads git, and nothing is
// written but the scratch folder the fingerprint is taken in.

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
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
	// Bundle is the bundle that would be written.
	Bundle model.Bundle
	// Changelog is the entry the release adds.
	Changelog model.ChangelogRelease
	// Refused is what the release is refused over, each with its cause.
	Refused []model.BundleRefusal
	// Told is what the release is listed with and not refused over.
	Told []string
	// Inputs are the owner's inputs, each with its digest.
	Inputs []ReleaseInput
	// Files are the files of the release folder, sorted by path.
	Files []model.File
	// Fingerprint is go-files' treesum of the folder Files make: the
	// release's one name for its bytes.
	Fingerprint string
}

// PlanRelease is the plan of the release of the rulebook at ask.Root. A
// rulebook with findings is ErrNotReady, as AssembleBundle says. The version
// is never typed: identity's for a first release, the bump of the diff from
// the previous release's bundle after it. A release with nothing changed
// since the previous one is Nothing, and has no further plan. Refused: a
// blocked entry, an entry conflict a decision settles (the bundle does not say
// which rule won), what the bundle's checker code is refused over, a version
// that cannot be the bump's, and a declared version that is neither the
// previous release's nor this one's. A refused release has no files and no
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
	var before previousRelease
	if !plan.First {
		if before, err = readPrevious(p, ask.Previous, ask.Releases.Contracts); err != nil {
			return ReleasePlan{}, err
		}
	}
	rep, err := LoadBook(ctx, p, ask.Root)
	if err != nil {
		return ReleasePlan{}, err
	}
	if plan.Identity, err = identityName(p.Tree, ask.Root); err != nil {
		return ReleasePlan{}, err
	}
	if err := namesMinEngine(p, ask, rep); err != nil {
		return ReleasePlan{}, err
	}
	version := rep.Book.Identity.Version
	prev := before.bundle
	if prev != nil {
		plan.Previous = prev.Release.Version
		version = plan.Previous
	}
	base.Previous, base.First = prev, plan.First
	bundleAsk := BundleAsk{Root: ask.Root, Engine: ask.Engine, Released: true, Contracts: ask.Releases.Contracts, Shipped: before.trial}
	bundleAsk.Release = model.BundleRelease{Version: version, Date: ask.Date, Note: ask.Note}
	draft, err := AssembleBundle(ctx, p, bundleAsk)
	if err != nil {
		return ReleasePlan{}, err
	}
	derive, err := derivationOf(ctx, p, ask, draft, base)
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
	plan.Version = got.Bumped.Version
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
	plan.Refused = append(refusedOf(plan, got), versionRefusals(rep, plan)...)
	plan.Told = told(plan.Bundle, got.Bumped, expected)
	if len(plan.Refused) > 0 {
		// a refused release has nothing a yes could write, so no folder
		return plan, nil
	}
	f := folderAsk{ask: ask, dir: rep.Dir, maps: got.Maps, before: before.changelog}
	if plan.Files, plan.Inputs, err = folderFiles(ctx, p, plan, f); err != nil {
		return ReleasePlan{}, err
	}
	if plan.Fingerprint, err = fingerprintOf(ctx, p, plan.Files); err != nil {
		return ReleasePlan{}, err
	}
	return plan, nil
}

// namesMinEngine refuses a release that would name no oldest engine, which its
// bundle must. The column is optional, as a book is written before it is
// released; prove's proposal in the grid names one where the book does not.
// Nothing is filled in. A book with findings is left to the draft, which
// refuses it for those.
func namesMinEngine(p port.Ports, ask ReleaseAsk, rep BookReport) error {
	if len(rep.Findings) > 0 {
		return nil
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Releases.Contracts))
	if err != nil {
		return fmt.Errorf("read the proof grid: %w", err)
	}
	if t := release.FixedTested(rep.Book.Identity.Tested, g.TestedSet); t != nil && t.MinEngine != "" {
		return nil
	}
	file := bookAt{dir: rep.Dir, tables: rep.tables}.identity()
	set := `add "min_engine":"X.Y.Z" to the row of ` + file
	if !rep.tables {
		set = "add min_engine: X.Y.Z under tested_set in " + file
	}
	return &release.Refusal{
		Word: model.NotReady,
		Msg:  "the rulebook names no min_engine, the oldest gragas that reads it",
		Hint: set + ", with that gragas's version, then run this again",
	}
}

// WriteRelease writes the folder plan makes to <out>/<version>/, and holds
// the folder written to the plan's fingerprint. A plan of nothing, or a
// refused one, writes nothing and is refused.
func WriteRelease(ctx context.Context, p port.Ports, out string, plan ReleasePlan) error {
	if plan.Nothing || len(plan.Refused) > 0 || plan.Fingerprint == "" {
		return &release.Refusal{Msg: "the plan has no release folder to write", Hint: "make a plan that is not refused, with a change since the previous release"}
	}
	return writeFolder(ctx, p, out, plan.Version, plan.Files, plan.Fingerprint)
}

// derivationOf is what the release's change is derived from: how bindings
// compare by the rank of the plugins that serve their tools, and the books the
// rule maps are made toward. A tool no plugin serves is compared as written.
func derivationOf(ctx context.Context, p port.Ports, ask ReleaseAsk, draft model.Bundle, d release.Derivation) (release.Derivation, error) {
	rk := newRankers(p.Plugins, ask.Root).reading(draft.Book.Identity)
	rk.open(ctx)
	d.Compare = bindingCompare(rk.of(ctx))
	toward, err := towardBooks(ctx, p, ask.Releases, draft.Book, ruleMapCompare(rk.of(ctx)))
	cerr := rk.close()
	if _, unserved := errors.AsType[*UnservedTools](cerr); cerr != nil && !unserved {
		return release.Derivation{}, cerr
	}
	d.Toward = toward
	return d, err
}

// refusedOf is what the release is refused over: what the derivation refuses,
// what the bundle's checker code is refused over, and each entry conflict of the
// book, open or settled.
func refusedOf(plan ReleasePlan, got release.Derived) []model.BundleRefusal {
	out := slices.Concat(got.Refusals, plan.Bundle.Refusals)
	for _, c := range plan.Bundle.Chain.Conflicts {
		out = append(out, link.ConflictRefusal(c, plan.Version))
	}
	return out
}

// versionRefusals is the refusal of a rulebook that declares a version which is
// neither the previous release's, which the yes raises, nor this release's,
// which a person may have written ahead of it. Any other was typed by hand, and
// is neither published nor written over.
func versionRefusals(rep BookReport, plan ReleasePlan) []model.BundleRefusal {
	declared := rep.Book.Identity.Version
	if plan.First || declared == plan.Previous || declared == plan.Version {
		return nil
	}
	return []model.BundleRefusal{{
		Subject: bookAt{dir: rep.Dir, tables: rep.tables}.identity(),
		Why: fmt.Sprintf("it declares version %s, which is neither %s, the last release, nor %s, which this release's changes make; set it to %s",
			declared, plan.Previous, plan.Version, plan.Version),
	}}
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

// told is what a release is listed with and not refused over.
func told(b model.Bundle, bumped release.Bumped, expected *release.Level) []string {
	var out []string
	if e := b.Book.Identity.Extends; e != nil && !model.PortableSource(e.Source) {
		out = append(out, fmt.Sprintf("the release names no source for its parent %s: a release carries an https:// or ssh:// address, and rulebook.yaml gives none", e.Rulebook))
	}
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

// expectedLevel is the size of bump named, nil for none.
func expectedLevel(name string) (*release.Level, error) {
	for _, l := range []release.Level{release.LevelPatch, release.LevelMinor, release.LevelMajor} {
		if l.String() == name {
			return &l, nil
		}
	}
	if name != "" {
		return nil, fmt.Errorf("the bump expected is %q, which is not patch, minor or major", name)
	}
	return nil, nil
}
