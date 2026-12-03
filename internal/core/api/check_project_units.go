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
	"github.com/birdtable/gragas/internal/readglob"
)

// unit is a folder of the project that has a scope of its own: the pin's
// folder, and each folder that holds a package's manifest.
type unit struct {
	dir   string
	scope project.Scope
}

// projectUnits are the project's units, the pin's folder first, then the
// packages in path order, each with its scope (project.ScopeOf). With no
// manifest name there is one unit, of the pin's parts and kinds. A manifest
// that cannot be read, is refused or widens the pin is the error ScopeOf
// answers, which the caller reads as not ready, as it reads a pin it refuses.
// The packages are found among the files git tracks; with no git, or a
// history that will not open or read, by a walk of the work tree, which skips
// .git. The count is the packages that walk found, 0 when git's index was
// read: the caller says so in a row (walkedRow), since a walk counts a
// manifest git does not track. A walk that finds none found what the index
// would have, so it is 0 too.
func projectUnits(ctx context.Context, tree port.Tree, repo fs.FS, l project.Loaded, ask ProjectAsk) ([]unit, int, error) {
	names := project.Names(ask.Files)
	if names.Manifest == "" {
		return []unit{{dir: l.Folder, scope: project.Scope{Parts: slices.Clone(l.Pin.Parts), Kinds: slices.Clone(l.Pin.Kinds)}}}, 0, nil
	}
	dirs, walked, err := manifestDirs(ctx, repo, l, names.Manifest, ask.OpenHistory)
	if err != nil {
		return nil, 0, err
	}
	out := make([]unit, 0, len(dirs)+1)
	for _, dir := range append([]string{l.Folder}, dirs...) {
		s, err := project.ScopeOf(tree, l, names, dir)
		if err != nil {
			return nil, 0, err
		}
		if len(s.Widened) > 0 {
			return nil, 0, &project.FileError{Finding: s.Widened[0]}
		}
		out = append(out, unit{dir: dir, scope: s})
	}
	if !walked {
		return out, 0, nil
	}
	return out, len(dirs), nil
}

// manifestDirs are the folders below the pin's folder, in path order, that
// hold a manifest named manifest: from the index when the history opens and
// reads, else from a walk of the work tree, and whether they came from the
// walk.
func manifestDirs(ctx context.Context, repo fs.FS, l project.Loaded, manifest string, open func() (port.History, error)) ([]string, bool, error) {
	var paths []string
	tracked, ok := trackedPaths(ctx, l.Root, open)
	if ok {
		paths = tracked
	} else {
		start := l.Folder
		if start == "" {
			start = "."
		}
		err := fs.WalkDir(repo, start, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && d.Name() == ".git":
				return fs.SkipDir
			case !d.IsDir():
				paths = append(paths, p)
			}
			return nil
		})
		if err != nil {
			return nil, false, fmt.Errorf("look for the packages' manifests: %w", err)
		}
	}
	var out []string
	for _, p := range paths {
		dir, ok := strings.CutSuffix(p, "/"+manifest)
		if !ok || dir == l.Folder || l.Folder != "" && !strings.HasPrefix(dir, l.Folder+"/") {
			continue
		}
		out = append(out, dir)
	}
	slices.Sort(out)
	return slices.Compact(out), !ok, nil
}

// unitRows are the not-checked rows of the units: the kinds row when the pin
// declares no kinds and a rule in scope is scoped or exempted by kind, then
// the walk's row when the packages were found by a walk of the work tree.
// Each names what the check could not narrow or vouch for, so neither passes
// in silence.
func unitRows(sc scoped, pinPath string, walked int) []model.NotChecked {
	var out []model.NotChecked
	if sc.unnarrowed > 0 {
		out = append(out, model.NotChecked{Msg: fmt.Sprintf("kinds: %s declares no kinds, so %d rule(s) scoped or exempted by kind were not narrowed by kind", pinPath, sc.unnarrowed)})
	}
	if walked > 0 {
		out = append(out, model.NotChecked{Msg: walkedRow(walked)})
	}
	return out
}

// walkedRow says that n packages were found by a walk of the work tree, not
// from git's index, as check says of a history it cannot open: with no reason,
// which would name the host.
func walkedRow(n int) string {
	return fmt.Sprintf("packages: git's index could not be read, so %d package(s) were found by a walk of the work tree, which counts a manifest git does not track", n)
}

// globsUnread is the first rule of the parts named, active or on trial, whose
// scope or exemption gives a path readglob does not read, and readglob's
// refusal, which names the glob; "" and nil when every path reads. Such a glob would match no folder: in a
// scope that drops the rule in silence, and in an exemption it lifts nothing.
func globsUnread(b model.Book, parts []string) (string, error) {
	for _, r := range b.Rules {
		part, _, _ := strings.Cut(string(r.ID), ".")
		if r.Status != model.Active && r.Status != model.Trial || !slices.Contains(parts, part) {
			continue
		}
		var paths []string
		if r.Scope != nil {
			paths = append(paths, r.Scope.Paths...)
		}
		for _, e := range r.Exemptions {
			paths = append(paths, e.Paths...)
		}
		for _, g := range paths {
			if _, err := readglob.Parts(g); err != nil {
				return string(r.ID), err
			}
		}
	}
	return "", nil
}

// trackedPaths are the paths of the files git's index holds, and whether the
// history could be opened and read.
func trackedPaths(ctx context.Context, root model.Root, open func() (port.History, error)) ([]string, bool) {
	if open == nil {
		return nil, false
	}
	h, err := open()
	if err != nil {
		return nil, false
	}
	entries, err := h.Files(ctx, root, "")
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			out = append(out, e.Path)
		}
	}
	return out, true
}

