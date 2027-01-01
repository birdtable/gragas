package coreapi

// Which tools are read by their plugin, beside those a readers row names.

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// readByPlugin is whether m says what its tool is read from: a config block,
// or a file the tool is run with and entries that read it. A plugin that
// places a file and serves no entries leaves its tool to its readers row.
func readByPlugin(m plugin.Tool) bool {
	placed := m.Setting != nil && m.Setting.Argv != nil && m.Setting.Argv.File != ""
	return m.Config != nil || placed && slices.Contains(m.Provides, plugin.OpEntries)
}

// sources are rows with each plugin's tool added, and the tools both name:
// neither is taken for one of them. An entries row gives way to a plugin that
// names the row's config (givesWayTo): the plugin's source takes its place. A
// row that reads the project and a manifest that agrees with it are not two:
// the row stands.
func (p pluginTools) sources(rows []audit.Source) (out []audit.Source, both []string) {
	out = slices.Clone(rows)
	tools := make([]string, 0, len(p.manifests))
	for tool := range p.manifests {
		tools = append(tools, tool)
	}
	slices.Sort(tools)
	for _, tool := range tools {
		ofTool := func(s audit.Source) bool { return s.Tool == tool }
		if i := slices.IndexFunc(rows, ofTool); i >= 0 {
			if !givesWayTo(rows[i], p.manifests[tool]) {
				if !agrees(rows[i], p.manifests[tool].Config) {
					both = append(both, tool)
					out = slices.DeleteFunc(out, ofTool)
				}
				delete(p.manifests, tool)
				continue
			}
			out = slices.DeleteFunc(out, ofTool)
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

// givesWayTo is whether row gives way to the plugin of its tool: an entries
// row, which only has that plugin asked, to a manifest that names the row's
// config names in the row's order, whether or not its plugin reads the project
// too. A row that reads the project has to agree with its manifest (agrees).
func givesWayTo(row audit.Source, m plugin.Tool) bool {
	return row.Kind == audit.KindEntries && !row.Project && m.Config != nil && slices.Equal(row.Files, m.Config.Files)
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

// add is rows with the tools check reads by their plugin added to p, a source
// for each tool already said, and the lines that say them. A plugin that does
// not open ends no check: each bound tool no row reads is said with why. A row
// that gives way to a plugin of from (givingWay) is none of configs.
func (p *pluginTools) add(ctx context.Context, tree port.Tree, a AuditPlugins, from *pinnedRelease, bs []audit.Binding, rows []audit.Source) (configs, said []audit.Source, lines []model.NotChecked) {
	held, refused := releasedManifests(tree, from)
	rows = givingWay(rows, held, refused)
	fill, lines := p.placeFillOf(ctx, a, from)
	opened, err := p.pluginManifests(ctx, tree, a, from, bs, fill)
	if err != nil {
		failed := eachFailure(err)
		p.broken = brokenBy(failed)
		// read only where a tool's plugin is asked after
		p.unopened = sync.OnceValues(func() (map[string]bool, bool) { return p.installedTools(ctx, a.Root) })
		why := strings.Join(p.whyEach(failed), "; ")
		for _, b := range bs {
			ofTool := func(s audit.Source) bool { return s.Tool == b.Tool }
			if !slices.ContainsFunc(rows, ofTool) && !slices.ContainsFunc(said, ofTool) {
				said = append(said, audit.Source{Tool: b.Tool})
				lines = append(lines, model.NotChecked{Tool: b.Tool, Bindings: countOf(bs, b.Tool), Msg: b.Tool + ": its rules were not checked: " + why})
			}
		}
		naming := func() []model.NotChecked { return p.namingUnopened(ctx, a.Root, bs, failed) }
		if len(said) == 0 {
			lines = append(lines, naming()...)
		} else {
			p.naming = naming
		}
		p.shut = lines
		return rows, said, lines
	}
	p.manifests, p.bound, p.inCI, p.presets, p.unlisted = opened.manifests, opened.bound, opened.inCI, opened.presets, opened.unlisted
	p.apart = opened.apart
	if fill != nil {
		p.waits, p.onlyHeld, p.bare = fill.waits, fill.onlyHeld, fill.bare
		p.changed = fill.changed
		for _, row := range fill.rows {
			row.Msg = p.show(row.Msg)
			lines = append(lines, row)
		}
	}
	// read before a is told of them: no placed file is a release preset's
	preset := a
	preset.released = true
	p.releaseEntries = preset.entries(p.book.Identity.Tested, rows)
	a.placed = p.placed
	p.entries = a.entries(p.book.Identity.Tested, rows)
	configs, both := p.sources(rows)
	compared := len(lines)
	for _, tool := range both {
		said = append(said, audit.Source{Tool: tool})
		lines = append(lines, model.NotChecked{Tool: tool, Bindings: countOf(bs, tool), Msg: tool + " has a row in the readers table and a plugin that says where its config is, so its rules were not checked: one of the two has to go"})
	}
	p.shut = lines[compared:]
	return configs, said, lines
}
