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
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// configGroup is one config file of a tool and the bindings it is held to: of
// every rule in scope in a unit that file governs. Dir is the folder the file
// is in, "" for the repository's root. packages: a package's folder had none.
type configGroup struct {
	dir      string
	bindings []audit.Binding
	packages bool
}

// configGroups are src's config files and their bindings, the root's first, then the
// packages' folders in path order. A unit's file is the nearest of src's names at its
// folder or above it (project.ConfigSet), when that is below the pin's folder; else,
// and for the pin's folder itself, the one at the repository's root. An os-files or
// os-boundary source reads the whole repository, so it is the root's alone. A folder
// that cannot be looked in is a row, its unit the root's.
func configGroups(tree port.Tree, l project.Loaded, src audit.Source, units []unit, sc scoped) ([]configGroup, []model.NotChecked) {
	var rows []model.NotChecked
	held, packages := map[string][]audit.Binding{}, false
	for i, u := range units {
		bs := takenBy(sc.inUnit[i], src)
		if len(bs) == 0 {
			continue
		}
		dir := ""
		if i > 0 && !src.WholeRepo() {
			d, err := governing(tree, l, src, u.dir)
			if err != nil {
				rows = append(rows, model.NotChecked{Msg: src.Tool + ": the config of " + u.dir + " was looked for at the repository's root alone: " + err.Error()})
			}
			dir, packages = d, packages || d == "" && err == nil
		}
		for _, b := range bs {
			if !slices.Contains(held[dir], b) {
				held[dir] = append(held[dir], b)
			}
		}
	}
	dirs := slices.Sorted(maps.Keys(held))
	out := make([]configGroup, 0, len(dirs))
	for _, d := range dirs {
		out = append(out, configGroup{dir: d, bindings: inOrder(sc.all, held[d]), packages: d == "" && packages})
	}
	return out, rows
}

// takenBy is the bindings of bs that src judges (audit.Source.Takes).
func takenBy(bs []audit.Binding, src audit.Source) []audit.Binding {
	var out []audit.Binding
	for _, b := range bs {
		if src.Takes(b) {
			out = append(out, b)
		}
	}
	return out
}

// governing is the folder of the config of src that governs the unit at dir:
// the nearest file of its names below the pin's folder, "" when there is none.
func governing(tree port.Tree, l project.Loaded, src audit.Source, dir string) (string, error) {
	set, err := project.ConfigSet(tree, l, []project.ToolFiles{{Tool: src.Tool, Files: src.Files}}, dir)
	if err != nil {
		return "", fmt.Errorf("the config set of a tool could not be read: %w", err)
	}
	if len(set) == 0 {
		return "", nil
	}
	d := path.Dir(set[0].Path)
	if d == "." || d == l.Folder || l.Folder != "" && !strings.HasPrefix(d, l.Folder+"/") {
		return "", nil
	}
	return d, nil
}