// folderGlob is project.Glob over readglob's grammar: dir, split at its
// slashes, matches the glob. A glob outside the grammar matches nothing, but
// none reaches it: bookReady refuses the book first (globsUnread).
func folderGlob(glob, dir string) bool {
	g, err := readglob.Parts(glob)
	if err != nil {
		return false
	}
	var parts []string
	if dir != "" {
		parts = strings.Split(dir, "/")
	}
	return readglob.Match(g, parts)
}

// scoped is what the units make of the book: the bindings of the rules in
// scope in at least one unit, in the book's order (the project's bindings),
// the bindings in scope in each unit, and a line for each rule an exemption
// lifts in a unit.
type scoped struct {
	all    []audit.Binding
	inUnit [][]audit.Binding
	exempt []string
	// unnarrowed counts the rules scoped or exempted by kind that a pin with
	// no kinds left as they are.
	unnarrowed int
}

// scopeBook holds each active and trial rule with a rung 0 config binding to
// each unit (project.Scope.Applies).
func scopeBook(b model.Book, units []unit, pinKinds []string) scoped {
	out := scoped{inUnit: make([][]audit.Binding, len(units))}
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		bs := configBindings(r)
		if len(bs) == 0 {
			continue
		}
		in := false
		for i, u := range units {
			a := u.scope.Applies(r, u.dir, folderGlob)
			switch a.Verdict {
			case project.InScope:
				in = true
				out.inUnit[i] = append(out.inUnit[i], bs...)
			case project.Exempt:
				out.exempt = append(out.exempt, exemptLine(string(r.ID), u.dir, a))
			case project.OutOfScope:
			}
		}
		if in {
			out.all = append(out.all, bs...)
			if len(pinKinds) == 0 && byKind(r) {
				out.unnarrowed++
			}
		}
	}
	return out
}

// configBindings are r's rung 0 (tool, key) bindings that a config is judged
// against: the program's computed keys are not, since the program computes
// them.
func configBindings(r model.Rule) []audit.Binding {
	var out []audit.Binding
	for _, bd := range r.Bindings {
		if bd.Rung != 0 || bd.Tool == "" || bd.Key == "" || bd.Tool == audit.Program && audit.Computed(bd.Key) {
			continue
		}
		out = append(out, audit.Binding{Rule: string(r.ID), Tool: bd.Tool, Key: bd.Key})
	}
	return out
}

// byKind is whether r's scope or one of its exemptions names a kind.
func byKind(r model.Rule) bool {
	if r.Scope != nil && len(r.Scope.Kinds) > 0 {
		return true
	}
	return slices.ContainsFunc(r.Exemptions, func(e model.Exemption) bool { return len(e.Kinds) > 0 })
}

// exemptLine is the line of the Exempt block for a rule an exemption lifts in
// the unit at dir: "go.errors.4: exempt in pkg-lib (kind library): It has no
// main package."
func exemptLine(rule, dir string, a project.Applied) string {
	var why []string
	if a.Kind != "" {
		why = append(why, "kind "+a.Kind)
	}
	if a.Path != "" {
		why = append(why, "path "+a.Path)
	}
	where := dir
	if where == "" {
		where = "the repository's root"
	}
	return rule + ": exempt in " + where + " (" + strings.Join(why, ", ") + "): " + a.By.Reason
}

// kindsLacking is the kinds, in the pin's order, that the book's structure
// does not hold.
func kindsLacking(b model.Book, kinds []string) []string {
	var out []string
	for _, k := range kinds {
		if !slices.ContainsFunc(b.Structure.Kinds, func(pk model.ProgramKind) bool { return pk.Slug == k }) {
			out = append(out, k)
		}
	}
	return out
}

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
// source reads the whole repository, so it is the root's alone. A folder that
// cannot be looked in is a row, and its unit is the root's.
func configGroups(tree port.Tree, l project.Loaded, src audit.Source, units []unit, sc scoped) ([]configGroup, []model.NotChecked) {
	var rows []model.NotChecked
	held := map[string][]audit.Binding{}
	for i, u := range units {
		bs := ofTool(sc.inUnit[i], src.Tool)
		if len(bs) == 0 {
			continue
		}
		dir := ""
		if i > 0 && src.Kind != audit.KindOSFiles {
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

// ofTool is the bindings of bs to tool.
func ofTool(bs []audit.Binding, tool string) []audit.Binding {
	var out []audit.Binding
	for _, b := range bs {
		if b.Tool == tool {
			out = append(out, b)
		}
	}
	return out
}

// governing is the folder of the config of src that governs the unit at dir:
// the nearest file of its names below the pin's folder, "" when there is none.
func governing(tree port.Tree, l project.Loaded, src audit.Source, dir string) (string, error) {
	set, err := project.ConfigSet(tree, l, []project.ToolFiles{{Tool: src.Tool, Files: src.Files}}, dir)
	if err != nil || len(set) == 0 {
		return "", err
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
// findings, its waived findings and the exemption rows it is looked up by
// name paths of the repository's root.
func checkGroup(ctx context.Context, in audit.Input, src audit.Source, g configGroup) audit.Result {
	one := in
	one.Sources, one.Bindings = []audit.Source{src}, g.bindings
	if g.dir != "" {
		sub, err := fs.Sub(in.Repo, g.dir)
		if err != nil {
			return audit.Result{NotChecked: []audit.NotChecked{{Tool: src.Tool, Why: "the folder " + g.dir + " could not be read: " + err.Error()}}}
		}
		one.Repo = sub
		if at := in.ExemptAt; at != nil {
			dir := g.dir
			one.ExemptAt = func(rule, file string) (string, bool) { return at(rule, path.Join(dir, file)) }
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
