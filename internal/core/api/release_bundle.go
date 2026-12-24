package coreapi

// The bundle of a release (docs/spec.md 16.9): the book, and what the link,
// proof and format contexts derive from it, read from one load and handed to
// the release context, which assembles it, and to the contract, which writes
// it. Nothing here reads the clock: the release's date is the caller's.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BundleWords are the text a person wrote over the proposed changelog: a field
// left empty keeps the proposal.
type BundleWords struct {
	// Note is the release note.
	Note string
	// Sentences are each entry's sentence, by the entry's entity, a newline and
	// its change kind.
	Sentences map[string]string
}

// BundleAsk is what a bundle is built from beyond the rulebook.
type BundleAsk struct {
	// Root is the repository the rulebook is in.
	Root model.Root
	// Say is the run's SayBeforeCut, as ProveAsk's.
	Say func(string) string
	// Engine is this engine's version.
	Engine string
	// Release is the release's version, date and note.
	Release model.BundleRelease
	// Released is false for a working build marked unreleased.
	Released bool
	// Contracts is the contract's schemas, which read the proof grid.
	Contracts port.Schema
	// Derive asks for the bump, the changelog and the rule maps to be derived
	// from Previous, Words and Toward. Without it the bundle names them as gaps,
	// for a caller that derives them itself.
	Derive bool
	// Previous is what the last release holds, nil for a first release. The
	// caller reads it from the last release's folder; nothing here opens it.
	Previous *model.Bundle
	// Shipped is the versions that shipped each rule on trial before this
	// release, by its id, as the last release's changelog lists them.
	Shipped map[model.RuleID][]string
	// Words is the person's note and sentences over the proposed changelog.
	Words BundleWords
	// Code is the built checkers the release holds beside the ones the book
	// declares.
	Code []model.CheckerRecord
	// Toward are the books of the rulebooks the book declares a rule map
	// toward, by their own names; the caller reads each.
	Toward []model.Book
	// aged, when not nil, is set to what the age of the grid's cells came to.
	aged *proofAge
	// notes, when not nil, is set to what the presets' generation noted.
	notes *[]project.Said
}

