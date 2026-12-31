package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// pluginSteps is how the plugins a release of book would ship, and the inputs
// their presets are built from, differ from those in the folder of the last
// release.
func pluginSteps(ctx context.Context, p port.Ports, ask ReleaseAsk, book model.Book) (steps []release.PluginStep, err error) {
	before, err := previousPluginFiles(p, ask.Previous)
	if err != nil {
		return nil, err
	}
	served, refs, bare, err := presetChoice(ctx, p, ask.Root, book.Identity.Tested)
	if err != nil {
		return nil, err
	}
	defer func() {
		if cerr := closePresetPlugins(served); cerr != nil && err == nil {
			steps, err = nil, cerr
		}
	}()
	now, err := toolFolder(ctx, p, ask.Root, refs)
	if err != nil {
		return nil, err
	}
	harnesses, err := harnessFolder(ctx, p, ask.Root, slices.Concat(slices.Collect(maps.Values(refs)), slices.Collect(maps.Values(bare))))
	if err != nil {
		return nil, err
	}
	inputs, err := inputSteps(p, ask, served)
	if err != nil {
		return nil, err
	}
	return append(release.PluginSteps(before, append(now, harnesses...)), inputs...), nil
}

// inputSteps is how the inputs of the plugins served, as the rulebook holds
// them, differ from those in the folder of the last release. That folder holds
// a tool's preset files and its inputs together: a file there that the manifest
// names as an input, or that no pattern of its preset files matches, is an input. A tool that is served no
// longer is a step of its plugin.
func inputSteps(p port.Ports, ask ReleaseAsk, served map[string]port.Plugin) ([]release.PluginStep, error) {
	root, name, err := openTyped(p.Tree, "previous release", ask.Previous)
	if err != nil {
		return nil, err
	}
	old := p
	old.Tree = typedTree{Tree: p.Tree, dir: name}
	var before, now []model.File
	for _, tool := range slices.Sorted(maps.Keys(served)) {
		build := served[tool].Manifest().Build
		inputs, err := presetInputs(p, ask.Root, tool, build.Inputs)
		if err != nil {
			return nil, err
		}
		for _, in := range inputs {
			now = append(now, model.File{Path: path.Join(presetsDir, tool, in.Path), Data: []byte(*in.Data.Text)})
		}
		var presets []pathglob.Glob
		for _, n := range build.Names {
			g, err := pathglob.Parse(n)
			if err != nil {
				return nil, fmt.Errorf("the plugin of %s names a preset file that is no pattern: %w", tool, err)
			}
			presets = append(presets, g)
		}
		at := path.Join(presetsDir, tool)
		held, err := filesBelow(old, root, at, at)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read the previous release's preset inputs: %w", err)
		}
		for _, f := range held {
			rel := strings.TrimPrefix(f.Path, at+"/")
			if oldInput(rel, build.Inputs, presets) {
				before = append(before, f)
			}
		}
	}
	return release.InputSteps(before, now), nil
}

// oldInput says whether rel, a tool's file in the folder of the last release, is
// an input: one the manifest names is, whatever pattern of a preset file matches
// it.
func oldInput(rel string, inputs []string, presets []pathglob.Glob) bool {
	return slices.Contains(inputs, rel) || !slices.ContainsFunc(presets, func(g pathglob.Glob) bool { return g.Match(rel) })
}

// previousPluginFiles are the plugin files of the release folder at dir, none where
// it ships none.
func previousPluginFiles(p port.Ports, dir string) ([]model.File, error) {
	root, name, err := openTyped(p.Tree, "previous release", dir)
	if err != nil {
		return nil, err
	}
	p.Tree = typedTree{Tree: p.Tree, dir: name}
	files, err := filesBelow(p, root, folderPlugins, folderPlugins)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the previous release's plugins: %w", err)
	}
	// the two folder names go into the plan and the note as they are
	for _, f := range files {
		at := strings.Split(f.Path, "/")
		if len(at) == 4 && (!pluginbundle.NameFormed(at[1]) || !pluginbundle.VersionFormed(at[2])) {
			return nil, fmt.Errorf("read the previous release's plugins: %s is no plugin's name and version", plugin.Shown(at[1]+"/"+at[2]))
		}
	}
	return files, nil
}