// inOrder is the bindings of some, in the order of all.
func inOrder(all, some []audit.Binding) []audit.Binding {
	var out []audit.Binding
	for _, b := range all {
		if slices.Contains(some, b) && !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	return out
}

// checkConfigs judges each source's config files, each with the bindings of the units
// it governs (configGroups): the root's file first, each by checkGroup. The sources are
// judged side by side: each holds the one turn while it judges and gives it up while
// its plugin reads, so reads overlap. What is said is put together in their order.
func checkConfigs(ctx context.Context, tree port.Tree, l project.Loaded, in audit.Input, units []unit, sc scoped) (res audit.Result, rows []model.NotChecked) {
	res = audit.Result{Findings: []audit.Finding{}, Exempt: []audit.Exempt{}, NotChecked: []audit.NotChecked{}}
	// deferred, so the reads' run is ended where a read panics too
	defer func() {
		if sc.shared != nil {
			res.Halt = errors.Join(res.Halt, sc.shared.close(context.WithoutCancel(ctx)))
		}
	}()
	var turn sync.Mutex
	in.Entries = outOfTurn(&turn, in.Entries)
	sc.by.entries = outOfTurn(&turn, sc.by.entries)
	sc.by.releaseEntries = outOfTurn(&turn, sc.by.releaseEntries)
	sc.by.skipped = in.Skipped
	in.SourceFiles = sc.by.sourceFiles
	of := make([]sourceRead, len(in.Sources))
	sideBySide(len(in.Sources), func(i int) {
		turn.Lock()
		defer turn.Unlock()
		of[i] = readSource(ctx, configsOf{tree, l, in, units, sc}, in.Sources[i])
	})
	for i, src := range in.Sources {
		rows = append(append(rows, of[i].rows...), of[i].unrun...)
		if len(of[i].rows) > 0 {
			res.Judged = append(res.Judged, leftOut(src.Tool, sc.all)...)
		}
		for at, got := range of[i].got {
			// what two packages' configs both say of one rule file is said once
			res.Findings = addNew(res.Findings, got.Findings)
			res.Exempt = addNew(res.Exempt, got.Exempt)
			where := of[i].at(at)
			for _, n := range got.NotChecked {
				if n.Uninstalled {
					n.At = where
				}
				if !slices.Contains(res.NotChecked, n) {
					res.NotChecked = append(res.NotChecked, n)
				}
			}
			res.Unjudged = addNew(res.Unjudged, got.Unjudged)
			res.Unmatched = addNew(res.Unmatched, got.Unmatched)
			res.Given = addNew(res.Given, got.Given)
			res.Judged = addNew(res.Judged, got.Judged)
			res.Judged = addNew(res.Judged, unspoken(of[i].groups[at].bindings, got.Judged))
			res.Halt = errors.Join(res.Halt, got.Halt)
		}
	}
	return res, rows
}

// sourceRead is what one source's configs were found to say: a row for each
// config left out, and each group's result.
type sourceRead struct {
	rows   []model.NotChecked
	groups []configGroup
	got    []audit.Result
	// unrun are the rows of the configs that no command runs.
	unrun []model.NotChecked
}

// at is group i as a row says it, nil where it is the source's one group.
func (s sourceRead) at(i int) *model.ConfigAt {
	if len(s.groups) == 1 {
		return nil
	}
	out := &model.ConfigAt{Dir: s.groups[i].dir}
	for _, b := range s.groups[i].bindings {
		out.Rules = append(out.Rules, model.RuleID(b.Rule))
	}
	return out
}

// configsOf is what every source's configs are judged by.
type configsOf struct {
	tree  port.Tree
	l     project.Loaded
	in    audit.Input
	units []unit
	sc    scoped
}

// readSource judges one source's configs, each group of them in turn.
func readSource(ctx context.Context, of configsOf, src audit.Source) sourceRead {
	read, one := of.sc.read.forSource(src, of.tree, of.in)
	groups, rows := configGroups(read, of.l, src, of.units, of.sc)
	of.sc.read.configs(src, groups)
	out := sourceRead{rows: rows, groups: groups}
	var configs []saidConfig
	var bindings []audit.Binding
	for _, g := range groups {
		// what is left out here is said of the group as not compared (unspoken)
		g.bindings = of.sc.by.servedOf(g.bindings)
		if _, ok := of.sc.by.manifests[src.Tool]; ok {
			got, said := of.sc.by.group(ctx, read, of.l, src, g)
			out.got, configs, bindings = append(out.got, got), append(configs, said...), append(bindings, g.bindings...)
		} else {
			out.got = append(out.got, checkGroup(ctx, one, src, g))
		}
	}
	if len(configs) > 0 {
		of.sc.by.judgeLeft(src.Tool, configs, bindings, of.in.Tracked, out.got)
		out.unrun = of.sc.by.unrun(of.tree, of.l, src.Tool, configs, of.units, of.in.Tracked)
	}
	out.unrun = append(out.unrun, of.sc.by.modulesUnrun(of.tree, of.l, src, of.units, of.sc.inUnit, of.in.Tracked)...)
	return out
}

// outOfTurn is entries with turn given up while a plugin reads, and held again
// before its answer is judged. Its caller holds turn.
func outOfTurn(turn *sync.Mutex, entries audit.Entries) audit.Entries {
	if entries == nil {
		return nil
	}
	return func(tool string) (audit.EntriesCall, string, string) {
		call, version, why := entries(tool)
		if call == nil {
			return nil, version, why
		}
		return func(ctx context.Context, in plugin.PlanRequest) (plugin.EntriesResponse, error) {
			turn.Unlock()
			defer turn.Lock()
			return call(ctx, in)
		}, version, why
	}
}

// leftOut is each of the tool's bindings as not held: a config left out of the
// read may be the one that switches its rule off.
func leftOut(tool string, bs []audit.Binding) []audit.Judged {
	var out []audit.Judged
	for _, b := range bs {
		if b.Tool == tool {
			out = append(out, audit.Judged{Rule: b.Rule, Tool: b.Tool, Key: b.Key, Why: "a config of " + tool + " " + whyConfigLeft})
		}
	}
	return out
}

// whyConfigLeft ends the reason of a binding whose config was left out.
const whyConfigLeft = "was not compared"

// unspoken is each binding of a group that its read gave no word of: it was not
// compared there, whatever another package's config holds.
func unspoken(bs []audit.Binding, judged []audit.Judged) []audit.Judged {
	var out []audit.Judged
	for _, b := range bs {
		if !slices.ContainsFunc(judged, func(j audit.Judged) bool { return j.Rule == b.Rule && j.Tool == b.Tool && j.Key == b.Key }) {
			out = append(out, audit.Judged{Rule: b.Rule, Tool: b.Tool, Key: b.Key, Why: whyUncompared})
		}
	}
	return out
}

// checkGroup judges src's config file in g's folder against g's bindings. A
// package's file is read with the repository set to its folder, and its
// findings, its waived findings, and the exemption rows, units and kinds it is
// looked up by name paths of the repository's root.
func checkGroup(ctx context.Context, in audit.Input, src audit.Source, g configGroup) audit.Result {
	one := in
	one.Sources, one.Bindings, one.Packages = []audit.Source{src}, g.bindings, g.packages
	if g.dir != "" {
		sub, err := fs.Sub(in.Repo, g.dir)
		if err != nil {
			return audit.Result{NotChecked: []audit.NotChecked{{Tool: src.Tool, Why: "the folder " + g.dir + " could not be read: " + err.Error()}}}
		}
		one.Repo, one.Root, one.Dir = sub, in.Repo, g.dir
		dir := g.dir
		if at := in.Exempt; at != nil {
			one.Exempt = rowsBelow(at, dir)
		}
		if at := in.ExemptAt; at != nil {
			one.ExemptAt = rowsBelow(at, dir)
		}
		if at := in.ExemptFolder; at != nil {
			one.ExemptFolder = rowsBelow(at, dir)
		}
		if of := in.UnitOf; of != nil {
			one.UnitOf = func(rule, file string) audit.Unit { return of(rule, path.Join(dir, file)) }
		}
		if at := in.KindsAt; at != nil {
			one.KindsAt = func(file string) []string { return at(path.Join(dir, file)) }
		}
	}
	got := audit.Check(ctx, one)
	for i := range got.Findings {
		got.Findings[i].File = path.Join(g.dir, got.Findings[i].File)
	}
	for i := range got.Exempt {
		got.Exempt[i].File = path.Join(g.dir, got.Exempt[i].File)
	}
	for _, list := range [][]audit.Finding{got.Unjudged, got.Unmatched, got.Given} {
		for i := range list {
			list[i].File = path.Join(g.dir, list[i].File)
		}
	}
	return got
}
