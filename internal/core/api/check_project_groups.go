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

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// configGroup is one config file of a tool and the bindings it is held to: of
// every rule in scope in a unit that file governs. Dir is the folder the file
// is in, "" for the repository's root.
type configGroup struct {
	dir      string
	bindings []audit.Binding
}

// configGroups are src's config files and their bindings, the root's first,
// then the packages' folders in path order. A unit's file is the nearest of
// src's names at its folder or above it (project.ConfigSet), when that is
// below the pin's folder; else, and for the pin's folder itself, the one at
// the repository's root, as the check read it before packages. An os-files
// or os-boundary source reads the whole repository, so it is the root's
// alone. A folder that cannot be looked in is a row, and its unit is the
// root's.
func configGroups(tree port.Tree, l project.Loaded, src audit.Source, units []unit, sc scoped) ([]configGroup, []model.NotChecked) {
	var rows []model.NotChecked
	held := map[string][]audit.Binding{}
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
			dir = d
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
		out = append(out, configGroup{dir: d, bindings: inOrder(sc.all, held[d])})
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

// checkConfigs judges each source's config files, each with the bindings of
// the units it governs (configGroups): in the sources' order, the root's file
// first, each by checkGroup.
func checkConfigs(ctx context.Context, tree port.Tree, l project.Loaded, in audit.Input, units []unit, sc scoped) (audit.Result, []model.NotChecked) {
	res := audit.Result{Findings: []audit.Finding{}, Exempt: []audit.Exempt{}, NotChecked: []audit.NotChecked{}}
	var rows []model.NotChecked
	for _, src := range in.Sources {
		groups, r := configGroups(tree, l, src, units, sc)
		rows = append(rows, r...)
		for _, g := range groups {
			got := checkGroup(ctx, in, src, g)
			res.Findings = append(res.Findings, got.Findings...)
			res.Exempt = append(res.Exempt, got.Exempt...)
			for _, n := range got.NotChecked {
				if !slices.Contains(res.NotChecked, n) {
					res.NotChecked = append(res.NotChecked, n)
				}
			}
			res.Halt = errors.Join(res.Halt, got.Halt)
		}
	}
	return res, rows
}

// checkGroup judges src's config file in g's folder against g's bindings. A
// package's file is read with the repository set to its folder, and its
// findings, its waived findings, and the exemption rows, units and kinds it is
// looked up by name paths of the repository's root.
func checkGroup(ctx context.Context, in audit.Input, src audit.Source, g configGroup) audit.Result {
	one := in
	one.Sources, one.Bindings = []audit.Source{src}, g.bindings
	if g.dir != "" {
		sub, err := fs.Sub(in.Repo, g.dir)
		if err != nil {
			return audit.Result{NotChecked: []audit.NotChecked{{Tool: src.Tool, Why: "the folder " + g.dir + " could not be read: " + err.Error()}}}
		}
		one.Repo = sub
		dir := g.dir
		if at := in.ExemptAt; at != nil {
			one.ExemptAt = func(rule, file string) (string, bool) { return at(rule, path.Join(dir, file)) }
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
	return got
}

// unjudgedTools is a row for each tool that has bindings and no source among
// sources, and one for each binding of a tool that has a source when no
// source takes it (audit.Source.Takes), so that no binding is dropped without
// a word.
func unjudgedTools(bs []audit.Binding, sources []audit.Source, why string) []model.NotChecked {
	var out []model.NotChecked
	seen := map[string]bool{}
	for _, b := range bs {
		if seen[b.Tool] || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == b.Tool }) {
			continue
		}
		seen[b.Tool] = true
		out = append(out, model.NotChecked{Tool: b.Tool, Bindings: countOf(bs, b.Tool), Msg: b.Tool + ": " + why})
	}
	for _, b := range bs {
		if seen[b.Tool] || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Takes(b) }) {
			continue
		}
		out = append(out, model.NotChecked{Tool: b.Tool, Bindings: 1, Msg: b.Tool + ": no reader of the tool holds the key " + b.Key + ", so " + b.Rule + " was not checked"})
	}
	return out
}
