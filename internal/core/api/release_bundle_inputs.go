package coreapi

// What a release's bundle reads besides the book (docs/spec.md 16.9): the
// preset file each plugin writes, which the bundle lists as its presets and
// the release folder holds, and the releases that shipped each rule on trial.

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bundlePresets is the preset file of each tool a plugin writes one for, by
// the plugin presetPlugins chooses, in the order of the tool, then as its
// manifest declares the files: each one's path below the rulebook's folder, the digest of its bytes, and how many
// entries the tool's plugin was given (link.Shippable). A tool no plugin
// serves has no preset here, as it has no adapter. A plugin that fails to
// open, write or close ends the run (fail closed).
func bundlePresets(ctx context.Context, p port.Ports, ask BundleAsk, book model.Book, chain model.Chain) (out []model.BundlePreset, err error) {
	root := ask.Root
	served, err := presetPlugins(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			out, err = nil, cerr
		}
	}()
	gen, err := generatePresets(ctx, p, root, book, chain, served)
	if err != nil {
		return nil, err
	}
	if ask.notes != nil {
		for _, note := range gen.Said {
			*ask.notes = append(*ask.notes, note)
		}
	}
	by, _ := shippableBy(book, chain, served)
	// a tool's files are listed as its manifest declares them
	declared := func(f link.PresetFile) int {
		return slices.Index(plugins.PresetPaths(served[f.Tool].Manifest()), f.File.Path)
	}
	slices.SortStableFunc(gen.Files, func(a, b link.PresetFile) int {
		if c := strings.Compare(a.Tool, b.Tool); c != 0 {
			return c
		}
		return declared(a) - declared(b)
	})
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
// in release order and without a "v": the versions the last release's bundle
// lists for it (ask.Shipped, shippedUnder), then this release when the history in the tree
// at hist holds an entry that left the rule on trial (release.TrialShipped).
// The history is read from the tree, never from git. A rule not on trial now
// is not listed: its trial is over; nor is one shipped on trial by none.
func trialShipped(p port.Ports, ask BundleAsk, book model.Book, hist string) (map[model.RuleID][]string, error) {
	data, err := readOr(p.Tree, ask.Root, hist)
	if err != nil {
		return nil, err
	}
	now := release.ReadFile(data)
	this := release.Release{Name: ask.Release.Version}
	for _, e := range now.Entries {
		this.Entries = append(this.Entries, e.Digest)
	}
	out := map[model.RuleID][]string{}
	for _, r := range book.Rules {
		if r.Status != model.Trial {
			continue
		}
		names := shippedUnder(ask.Shipped, r)
		if len(release.TrialShipped(now, r, []release.Release{this})) > 0 && !slices.Contains(names, this.Name) {
			names = append(names, this.Name)
		}
		if len(names) > 0 {
			out[r.ID] = names
		}
	}
	return out, nil
}

// shippedUnder is the versions shipped lists for r, in release order and each
// once: those of its id and of each id it was renumbered from, as the gate
// counts them.
func shippedUnder(shipped map[model.RuleID][]string, r model.Rule) []string {
	out := slices.Clone(shipped[r.ID])
	for _, a := range r.Aliases {
		out = append(out, shipped[a]...)
	}
	slices.SortFunc(out, model.CompareVersions)
	return slices.Compact(out)
}
