package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// toolUnused says the book gives tool parts and parts holds none of them, so a
// project of parts has no use for its file and no line that wires it.
func toolUnused(toolParts map[string][]string, tool string, parts []string) bool {
	of := toolParts[tool]
	return len(of) > 0 && !slices.ContainsFunc(of, func(p string) bool { return slices.Contains(parts, p) })
}

// releasedTool is the manifest of the tool plugin the release ships at
// plugins/<tool>/<version>/, nil for a harness plugin. One that is not of that
// tool and version, that names another module than the one beside it, or that
// the engine's judge refuses, refuses the release.
func releasedTool(tree port.Tree, got release.Fetched, tool, version string) (*plugin.Tool, error) {
	at := path.Join(folderPlugins, tool, version)
	data, err := listedFile(tree, got, path.Join(at, pluginbundle.ManifestFile), "what it places cannot be read")
	if err != nil {
		return nil, err
	}
	bad := func(why string) error {
		return &release.Refused{Cause: release.PluginBad, Msg: "the plugin the release ships at " + at + " is refused: " + why}
	}
	m, err := pluginbundle.ReadManifest(tool+" "+version, data)
	if err != nil {
		return nil, bad(err.Error())
	}
	if m.Tool == nil {
		return nil, nil
	}
	if m.Tool.Tool != tool || m.Tool.Version != version {
		return nil, bad("its manifest is of " + plugin.Shown(m.Tool.Tool) + " " + plugin.Shown(m.Tool.Version))
	}
	if m.Tool.Wasm != digest.Prefix+listedDigest(got, path.Join(at, pluginbundle.ModuleFile)) {
		return nil, bad("its manifest names another module than the one beside it")
	}
	if err := plugins.Judge(*m.Tool); err != nil {
		return nil, bad(err.Error())
	}
	return m.Tool, nil
}

// twoVersions refuses a release that ships two versions of one tool's plugin.
func twoVersions(tool, one, other string) error {
	return &release.Refused{Cause: release.PluginBad, Msg: "the release ships two versions of the plugin of " + tool + ", " + one + " and " + other + ", and a project takes one"}
}

// releasedTools is the manifest of each tool plugin the release ships, by
// tool, each held as releasedTool holds it. A release that ships two versions
// of one tool's plugin is refused: the lines of one could be printed and the
// other held.
func releasedTools(tree port.Tree, got release.Fetched) (map[string]plugin.Tool, error) {
	all, err := releasedManifests(tree, got)
	if err != nil {
		return nil, err
	}
	out := map[string]plugin.Tool{}
	for _, m := range all {
		if had, two := out[m.Tool]; two {
			return nil, twoVersions(m.Tool, had.Version, m.Version)
		}
		out[m.Tool] = m
	}
	return out, nil
}

// releasedManifests is each tool's manifest the release ships, every version of it.
func releasedManifests(tree port.Tree, got release.Fetched) ([]plugin.Tool, error) {
	var out []plugin.Tool
	for _, e := range got.List.Files {
		steps := strings.Split(e.Path, "/")
		if len(steps) != 4 || steps[0] != folderPlugins || steps[3] != pluginbundle.ManifestFile {
			continue
		}
		m, err := releasedTool(tree, got, steps[1], steps[2])
		if err != nil {
			return nil, err
		}
		if m == nil {
			continue
		}
		out = append(out, *m)
	}
	return out, nil
}
