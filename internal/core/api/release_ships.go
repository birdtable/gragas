package coreapi

// The plugins a release folder ships, each its manifest and module at
// plugins/<name>/<version>/ (docs/spec.md S11).

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// toolFolder is the plugin of each tool of refs as the lock of root holds it. A
// plugin of another name than its tool is refused, since a project finds a
// plugin by the name of its folder, and so is one whose files are not the lock's
// digest: the folder holds only what the lock names.
func toolFolder(ctx context.Context, p port.Ports, root model.Root, refs map[string]model.PluginRef) ([]model.File, error) {
	var out []model.File
	for _, tool := range slices.Sorted(maps.Keys(refs)) {
		ref := refs[tool]
		if ref.Name != tool {
			return nil, &release.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s has the name %s, and a release ships a plugin in the folder of its name, %s", tool, plugin.Shown(ref.Name), path.Join(folderPlugins, tool)),
				Hint: "install a plugin whose manifest gives its name and its tool as one word", Advice: true,
			}
		}
		pb, err := p.Bundles.Read(ctx, string(root), ref)
		if err != nil {
			return nil, fmt.Errorf("read the plugin of %s: %w", tool, err)
		}
		if pb.Read != pb.Locked {
			return nil, &release.Refusal{
				Msg:  fmt.Sprintf("the plugin of %s reads as %s, not the %s the lock holds", tool, pb.Read, pb.Locked),
				Hint: "install the plugin again, so its files are the ones the lock names", Advice: true,
			}
		}
		out = append(out, shippedOf(ref, pb)...)
	}
	return out, nil
}

// shippedOf is what a release ships of b, the bundle of ref: its manifest and
// its module, and no other file.
func shippedOf(ref model.PluginRef, b model.PluginBundle) []model.File {
	at := path.Join(folderPlugins, ref.Name, ref.Version)
	return []model.File{{Path: path.Join(at, pluginbundle.ManifestFile), Data: b.Manifest}, {Path: path.Join(at, pluginbundle.ModuleFile), Data: b.Module}}
}

// harnessFolder is each harness's plugin the lock of root names, which is chosen
// for no tool and so is in none of tools, the plugins that were. A plugin that is
// not in tools and cannot be read or judged is refused: it cannot be told from a
// harness's, which would be left out without a word. No module is opened.
func harnessFolder(ctx context.Context, p port.Ports, root model.Root, tools []model.PluginRef) ([]model.File, error) {
	if p.Plugins == nil {
		return nil, nil
	}
	refs, err := p.Plugins.List(ctx, string(root))
	if err != nil {
		return nil, fmt.Errorf("the plugins installed under %s could not be listed: %w", root, err)
	}
	var out []model.File
	for _, ref := range refs {
		if slices.Contains(tools, ref) {
			continue
		}
		b, err := p.Bundles.Read(ctx, string(root), ref)
		var m plugin.Manifest
		if err == nil {
			m, err = pluginbundle.Installable(ref, b)
		}
		if err != nil {
			return nil, fmt.Errorf("the plugin %s %s cannot be told from a harness's, which the release ships: %w", plugin.Shown(ref.Name), plugin.Shown(ref.Version), err)
		}
		if m.Harness == nil {
			// a version of a tool's plugin that no tool is served by
			continue
		}
		if err := harnessShips(ctx, p.Trust, refs, ref, b); err != nil {
			return nil, err
		}
		out = append(out, shippedOf(ref, b)...)
	}
	return out, nil
}

// harnessShips refuses the harness's plugin ref, whose bundle is b, where a
// project could not hold it as the lock does: a second plugin of its name in
// refs, for a project finds a plugin by its name; a file beside the manifest and
// the module, which the release leaves out, so the project's row would hold
// another digest than the one approved; and a digest nobody approved on this
// machine, which nothing else asks of a plugin no tool opens.
func harnessShips(ctx context.Context, trust port.Trust, refs []model.PluginRef, ref model.PluginRef, b model.PluginBundle) error {
	who := plugin.Shown(ref.Name) + " " + plugin.Shown(ref.Version)
	if versions := versionsOf(refs, ref.Name); len(versions) > 1 {
		return &release.Refusal{
			Msg:  fmt.Sprintf("the lock names %d plugins of the name %s, and a release ships a harness's plugin as the only one of its name", len(versions), plugin.Shown(ref.Name)),
			Hint: "keep one plugin of that name in the rulebook", Advice: true,
		}
	}
	if len(b.Other) > 0 {
		return &release.Refusal{
			Msg:  fmt.Sprintf("the harness plugin %s holds %s, and a release ships a plugin's manifest and module alone, so its approval would not hold for what ships", who, plugin.Shown(b.Other[0].Path)),
			Hint: "install a harness plugin that is its manifest and its module and no other file", Advice: true,
		}
	}
	yes, err := trust.Approved(ctx, b.Locked)
	if err != nil {
		return fmt.Errorf("the approval of the plugin %s could not be read: %w", who, err)
	}
	if !yes {
		return &UnapprovedPlugin{Ref: ref, Err: fmt.Errorf("%w: %s", port.ErrNotApproved, b.Locked)}
	}
	return nil
}

// harnessesTold says each harness's plugin among files, a release's, and that it
// does nothing in a project that did not ask for it. harnessFolder refused each
// that cannot be judged, so one that is not a harness's here is a tool's.
func harnessesTold(files []model.File) []string {
	folders := map[string][]model.File{}
	for _, f := range files {
		if at, ok := pluginFolder(f.Path); ok {
			folders[at] = append(folders[at], model.File{Path: strings.TrimPrefix(f.Path, at+"/"), Data: f.Data})
		}
	}
	var out []string
	for _, at := range canon.SortedKeys(folders) {
		ref := model.PluginRef{Name: path.Base(path.Dir(at)), Version: path.Base(at)}
		if m, err := pluginbundle.Installable(ref, pluginbundle.BundleOf(folders[at])); err == nil && m.Harness != nil {
			out = append(out, fmt.Sprintf("the release ships the harness plugin %s %s, which is off in a project until the project opts in", ref.Name, ref.Version))
		}
	}
	return out
}
