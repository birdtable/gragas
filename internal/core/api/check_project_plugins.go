package coreapi

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// pluginTools are the tools check reads by their approved plugin and by no
// readers row: those whose manifest names a config or a file the tool is run
// with. The zero value holds none.
type pluginTools struct {
	// broken is that an installed plugin failed for another cause than that it
	// is not installed
	broken bool
	book   model.Book
	// bundles read the manifest of a plugin that did not open, for its tool
	bundles   port.Bundles
	manifests map[string]plugin.Tool
	// bound are the manifests of every bound tool with an approved plugin,
	// read by it or not.
	bound map[string]plugin.Tool
	// inCI are bound, and the manifests of the approved plugins of no bound
	// tool whose run line holds {table}: the line may be left in CI.
	inCI map[string]plugin.Tool
	// presets are the release's own preset files, by tool and placed name.
	presets map[string]map[string][]byte
	// unlisted is why a preset file was not read, by tool and name.
	unlisted map[string]map[string]string
	entries  audit.Entries
	exempt   func(rule string) (string, bool)
	show     func(string) string
	// pinned is what the project's pin names, and waits the bindings left
	// out for a place it does not.
	pinned map[string]any
	waits  map[waitingBinding]bool
}

// pluginManifests are the manifests of the approved plugins of the tools bs
// bind that say what the tool is read from. from is the pinned release, nil
// for a book read from source files, which holds no preset.
func (p pluginTools) pluginManifests(ctx context.Context, tree port.Tree, a AuditPlugins, from *pinnedRelease, bs []audit.Binding, fill *placeFill) (pluginTools, error) {
	manifests, presets := map[string]plugin.Tool{}, map[string]map[string][]byte{}
	unlisted := map[string]map[string]string{}
	bound, inCI := map[string]plugin.Tool{}, map[string]plugin.Tool{}
	out := pluginTools{manifests: manifests, bound: bound, inCI: inCI, presets: presets, unlisted: unlisted}
	if a.Root == "" {
		return out, nil
	}
	chosen, err := chosenPlugins(ctx, a.Plugins, a.Root, p.book.Identity.Tested)
	if err != nil {
		return out, err
	}
	for tool, pl := range chosen {
		m := pl.Manifest()
		binds := slices.ContainsFunc(bs, func(b audit.Binding) bool { return b.Tool == tool })
		if binds || takesTable(m) {
			inCI[tool] = m
		}
		if !binds {
			continue
		}
		bound[tool] = m
		if !readByPlugin(m) {
			continue
		}
		manifests[tool] = m
		presets[tool], unlisted[tool] = map[string][]byte{}, map[string]string{}
		if from == nil {
			continue
		}
		names := m.Place
		if len(names) == 0 && m.Build != nil {
			names = m.Build.Names
		}
		for _, name := range names {
			data, err := listedFile(tree, from.held, path.Join(presetsDir, tool, name), "it is not compared")
			if err != nil {
				unlisted[tool][name] = err.Error()
				continue
			}
			presets[tool][name] = data
		}
		fill.complete(ctx, tree, from.held, pl, bs, releaseSide{presets[tool], unlisted[tool]})
	}
	return out, closePresetPlugins(chosen)
}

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

// agrees is whether a manifest's config says what a row that reads the project
// says: that other files of the project are read, and the same config names.
// Without the member a read step of the plugin is refused, so the row alone
// cannot stand for it.
func agrees(row audit.Source, c *plugin.ToolConfig) bool {
	return row.Project && c != nil && c.Project != nil && *c.Project && slices.Equal(row.Files, c.Files)
}

// group judges one plugin's tool in one config group: the project's config as
// it applies there against the release's preset, target by target.
func (p pluginTools) group(ctx context.Context, tree port.Tree, l project.Loaded, src audit.Source, g configGroup) audit.Result {
	res := audit.Result{}
	r := toolReader{tree: tree, l: l, manifest: p.manifests[src.Tool], entries: p.entries, unlisted: map[string]string{}}
	for name, why := range p.unlisted[src.Tool] {
		r.unlisted[name] = p.show(why)
	}
	bound := boundIn(p.book, func(rule model.Rule, bd model.Binding) bool {
		return p.judges(g, rule.ID, bd)
	})
	unit := g.dir
	if unit == "" {
		unit = l.Folder
	}
	var targets []model.TargetType
	for _, b := range bound {
		if !slices.Contains(targets, b.Target) {
			targets = append(targets, b.Target)
		}
	}
	for _, target := range targets {
		at := slices.DeleteFunc(slices.Clone(bound), func(b boundEntry) bool { return b.Target != target })
		want, err := r.expected(ctx, plugin.Target(target), p.presets[src.Tool])
		if err != nil {
			res.Halt = err
			return res
		}
		got, err := r.observe(ctx, unit, plugin.Target(target))
		if err != nil {
			res.Halt = err
			return res
		}
		file := ""
		if len(got.Files) > 0 {
			file = got.Files[0]
		}
		findings, unchecked, judged := heldFindings(src.Tool, file, at, want, got, p.exempt)
		res.Judged = append(res.Judged, underWaiver(judged, p.exempt)...)
		for _, f := range findings {
			if until, ok := p.exempt(f.Rule); ok {
				res.Exempt = append(res.Exempt, audit.Exempt{Finding: f, Until: until})
				continue
			}
			res.Findings = append(res.Findings, f)
		}
		for _, why := range unchecked {
			res.NotChecked = append(res.NotChecked, audit.NotChecked{Tool: src.Tool, Why: why})
		}
		addUnread(&res, src.Tool, got.Unread)
	}
	return res
}

