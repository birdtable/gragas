package coreapi

// What a release's bundle reads besides the book (docs/spec.md 16.9): the
// preset file each plugin writes, which the bundle lists as its presets and
// the release's assets, and the releases that shipped each rule on trial.

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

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
