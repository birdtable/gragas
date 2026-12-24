package coreapi

import (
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

// releasedPlugin is one tool plugin a release ships: the row a project's lock
// holds of it, and the bundle the row's digest was summed over, from one read.
type releasedPlugin struct {
	row    model.LockPlugin
	bundle model.PluginBundle
}

// releasedPlugins is every tool plugin the release got ships, in the order of
// their names, each read from the release as it was held to its fingerprint and
// judged as a plugin opened here is. A harness plugin is no row of it. A bundle
// that is refused, and a name two folders share, refuse the release. No module
// is opened.
func releasedPlugins(tree port.Tree, got release.Fetched) ([]releasedPlugin, error) {
	folders := map[string][]string{}
	for _, e := range got.List.Files {
		if steps := strings.Split(e.Path, "/"); len(steps) > 3 && steps[0] == folderPlugins {
			at := path.Join(steps[:3]...)
			folders[at] = append(folders[at], e.Path)
		}
	}
	var out []releasedPlugin
	for _, at := range canon.SortedKeys(folders) {
		one, tool, err := releasedBundle(tree, got, at, folders[at])
		if err != nil {
			return nil, err
		}
		if !tool {
			continue
		}
		if slices.ContainsFunc(out, func(p releasedPlugin) bool { return p.row.Name == one.row.Name }) {
			return nil, pluginBad(at, "another folder of the release ships a plugin of the name "+plugin.Shown(one.row.Name))
		}
		out = append(out, one)
	}
	slices.SortFunc(out, func(a, b releasedPlugin) int { return strings.Compare(a.row.Name, b.row.Name) })
	return out, nil
}

// releasedBundle is the plugin in the folder at, whose files the release lists
// at paths, and whether it is a tool's.
func releasedBundle(tree port.Tree, got release.Fetched, at string, paths []string) (releasedPlugin, bool, error) {
	m, err := releasedTool(tree, got, path.Base(path.Dir(at)), path.Base(at))
	if err != nil || m == nil {
		return releasedPlugin{}, false, err
	}
	b, err := bundleAt(tree, got, at, paths)
	if err != nil {
		return releasedPlugin{}, false, err
	}
	if _, err := pluginbundle.JudgeManifest(model.PluginRef{Name: m.Name, Version: m.Version}, b); err != nil {
		return releasedPlugin{}, false, pluginBad(at, err.Error())
	}
	return releasedPlugin{row: model.LockPlugin{Name: m.Name, Version: m.Version, Digest: string(b.Read)}, bundle: b}, true, nil
}

// bundleAt is the bundle of the folder at, whose files the release lists at
// paths: each held to the digest the release lists for it, and the bundle's own
// digest summed over those very bytes. Nothing of it is judged.
func bundleAt(tree port.Tree, got release.Fetched, at string, paths []string) (model.PluginBundle, error) {
	files := make([]model.File, 0, len(paths))
	for _, p := range paths {
		data, err := listedFile(tree, got, p, "the plugin at "+at+" cannot be read")
		if err != nil {
			return model.PluginBundle{}, err
		}
		files = append(files, model.File{Path: strings.TrimPrefix(p, at+"/"), Data: data})
	}
	return pluginbundle.BundleOf(files), nil
}

// pluginBad is the refusal of the plugin a release ships at at.
func pluginBad(at, why string) error {
	return &release.Refused{Cause: release.PluginBad, Msg: "the plugin the release ships at " + at + " is refused: " + why}
}

// lockedPlugins are the rows of a lock on the release that ships shipped: one
// for each of them, and those of the lock before, was, whose plugin wrote a
// file the lock still lists, which are a harness's.
func lockedPlugins(shipped []releasedPlugin, was model.LockRecord) []model.LockPlugin {
	out := make([]model.LockPlugin, 0, len(shipped)+len(was.Plugins))
	for _, p := range shipped {
		out = append(out, p.row)
	}
	for _, row := range was.Plugins {
		wrote := slices.ContainsFunc(was.Written, func(w model.WrittenFile) bool { return w.Plugin == row.Name })
		if wrote && !slices.ContainsFunc(shipped, func(p releasedPlugin) bool { return p.row.Name == row.Name }) {
			out = append(out, row)
		}
	}
	slices.SortFunc(out, func(a, b model.LockPlugin) int { return strings.Compare(a.Name, b.Name) })
	return out
}