// addUnread says each file or folder of tool's config that was not read, once:
// a rule found elsewhere does not make it read.
func addUnread(res *audit.Result, tool string, unread []string) {
	for _, u := range unread {
		n := audit.NotChecked{Tool: tool, Why: u, Partial: true}
		if !slices.Contains(res.NotChecked, n) {
			res.NotChecked = append(res.NotChecked, n)
		}
	}
}

// judges is whether the group's bindings hold rule's binding bd and it waits
// for no place.
func (p pluginTools) judges(g configGroup, rule model.RuleID, bd model.Binding) bool {
	return !p.waits[waitingBinding{string(rule), bd.Tool, bd.Key}] && slices.ContainsFunc(g.bindings, func(b audit.Binding) bool {
		return b.Rule == string(rule) && b.Tool == bd.Tool && b.Key == bd.Key
	})
}

// placeFillOf is what fills the places of the release from, nil with no
// release. A pin whose places the release refuses fills none: a finding at the
// pin says why, the rules with no place are still checked, and a tool with one
// is not compared.
func (p *pluginTools) placeFillOf(ctx context.Context, a AuditPlugins, from *pinnedRelease) (*placeFill, []model.NotChecked) {
	if from == nil {
		return nil, nil
	}
	fill, err := newPlaceFill(p.book, p.pinned)
	if err == nil {
		if a.Root != "" {
			fill.chain, fill.unchained = presetChain(ctx, port.Ports{Plugins: a.Plugins}, a.Root, p.book)
		}
		return fill, nil
	}
	if fill, err = newPlaceFill(p.book, nil); err != nil {
		return nil, []model.NotChecked{{Msg: "the places were not filled: " + p.show(err.Error())}}
	}
	fill.unchained = errors.New("the release refuses the pin's places")
	return fill, nil
}

// unheldExtending leaves out each binding of entries that fills from a place: a
// tool that extends a preset merges no file, so no place reaches its config.
func (f *placeFill) unheldExtending(tool string, entries []link.Entry) {
	for _, e := range entries {
		for _, b := range e.Bound {
			if b.Binding.Fills == nil {
				continue
			}
			f.waits[waitingBinding{string(b.Rule), tool, b.Binding.Key}] = true
			f.say(string(b.Rule) + " isn't held: " + tool + " extends a preset, so no place is filled into its config")
		}
	}
}

// stood is out with b behind the entry of its key and target, at holding where
// each entry stands.
func stood(out []link.Entry, at map[[2]string]int, b link.Bound) []link.Entry {
	k := [2]string{b.Binding.Key, string(b.Binding.Target)}
	i, there := at[k]
	if !there {
		i = len(out)
		at[k] = i
		out = append(out, link.Entry{Binding: b.Binding})
	}
	out[i].Bound = append(out[i].Bound, b)
	return out
}

// add is rows with the tools check reads by their plugin added to p, a source
// for each tool already said, and the lines that say them. A plugin that does
// not open ends no check: each bound tool no row reads is said with why.
func (p *pluginTools) add(ctx context.Context, tree port.Tree, a AuditPlugins, from *pinnedRelease, bs []audit.Binding, rows []audit.Source) (configs, said []audit.Source, lines []model.NotChecked) {
	fill, lines := p.placeFillOf(ctx, a, from)
	opened, err := p.pluginManifests(ctx, tree, a, from, bs, fill)
	if err != nil {
		failed := eachFailure(err)
		p.broken = brokenBy(failed)
		why := strings.Join(p.whyEach(failed), "; ")
		for _, b := range bs {
			ofTool := func(s audit.Source) bool { return s.Tool == b.Tool }
			if !slices.ContainsFunc(rows, ofTool) && !slices.ContainsFunc(said, ofTool) {
				said = append(said, audit.Source{Tool: b.Tool})
				lines = append(lines, model.NotChecked{Tool: b.Tool, Bindings: countOf(bs, b.Tool), Msg: b.Tool + ": its rules were not checked: " + why})
			}
		}
		if len(said) == 0 {
			lines = append(lines, p.namingUnopened(ctx, a.Root, bs, failed)...)
		}
		return rows, said, lines
	}
	p.manifests, p.bound, p.inCI, p.presets, p.unlisted = opened.manifests, opened.bound, opened.inCI, opened.presets, opened.unlisted
	if fill != nil {
		p.waits = fill.waits
		for _, row := range fill.rows {
			row.Msg = p.show(row.Msg)
			lines = append(lines, row)
		}
	}
	p.entries = a.entries(p.book.Identity.Tested, rows)
	configs, both := p.sources(rows)
	for _, tool := range both {
		said = append(said, audit.Source{Tool: tool})
		lines = append(lines, model.NotChecked{Tool: tool, Bindings: countOf(bs, tool), Msg: tool + " has a row in the readers table and a plugin that says where its config is, so its rules were not checked: one of the two has to go"})
	}
	return configs, said, lines
}
