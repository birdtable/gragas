package coreapi

import (
	"context"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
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
	// shut are the rows of add on the tools it did not compare. Its rows about
	// places say what a compared tool is not held to, and are none of these.
	shut []model.NotChecked
	book model.Book
	// judged is whether a rule is judged in any package: nil for every rule
	judged func(model.RuleID) bool
	// bundles read the manifest of a plugin that did not open, for its tool
	bundles port.Bundles
	// unopened is installedTools where a plugin did not open, which leaves none
	// in bound: nil where each opened.
	unopened func() (tools map[string]bool, unnamed bool)
	// naming is namingUnopened where the rows of add say why in its place
	naming    func() []model.NotChecked
	manifests map[string]plugin.Tool
	// bound are the manifests of every bound tool with an approved plugin,
	// read by it or not.
	bound map[string]plugin.Tool
	// reached finds the files of an exception that is judged by them, nil for
	// audit.Reached
	reached reachedBy
	// inCI are bound, and the manifests of the approved plugins of no bound
	// tool whose run line holds {table}: the line may be left in CI.
	inCI map[string]plugin.Tool
	// presets are the release's own preset files, by tool and placed name.
	presets map[string]map[string][]byte
	// apart is, by tool, the sides of the entries the release holds apart.
	apart map[string]*apartSides
	// unlisted is why a preset file was not read, by tool and name.
	unlisted map[string]map[string]string
	entries  audit.Entries
	exempt   func(rule, file string) (string, bool)
	// skipped is audit.Input's Skipped
	skipped func(rule string) bool
	show    func(string) string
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
	out := pluginTools{manifests: manifests, bound: bound, inCI: inCI, presets: presets, unlisted: unlisted, apart: map[string]*apartSides{}}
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
		if from == nil {
			presets[tool], unlisted[tool] = map[string][]byte{}, map[string]string{}
			continue
		}
		presets[tool], unlisted[tool] = releaseFilesOf(tree, from.held, m)
		out.apart[tool] = &apartSides{}
		fill.complete(ctx, tree, from.held, pl, bs, releaseSide{presets[tool], unlisted[tool], out.apart[tool]})
	}
	return out, closePresetPlugins(chosen)
}

// group judges one plugin's tool in one config group: the project's config as
// it applies there against the release's preset, target by target.
func (p pluginTools) group(ctx context.Context, tree port.Tree, l project.Loaded, src audit.Source, g configGroup) (audit.Result, []saidConfig) {
	res, configs := audit.Result{}, []saidConfig(nil)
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
		want, err := p.wanted(ctx, r, src.Tool, target, g)
		if err != nil {
			res.Halt = err
			return res, nil
		}
		got, err := r.observe(ctx, unit, plugin.Target(target))
		if err != nil {
			res.Halt = err
			return res, nil
		}
		file := ""
		if len(got.Files) > 0 {
			file = got.Files[0]
		}
		p.dropUnjudged(src.Tool, at, &want, &got)
		var aside []takenAway
		got.Entries, aside = setAside(at, want.Entries, got.Entries)
		findings, unchecked, judged := heldFindings(src.Tool, file, at, want, got, p.exempt)
		judged = underWaiver(judged, got, file, p.exempt)
		// A config with no file read still says which folder it is.
		configs = append(configs, saidOf(plugin.Target(target), g.dir, file, judged, aside))
		res.Judged = append(res.Judged, judged...)
		for _, f := range findings {
			if until, ok := waivedIn(p.exempt, f.Rule, entryFiles(got, file, f.Key)); ok {
				res.Exempt = append(res.Exempt, audit.Exempt{Finding: f, Until: until})
				continue
			}
			res.Findings = append(res.Findings, f)
		}
		for _, why := range unchecked {
			res.NotChecked = append(res.NotChecked, uncomparedRow(src.Tool, why, want, got))
		}
		addUnread(&res, src.Tool, got.Unread)
	}
	p.foldAbsent(&res, l, src, g, unit)
	return res, configs
}

// saidOf is what the config file of the folder dir says at target. One with no
// file read still says which folder it is.
func saidOf(target plugin.Target, dir, file string, judged []audit.Judged, away []takenAway) saidConfig {
	if file == "" {
		file = path.Join(dir, "-")
	}
	return saidConfig{target, file, judged, away}
}

// wanted is what the release's preset of tool holds at target for the folders
// of g.
func (p pluginTools) wanted(ctx context.Context, r toolReader, tool string, target model.TargetType, g configGroup) (toolConfig, error) {
	want, err := r.expected(ctx, plugin.Target(target), p.presets[tool])
	a := p.apart[tool]
	if err != nil || a == nil {
		return want, err
	}
	return a.asFollowed(ctx, r, plugin.Target(target), a.followed(p.book, tool, target, g.bindings), want)
}

// uncomparedRow is the row of why, with the flags of the side that says it.
func uncomparedRow(tool, why string, sides ...toolConfig) audit.NotChecked {
	row := audit.NotChecked{Tool: tool, Why: why}
	for _, side := range sides {
		if side.Uncompared != why {
			continue
		}
		if side.Unrun {
			row.Unrun, row.Refused = true, side.Refused
		}
		row.Uninstalled = row.Uninstalled || side.Uninstalled
		if side.Untracked != "" {
			row.Untracked = side.Untracked
		}
	}
	return row
}

// foldAbsent makes one finding of those of a config the tool looks for and
// that is in no folder from unit up. A tool with no config of its own has the
// placed file alone, whose findings are folded when it is gone.
func (p pluginTools) foldAbsent(res *audit.Result, l project.Loaded, src audit.Source, g configGroup, unit string) {
	res.LeaveSkipped(0, p.skipped)
	soft := func(f audit.Finding) bool {
		return slices.ContainsFunc(g.bindings, func(b audit.Binding) bool { return b.Rule == f.Rule && b.Key == f.Key && b.Soft })
	}
	m := p.manifests[src.Tool]
	c := m.Config
	if c == nil {
		if name := (toolReader{manifest: m}).placedName(); name != "" {
			res.Findings = audit.FoldGone(res.Findings, placedOf(l, src.Tool, name), soft)
		}
		return
	}
	if len(c.Files) == 0 {
		return
	}
	where := "at the root of the repository"
	if unit != "" && unit != "." {
		where = "in " + p.show(unit) + " or a folder above it"
	}
	if g.packages {
		where += audit.AndPackages
	}
	res.Findings = audit.FoldAbsent(res.Findings, 0, c.Files[0], c.Files, where, soft)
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
		p.waits = fill.waits
		for _, row := range fill.rows {
			row.Msg = p.show(row.Msg)
			lines = append(lines, row)
		}
	}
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
