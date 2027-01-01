package coreapi

// The preset files and plugins a release folder holds (docs/spec.md S11).

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// inputsApart refuses a plugin of served that names an input which is one file
// with another of its preset files or inputs (plugins.InputClash): the folder
// holds both, and a disk that folds case would keep one.
func inputsApart(served map[string]port.Plugin) error {
	for _, tool := range slices.Sorted(maps.Keys(served)) {
		if in, other, ok := plugins.InputClash(served[tool].Manifest()); ok {
			return &release.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s names the input %s and the file %s, which are one name on a disk that folds case, or one is a folder of the other", tool, plugin.Shown(in), plugin.Shown(other)),
				Hint: "install a release of the plugin whose manifest names each preset file and input apart", Advice: true,
			}
		}
	}
	return nil
}

// presetFolder is the preset files of the plugins that write one and each input
// their manifests name, as the rulebook holds it, at presets/<tool>/, and the
// plugins the release ships: each tool's (toolFolder) and each harness's the
// lock names (harnessFolder). A plugin that writes no preset for a tool whose
// config gragas has no reader of is refused (unreadPlugins), and so is a rulebook
// that lacks a named input (presetInputs).
func presetFolder(ctx context.Context, p port.Ports, root model.Root, book model.Book, chain model.Chain, listed []model.Checker) (presets, plugins []model.File, err error) {
	served, refs, bare, err := presetChoice(ctx, p, root, book.Identity.Tested)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			presets, plugins, err = nil, nil, cerr
		}
	}()
	if err := unreadPlugins(LoadReaders(p.Assets), bare); err != nil {
		return nil, nil, err
	}
	if err := inputsApart(served); err != nil {
		return nil, nil, err
	}
	gen, err := generatePresets(ctx, p, root, book, chain, toldOwn(served, book, listed))
	if err != nil {
		return nil, nil, err
	}
	for _, f := range gen.Files {
		presets = append(presets, model.File{Path: path.Join(presetsDir, f.Tool, f.File.Path), Data: f.File.Data})
	}
	// an importer's preset is built from the same inputs, so the release carries
	// them, for a tool with no entry to ship too
	for _, tool := range slices.Sorted(maps.Keys(served)) {
		inputs, err := presetInputs(p, root, tool, served[tool].Manifest().Build.Inputs)
		if err != nil {
			return nil, nil, err
		}
		for _, in := range inputs {
			presets = append(presets, model.File{Path: path.Join(presetsDir, tool, in.Path), Data: []byte(*in.Data.Text)})
		}
	}
	if plugins, err = toolFolder(ctx, p, root, refs); err != nil {
		return nil, nil, err
	}
	harnesses, err := harnessFolder(ctx, p, root, slices.Concat(slices.Collect(maps.Values(refs)), slices.Collect(maps.Values(bare))))
	if err != nil {
		return nil, nil, err
	}
	return presets, append(plugins, harnesses...), nil
}
