package coreapi

// Which tools are read by their plugin, beside those a readers row names.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// readByPlugin is whether m says what its tool is read from: a config block,
// or a file the tool is run with and entries that read it. A plugin that
// places a file and serves no entries leaves its tool to its readers row.
func readByPlugin(m plugin.Tool) bool {
	placed := m.Setting != nil && m.Setting.Argv != nil && m.Setting.Argv.File != ""
	return m.Config != nil || placed && slices.Contains(m.Provides, plugin.OpEntries)
}

// sources are rows with each plugin's tool added, and the tools both name:
// neither is taken for one of them. A row that reads the project and a manifest
// that agrees with it are not two: the row stands.
func (p pluginTools) sources(rows []audit.Source) (out []audit.Source, both []string) {
	out = slices.Clone(rows)
	tools := make([]string, 0, len(p.manifests))
	for tool := range p.manifests {
		tools = append(tools, tool)
	}
	slices.Sort(tools)
	for _, tool := range tools {
		if i := slices.IndexFunc(rows, func(s audit.Source) bool { return s.Tool == tool }); i >= 0 {
			if !agrees(rows[i], p.manifests[tool].Config) {
				both = append(both, tool)
				out = slices.DeleteFunc(out, func(s audit.Source) bool { return s.Tool == tool })
			}
			delete(p.manifests, tool)
			continue
		}
		s := audit.Source{Tool: tool, Kind: audit.KindEntries}
		if c := p.manifests[tool].Config; c != nil {
			s.Files, s.Beside = c.Files, c.Beside
			// a finding's fix then names a rule file, not a key of the config
			if c.RuleFiles != nil {
				files := ruleFilesModel(*c.RuleFiles)
				s.RuleFiles = &files
			}
		}
		out = append(out, s)
	}
	return out, both
}

// givingWay is rows without the yaml-keys row of each tool whose plugin the
// pinned release holds and names its config, and without the no-config row of
// each tool of held, the plugins that read their tool (readByPlugin), if only
// from the file they place. The plugin alone then judges the tool, and where it
// cannot be asked nothing does, so the run is not ready. What is installed
// changes nothing here. A held plugin whose manifest cannot be read takes its
// tool's row too, as the row may be the weaker of the two.
func givingWay(rows []audit.Source, held map[string]plugin.Tool, refused []refusedManifest) []audit.Source {
	return slices.DeleteFunc(slices.Clone(rows), func(s audit.Source) bool {
		m, reads := held[s.Tool]
		if s.Kind == audit.KindYAMLKeys {
			reads = m.Config != nil
		}
		return givesWayKind(s.Kind) && (reads || slices.ContainsFunc(refused, func(r refusedManifest) bool { return r.tool == s.Tool }))
	})
}

// givesWayKind is whether a row of kind is one that can give way.
func givesWayKind(kind string) bool { return kind == audit.KindYAMLKeys || kind == audit.KindNoConfig }

// agrees is whether a manifest's config says what a row that reads the project
// says: that other files of the project are read, and the same config names.
// Without the member a read step of the plugin is refused, so the row alone
// cannot stand for it.
func agrees(row audit.Source, c *plugin.ToolConfig) bool {
	return row.Project && c != nil && c.Project != nil && *c.Project && slices.Equal(row.Files, c.Files)
}