// guideSteps is how the guides of the rulebook at ask.Root, in the folder dir,
// differ from those in the folder of the last release.
func guideSteps(p port.Ports, ask ReleaseAsk, dir string, s, last model.Structure) ([]release.PluginStep, error) {
	paths, err := guidesOf(p.Tree, ask.Root, dir, s)
	if err != nil {
		return nil, err
	}
	root, name, err := openTyped(p.Tree, "previous release", ask.Previous)
	if err != nil {
		return nil, err
	}
	old := typedTree{Tree: p.Tree, dir: name}
	var before, now []model.File
	// a part of either release can hold a guide that the other has not
	for _, l := range slices.Concat(s.Layers, last.Layers) {
		for _, part := range l.Parts {
			rel := path.Join(l.Slug, part.Slug, format.GuideFile)
			if slices.ContainsFunc(before, func(f model.File) bool { return f.Path == rel }) || slices.ContainsFunc(now, func(f model.File) bool { return f.Path == rel }) {
				continue
			}
			switch data, err := old.Read(root, rel); {
			case err == nil:
				before = append(before, model.File{Path: rel, Data: data})
			case !errors.Is(err, fs.ErrNotExist):
				return nil, fmt.Errorf("read the previous release's guide %s: %w", rel, err)
			}
			if !slices.Contains(slices.Collect(maps.Values(paths)), rel) {
				continue
			}
			data, err := p.Tree.Read(ask.Root, path.Join(dir, rel))
			if err != nil {
				return nil, fmt.Errorf("read the guide %s: %w", rel, err)
			}
			now = append(now, model.File{Path: rel, Data: data})
		}
	}
	return release.GuideSteps(before, now), nil
}

// ruleMapSteps is how the rule maps a release of book would write, toward the
// rulebooks of toward, differ from those in the folder of the last release.
func ruleMapSteps(p port.Ports, ask ReleaseAsk, book model.Book, toward []release.Toward) ([]release.PluginStep, error) {
	root, name, err := openTyped(p.Tree, "previous release", ask.Previous)
	if err != nil {
		return nil, err
	}
	p.Tree = typedTree{Tree: p.Tree, dir: name}
	before, err := filesBelow(p, root, release.RuleMapDir, release.RuleMapDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read the previous release's rule maps: %w", err)
	}
	steps, err := release.RuleMapSteps(before, book, toward)
	if err != nil {
		return nil, fmt.Errorf("compare the rule maps with the previous release's: %w", err)
	}
	return steps, nil
}

// shippedSteps is what differs of the plugins, their inputs, the checker code,
// the guides and the rule maps draft ships from those of the release d is derived
// from, and of the parent it is released over, none for a first release.
func shippedSteps(ctx context.Context, p port.Ports, ask ReleaseAsk, dir string, draft model.Bundle, d release.Derivation) ([]release.PluginStep, error) {
	prev := d.Previous
	if prev == nil {
		return nil, nil
	}
	plugins, err := pluginSteps(ctx, p, ask, draft.Book)
	if err != nil {
		return nil, err
	}
	guides, err := guideSteps(p, ask, dir, draft.Book.Structure, prev.Book.Structure)
	if err != nil {
		return nil, err
	}
	ruleMaps, err := ruleMapSteps(p, ask, draft.Book, d.Toward)
	if err != nil {
		return nil, err
	}
	parent := release.ParentSteps(prev.Book.Identity, draft.Book.Identity)
	return slices.Concat(parent, plugins, release.CodeSteps(prev.Code, draft.Code), guides, ruleMaps), nil
}

// sameRelease is whether draft, with the steps of what it ships, differs from
// prev in nothing a release counts.
func sameRelease(prev *model.Bundle, draft model.Bundle, d release.Derivation) bool {
	return prev != nil && len(d.Plugins) == 0 && release.Diff(*prev, draft, d.Compare).Empty()
}

// stepsSaid is the line of each step, as a surface says it.
func stepsSaid(steps []release.PluginStep) []project.Said {
	var out []project.Said
	for _, s := range steps {
		out = append(out, func(say func(string) string) string { return say(s.Line) })
	}
	return out
}
