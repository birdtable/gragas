package coreapi

import (
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// ofOtherParts is sc without the bindings, in each unit, of a tool the tools
// table says is for other parts than the unit's and that has no config there
// (configured), so that no file's absence is a finding for it. A config that
// is there is judged as ever. A rule left with no binding in any unit is in a
// row that names and counts it and ends no run. sc.all stays as it is. A unit
// whose own files show one of the tool's parts (signs) is asked as before, and
// a row says which part and file; where that look could not be finished, one
// row says why.
func ofOtherParts(book model.Book, units []unit, sc scoped, sources []audit.Source, configured func(audit.Source, string) bool,
	signs func(int) unitSigns) (scoped, []model.NotChecked) {
	out := sc
	out.inUnit = slices.Clone(sc.inUnit)
	lost := map[string][]string{}
	said := map[string]bool{}
	gone := make([][]audit.Binding, len(units))
	unread := ""
	for i, u := range units {
		unused := func(b audit.Binding) bool {
			at := slices.IndexFunc(sources, func(s audit.Source) bool { return s.Takes(b) })
			return at >= 0 && len(sources[at].Files) > 0 && !sources[at].WholeRepo() &&
				toolUnused(book.ToolParts, b.Tool, u.scope.Parts) && !configured(sources[at], u.dir) &&
				noSign(book.Signs, seenFor(signs(i), &unread), u.dir, book.ToolParts[b.Tool], said)
		}
		out.inUnit[i], gone[i] = splitBindings(sc.inUnit[i], unused)
	}
	// a rule one unit's tool still judges is checked, whatever another unit drops
	for _, taken := range gone {
		for _, b := range taken {
			held := slices.ContainsFunc(out.inUnit, func(kept []audit.Binding) bool {
				return slices.ContainsFunc(kept, func(k audit.Binding) bool { return k.Rule == b.Rule })
			})
			if !held && !slices.Contains(lost[b.Tool], b.Rule) {
				lost[b.Tool] = append(lost[b.Tool], b.Rule)
			}
		}
	}
	strength := map[string]model.Strength{}
	for _, r := range book.Rules {
		strength[string(r.ID)] = r.Strength
	}
	var rows []model.NotChecked
	if unread != "" {
		rows = append(rows, model.NotChecked{Msg: unread + ", so whether a unit shows a part is not known and tools of other parts are asked for as before"})
	}
	for _, line := range slices.Sorted(maps.Keys(said)) {
		rows = append(rows, model.NotChecked{Msg: line})
	}
	for _, b := range sc.all {
		rules := lost[b.Tool]
		if len(rules) == 0 {
			continue
		}
		delete(lost, b.Tool)
		left := &model.RulesLeft{OtherParts: true}
		for _, id := range rules {
			left.Rules = append(left.Rules, model.RuleID(id))
			if strength[id] == model.Must {
				left.MustRules = append(left.MustRules, model.RuleID(id))
			}
		}
		rows = append(rows, model.NotChecked{Tool: b.Tool, Left: left, Msg: b.Tool + ": no tool of these rules is for this project's parts, so they were not checked: " + strings.Join(rules, ", ")})
	}
	return out, rows
}

// splitBindings are the bindings of bound that stay and those out takes.
func splitBindings(bound []audit.Binding, out func(audit.Binding) bool) (kept, gone []audit.Binding) {
	for _, b := range bound {
		if out(b) {
			gone = append(gone, b)
		} else {
			kept = append(kept, b)
		}
	}
	return kept, gone
}

// configIn says whether a config of a source's tool may hold in the folder
// unit: anything listed under one of its names there or above it, a link or a
// folder too, and in another case. A folder that cannot be listed counts as
// holding one, so only a look that came to its end says there is none.
func configIn(repo fs.FS) func(audit.Source, string) bool {
	return func(src audit.Source, unit string) bool {
		for _, name := range slices.Concat(src.Files, src.Beside) {
			for dir := path.Join(".", unit); ; dir = path.Dir(dir) {
				listed, err := fs.ReadDir(repo, path.Join(dir, path.Dir(name)))
				if err != nil && !errors.Is(err, fs.ErrNotExist) {
					return true
				}
				if slices.ContainsFunc(listed, func(e fs.DirEntry) bool { return model.SameName(e.Name(), path.Base(name)) }) {
					return true
				}
				if dir == "." {
					break
				}
			}
		}
		return false
	}
}

// droppedEverywhere are the tools of among that had bindings in a unit of
// before and keep none in any unit of after.
func droppedEverywhere(among map[string]bool, before, after scoped) map[string]bool {
	in := func(s scoped, tool string) bool {
		return slices.ContainsFunc(s.inUnit, func(bs []audit.Binding) bool {
			return slices.ContainsFunc(bs, func(b audit.Binding) bool { return b.Tool == tool })
		})
	}
	out := map[string]bool{}
	for tool := range among {
		out[tool] = in(before, tool) && !in(after, tool)
	}
	return out
}