// AssembleBundle is the bundle of the rulebook at ask.Root: its book, the
// standing of each rule under its proof grid and the open entry conflicts,
// both directions of coverage, each translation's staleness, each part's
// guide and each binding's proof, assembled by the release context. A
// rulebook with findings is ErrNotReady, naming the first: a release is of a
// book that reads whole. A plugin that fails to open, rank or close ends the
// run on its error (fail closed); a tool no plugin serves is compared as
// written, as check compares it, and has no preset. The presets are the
// files the plugins write, as gragas preset writes them; the releases that
// shipped a rule on trial are ask.Shipped and this release, when the history
// in the tree left the rule on trial. A cell of the grid proven on other
// inputs than today's is left out, so the bundle and proof.json read it as not
// proven (agedCells); ask.aged is told which.
func AssembleBundle(ctx context.Context, p port.Ports, ask BundleAsk) (model.Bundle, error) {
	rep, err := LoadBook(ctx, p, ask.Root)
	rep = rep.saying(ask.Say)
	if err != nil {
		return model.Bundle{}, err
	}
	if len(rep.Findings) > 0 {
		return model.Bundle{}, fmt.Errorf("%w: the rulebook has %d finding(s), the first: %s: %s; run gragas check", ErrNotReady, len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	var derive *release.Derivation
	if ask.Derive {
		var err error
		if derive, err = bundleDerivationOf(p, ask); err != nil {
			return model.Bundle{}, err
		}
	}
	book := rep.Book
	rk := newRankers(p.Plugins, ask.Root).reading(book.Identity)
	chain := link.ChainOf(book, rk.of(ctx))
	rk.open(ctx)
	adapters := adaptersOf(book, rk.by)
	if err := rk.close(); err != nil {
		// a tool no plugin serves compares its values as written, as check
		// compares them, so the conflicts are the ones the gate showed; any
		// other error ends the run
		if _, ok := errors.AsType[*UnservedTools](err); !ok {
			return model.Bundle{}, err
		}
	}
	g, err := proof.Read(p.Tree, ask.Root, rep.Dir, gridDecoder(p, ask.Contracts))
	if err != nil {
		return model.Bundle{}, fmt.Errorf("read the proof grid: %w", err)
	}
	written := len(g.Cells)
	if g.Cells, err = currentCells(ctx, p, ask, rep, g.Cells); err != nil {
		return model.Bundle{}, err
	}
	// the release fixes the tested set from prove's proposal: the bundle
	// ships it, and the yes writes it to the identity
	book.Identity.Tested = release.FixedTested(book.Identity.Tested, g.TestedSet)
	if ask.Released {
		// so is the version: the identity is its one home, and the bundle's
		// identity and its release name the same one
		book.Identity.Version = ask.Release.Version
	}
	held, err := link.Derive(book, proof.Truths(book, g.Cells), chain)
	if err != nil {
		return model.Bundle{}, fmt.Errorf("derive what is held: %w", err)
	}
	up, err := readUpstream(p.Tree, ask.Root, rep.Dir, p.Schema)
	if err != nil {
		return model.Bundle{}, err
	}
	guides, err := guidesOf(p.Tree, ask.Root, rep.Dir, book.Structure)
	if err != nil {
		return model.Bundle{}, err
	}
	var open []model.GateFinding
	for _, f := range link.Findings(link.Facts{Book: book, Conflicts: chain.Conflicts}) {
		if f.Kind == model.GateConflict {
			open = append(open, f)
		}
	}
	code, err := checkerFiles(p, ask.Root, rep.Dir, rep.Checkers)
	if err != nil {
		return model.Bundle{}, err
	}
	presets, err := bundlePresets(ctx, p, ask, book, chain)
	if err != nil {
		return model.Bundle{}, err
	}
	trial, err := trialShipped(p, ask, book, join(rep.Dir, format.HistoryFile))
	if err != nil {
		return model.Bundle{}, err
	}
	g.Cells = proof.Named(book, g.Cells)
	bundle := release.AssembleBundle(release.Inputs{
		ProofComplete: len(g.Cells) == written,
		Book:          book,
		Contract:      model.ContractVersion,
		Engine:        ask.Engine,
		Release:       ask.Release,
		Released:      ask.Released,
		Held:          held,
		Guides:        guides,
		Grid:          g,
		Proof:         cellsByBinding(g.Cells),
		Coverage:      link.Coverage(book, held, up),
		Conflicts:     open,
		Chain:         chain,
		Checkers:      rep.Checkers,
		// the files each own artifact is digested from, and the parent's and
		// imports' code its references are listed against
		CheckerFiles: code,
		Carried:      rep.Carried,
		Adapters:     adapters,
		Presets:      presets,
		TrialShipped: trial,
		Derive:       derive,
	})
	rows, unmet := release.RowCode(ask.Code, book.Identity.Governance, book.Identity.Owners, book.History)
	bundle.Code, bundle.Refusals = append(bundle.Code, rows...), append(bundle.Refusals, unmet...)
	return bundle, nil
}

// checkerFiles are the files of each of the rulebook's own checker code
// artifacts, by name: every file under checkers/<name>/ below the rulebook's
// folder dir, in every scope, since a tool loads an untracked file as readily
// as a tracked one, each path relative to the artifact's folder. An import's
// artifact, declared by reference, has no files here.
func checkerFiles(p port.Ports, root model.Root, dir string, declared []model.Checker) (map[string][]model.File, error) {
	out := map[string][]model.File{}
	for _, c := range declared {
		if c.From != "" {
			continue
		}
		base := path.Join(dir, model.CheckersDir, c.Name)
		entries, err := p.Tree.List(root, base, model.Every)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.Dir {
				continue
			}
			data, err := p.Tree.Read(root, e.Path)
			if err != nil {
				return nil, err
			}
			out[c.Name] = append(out[c.Name], model.File{Path: strings.TrimPrefix(e.Path, base+"/"), Data: data})
		}
	}
	return out, nil
}

// adaptersOf is the plugin that serves each tool the book's bindings name,
// with the plugin's version, in the order the tools are first named. A
// binding past rung 5 names a review question and no tool entry, and a tool
// no plugin serves used no adapter, as the gate's no-adapter finding says.
func adaptersOf(book model.Book, by map[string]port.Plugin) []model.BundleAdapter {
	var out []model.BundleAdapter
	seen := map[string]bool{}
	for _, r := range book.Rules {
		for _, x := range r.Bindings {
			pl, ok := by[x.Tool]
			if x.Rung >= model.MaxRung || seen[x.Tool] || !ok {
				continue
			}
			seen[x.Tool] = true
			out = append(out, model.BundleAdapter{Tool: x.Tool, Version: pl.Manifest().Version})
		}
	}
	return out
}

// EncodeBundle is the bytes of b, by the contract's encoder held to its
// schemas: a bundle with a gap is refused, naming each.
func EncodeBundle(p port.Ports, b model.Bundle, contracts port.Schema) ([]byte, error) {
	if contracts == nil {
		return nil, errors.New("this build has no contract schemas, so no bundle can be written")
	}
	// the writer judges the checker code again from the bundle itself, so a
	// list of refusals handed in is never the only one
	b.Refusals = withRefusals(b.Refusals, release.RecheckCode(b))
	data, err := contract.EncodeBundle(b, contract.Schemas{Check: contracts, Files: p.Assets})
	if err != nil {
		return nil, fmt.Errorf("encode the bundle: %w", err)
	}
	return data, nil
}

// guidesOf is the path of each part's guide below the rulebook's folder, by
// part slug, for each part that has one.
func guidesOf(tree port.Tree, root model.Root, dir string, s model.Structure) (map[string]string, error) {
	out := map[string]string{}
	for _, l := range s.Layers {
		for _, part := range l.Parts {
			rel := path.Join(l.Slug, part.Slug, format.GuideFile)
			_, err := tree.Stat(root, path.Join(dir, rel))
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				return nil, err
			default:
				out[part.Slug] = rel
			}
		}
	}
	return out, nil
}

// cellsByBinding finds the cell a binding's proof summary shows: the first
// cell of the grid keyed by the binding, as the proof context keys it.
func cellsByBinding(cells []model.Cell) func(model.BindingRef) (model.Cell, bool) {
	first := map[string]model.Cell{}
	for _, c := range cells {
		if _, ok := first[c.Binding]; !ok {
			first[c.Binding] = c
		}
	}
	return func(ref model.BindingRef) (model.Cell, bool) {
		c, ok := first[proof.BindingText(ref)]
		return c, ok
	}
}
