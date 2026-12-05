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
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BundleAsk is what a bundle is built from beyond the rulebook.
type BundleAsk struct {
	// Root is the repository the rulebook is in.
	Root model.Root
	// Engine is this engine's version.
	Engine string
	// Release is the release's version, date and note.
	Release model.BundleRelease
	// Released is false for a working build marked unreleased.
	Released bool
	// Contracts is the contract's schemas, which read the proof grid.
	Contracts port.Schema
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
// shipped a rule on trial are read from the history at each release tag and
// this release's own.
func AssembleBundle(ctx context.Context, p port.Ports, ask BundleAsk) (model.Bundle, error) {
	rep, err := LoadBook(ctx, p, ask.Root)
	if err != nil {
		return model.Bundle{}, err
	}
	if len(rep.Findings) > 0 {
		return model.Bundle{}, fmt.Errorf("%w: the rulebook has %d finding(s), the first: %s: %s; run gragas check", ErrNotReady, len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	book := rep.Book
	rk := newRankers(p.Plugins, ask.Root).reading(book.Identity)
	conflicts := link.Conflicts(book, rk.of(ctx))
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
	held, err := link.Derive(book, proof.Truths(book, g.Cells), model.Chain{Conflicts: conflicts})
	if err != nil {
		return model.Bundle{}, fmt.Errorf("derive what is held: %w", err)
	}
	up, err := readUpstream(p.Tree, ask.Root, rep.Dir)
	if err != nil {
		return model.Bundle{}, err
	}
	guides, err := guidesOf(p.Tree, ask.Root, rep.Dir, book.Structure)
	if err != nil {
		return model.Bundle{}, err
	}
	var open []model.GateFinding
	for _, f := range link.Findings(link.Facts{Book: book, Conflicts: conflicts}) {
		if f.Kind == model.GateConflict {
			open = append(open, f)
		}
	}
	code, err := checkerFiles(p, ask.Root, rep.Dir, rep.Checkers)
	if err != nil {
		return model.Bundle{}, err
	}
	presets, err := bundlePresets(ctx, p, ask.Root, book)
	if err != nil {
		return model.Bundle{}, err
	}
	trial, err := trialShipped(ctx, p, ask, book, join(rep.Dir, format.HistoryFile))
	if err != nil {
		return model.Bundle{}, err
	}
	texts := format.NewTexts(book)
	return release.AssembleBundle(release.Inputs{
		Book:     book,
		Contract: model.ContractVersion,
		Engine:   ask.Engine,
		Release:  ask.Release,
		Released: ask.Released,
		Held:     held,
		Stale: func(t model.Translation) bool {
			x, ok := texts.In(t.Entity, t.Field, t.Language)
			return ok && x.Stale
		},
		Guides:    guides,
		Grid:      g,
		Proof:     cellsByBinding(g.Cells),
		Coverage:  link.Coverage(book, held, up),
		Conflicts: open,
		Checkers:  rep.Checkers,
		// the files each own artifact is digested from, and the parent's and
		// imports' code its references are listed against
		CheckerFiles: code,
		Carried:      rep.Carried,
		Adapters:     adapters,
		Presets:      presets,
		TrialShipped: trial,
	}), nil
}

// bundlePresets is the preset file of each tool a plugin writes one for, by
// the plugin presetPlugins chooses, in the order of the tool and path: its
// path below the rulebook's folder, the digest of its bytes, and how many
// entries the tool's plugin was given (link.Shippable). A tool no plugin
// serves has no preset here, as it has no adapter. A plugin that fails to
// open, write or close ends the run (fail closed).
func bundlePresets(ctx context.Context, p port.Ports, root model.Root, book model.Book) (out []model.BundlePreset, err error) {
	served, err := presetPlugins(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			out, err = nil, cerr
		}
	}()
	gen, err := generatePresets(ctx, p, root, book, served)
	if err != nil {
		return nil, err
	}
	by, _ := shippableBy(book, served)
	for _, f := range gen.Files {
		out = append(out, model.BundlePreset{
			Tool:    f.Tool,
			Path:    path.Join(presetsDir, f.Tool, f.File.Path),
			Digest:  digest.Prefixed(f.File.Data),
			Entries: len(by[f.Tool]),
		})
	}
	return out, nil
}

// trialShipped is the releases that shipped each rule on trial, by its id,
// in release order and without the tag's "v": every release tag whose
// history.jsonl at hist holds an entry that left the rule on trial
// (lifecycle.TrialShipped), and this release, whose history is the one in
// the tree, whether or not it is tagged yet. A tag of this release's version
// is this release, read once. A rule not on trial, or shipped on trial by
// none, is not listed.
func trialShipped(ctx context.Context, p port.Ports, ask BundleAsk, book model.Book, hist string) (map[model.RuleID][]string, error) {
	tagged, _, err := releases(ctx, p, ask.Root, hist)
	if err != nil {
		return nil, err
	}
	data, err := readOr(p.Tree, ask.Root, hist)
	if err != nil {
		return nil, err
	}
	now := lifecycle.ReadFile(data)
	this := lifecycle.Release{Name: "v" + ask.Release.Version}
	for _, e := range now.Entries {
		this.Entries = append(this.Entries, e.Digest)
	}
	rels := slices.DeleteFunc(tagged, func(r lifecycle.Release) bool { return r.Name == this.Name })
	rels = append(rels, this)
	slices.SortStableFunc(rels, func(a, b lifecycle.Release) int {
		return model.CompareVersions(strings.TrimPrefix(a.Name, "v"), strings.TrimPrefix(b.Name, "v"))
	})
	out := map[model.RuleID][]string{}
	for _, r := range book.Rules {
		if r.Status != model.Trial {
			continue
		}
		var names []string
		for _, n := range lifecycle.TrialShipped(now, r, rels) {
			names = append(names, strings.TrimPrefix(n, "v"))
		}
		if len(names) > 0 {
			out[r.ID] = names
		}
	}
	return out, nil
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
