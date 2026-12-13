package coreapi

// What a release's bundle reads besides the book (docs/spec.md 16.9): the
// preset file each plugin writes, which the bundle lists as its presets and
// the release folder holds, and the releases that shipped each rule on trial.

import (
	"context"
	"path"
	"slices"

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
// in release order and without a "v": the versions the last release's bundle
// lists for it (ask.Shipped), then this release when the rule is on trial in
// it. A rule not on trial now is not listed: its trial is over.
func trialShipped(ask BundleAsk, book model.Book) map[model.RuleID][]string {
	out := map[model.RuleID][]string{}
	for _, r := range book.Rules {
		if r.Status != model.Trial {
			continue
		}
		names := slices.Clone(ask.Shipped[r.ID])
		if !slices.Contains(names, ask.Release.Version) {
			names = append(names, ask.Release.Version)
		}
		out[r.ID] = names
	}
	return out
}
