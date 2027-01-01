package coreapi

import (
	"context"
	"path"
	"slices"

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
	// levels are the project's lines of level, and day the one they are asked on
	levels []model.PinLevel
	day    string
	// broken is that an installed plugin failed for another cause than that it
	// is not installed
	broken bool
	// shut are the rows of add on the tools it did not compare. Its rows about
	// places say what a compared tool is not held to, and are none of these.
	shut []model.NotChecked
	book model.Book
	// modules reads the project's module, for a place filled as imports
	modules func(string) (string, error)
	// placed are the placed files of the project by tool, and onlyHeld the
	// bindings held only where the tool's config holds them all.
	placed   map[string][]string
	onlyHeld map[waitingBinding]bool
	// bare is, by tool, the release's side with no place filled.
	bare map[string]releaseSide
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
	// commands are the places of the files that may hold a command of the
	// project's; with none, which configs a command runs is not asked.
	commands []string
	// ci reads the CI files for the line a plugin gives for one package's
	// config: words and places alone are set.
	ci packageLines
	// nested are the folders that are projects of their own.
	nested []string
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
	// releaseEntries reads the release's presets: entries without placed.
	releaseEntries audit.Entries
	exempt         func(rule, file string) (string, bool)
	// skipped is audit.Input's Skipped
	skipped func(rule string) bool
	show    func(string) string
	// pinned is what the project's pin names, and waits the bindings left
	// out for a place it does not.
	pinned map[string]any
	waits  map[waitingBinding]bool
	// pinOut is what the pin's lines of skip and take leave out.
	pinOut []plugin.RuleLeftOut
	// given are the values of the pin's change, and changed, by tool, the
	// release's preset built with each of them.
	given   givenValues
	changed map[string]*changedSides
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

// compared is wanted, with each value the pin's change gives a setting of the
// tool r reads, for the config of files in g.
func (p pluginTools) compared(ctx context.Context, r toolReader, target model.TargetType, g configGroup, without bool, files []string) (toolConfig, error) {
	tool := r.manifest.Tool
	want, followed, err := p.wanted(ctx, r, tool, target, g, without)
	if err != nil {
		return want, err
	}
	r.entries = p.releaseEntries // asGiven reads release files alone
	return p.changed[tool].asGiven(ctx, r, configAt{plugin.Target(target), folderOr(g.dir, r.l.Folder), placedFirst(p.placed[tool], files), followed}, want)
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
		got, err := r.observe(ctx, unit, plugin.Target(target))
		if err != nil {
			res.Halt = err
			return res, nil
		}
		at, without := p.holding(&res, g, src.Tool, target, at, got)
		want, err := p.compared(ctx, r, target, g, without, got.Files)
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
		for _, f := range slices.DeleteFunc(findings, func(f audit.Finding) bool { return p.atReport(l.Folder, g, f.Rule) }) {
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
// of g, and the side g follows of each key stated apart. without takes the
// preset with no place filled, where the tool has one.
func (p pluginTools) wanted(ctx context.Context, r toolReader, tool string, target model.TargetType, g configGroup, without bool) (toolConfig, map[string]int, error) {
	r.entries = p.releaseEntries
	presets, a := p.presets[tool], p.apart[tool]
	if side, ok := p.bare[tool]; ok && without {
		presets, a = side.presets, side.apart
		r.unlisted = map[string]string{}
		for name, why := range side.unlisted {
			r.unlisted[name] = p.show(why)
		}
	}
	want, err := r.expected(ctx, plugin.Target(target), presets)
	if err != nil || a == nil {
		return want, nil, err
	}
	followed := a.followed(p.book, tool, target, g.bindings)
	want, err = a.asFollowed(ctx, r, plugin.Target(target), followed, want)
	return want, followed, err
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

// judges is whether the group's bindings hold rule's binding bd, at a target its
// tool's plugin serves, and it waits for no place.
func (p pluginTools) judges(g configGroup, rule model.RuleID, bd model.Binding) bool {
	return !p.unserved(bd) && !p.waits[waitingBinding{string(rule), bd.Tool, bd.Key}] && slices.ContainsFunc(g.bindings, func(b audit.Binding) bool {
		return b.Rule == string(rule) && b.Tool == bd.Tool && b.Key == bd.Key
	})
}
