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
// is there is judged as ever. A tool nothing here reads has no config to look
// for, and goes by its parts alone. A rule left with no binding in any unit is in a
// row that names and counts it and ends no run. sc.all stays as it is. A unit
// whose own files show one of the tool's parts (signs) is asked as before, and
// a row says which part and file; where that look could not be finished, one
// row says why.
func ofOtherParts(book model.Book, units []unit, sc scoped, sources []audit.Source, look partsLook) (scoped, []model.NotChecked) {
	out := sc
	out.inUnit = slices.Clone(sc.inUnit)
	lost := map[string][]string{}
	said := map[string]bool{}
	gone := make([][]audit.Binding, len(units))
	unread := ""
	for i, u := range units {
		unused := func(b audit.Binding) bool {
			return toolUnused(book.ToolParts, b.Tool, u.scope.Parts) && unconfigured(b, sources, look, u.dir) &&
				noSign(book.Signs, seenFor(look.signs(i), &unread), u.dir, book.ToolParts[b.Tool], said)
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
		rows = append(rows, model.NotChecked{Msg: partsUnread(unread)})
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

// partsUnread is the row of a look for the parts' signs that ended early, for
// the reason unread.
func partsUnread(unread string) string {
	return unread + ", so whether a unit shows a part is not known and tools of other parts are asked for as before"
}

// askedOf is bs without the tools gone says are of no unit's parts.
func askedOf(bs []audit.Binding, gone map[string]bool) []audit.Binding {
	return slices.DeleteFunc(slices.Clone(bs), func(b audit.Binding) bool { return gone[b.Tool] })
}

// askedNowhere is rows without those that ask for a tool gone says is of no
// unit's parts; its counted row is ofOtherParts'.
func askedNowhere(rows []model.NotChecked, gone map[string]bool) []model.NotChecked {
	return slices.DeleteFunc(rows, func(n model.NotChecked) bool {
		if n.Left != nil {
			return !n.Left.OtherParts && gone[n.Tool]
		}
		return n.Bindings > 0 && gone[n.Tool]
	})
}

// everyTool are the tools sc binds in any unit.
func everyTool(sc scoped) map[string]bool {
	out := map[string]bool{}
	for _, b := range sc.all {
		out[b.Tool] = true
	}
	return out
}

// noPluginOf says of a tool that the release holds no plugin for it and none
// is installed. Where what the release holds is not known, it says so of none.
func noPluginOf(locked map[string]bool, installed func(string) bool) func(string) bool {
	return func(tool string) bool {
		return locked != nil && !locked[tool] && !installed(tool)
	}
}

// installed says whether a plugin of tool is installed, opened or not. Where one
// did not open and its tool cannot be read, it may be any tool's.
func (p pluginTools) installed(tool string) bool {
	if _, opened := p.bound[tool]; opened || p.unopened == nil {
		return opened
	}
	tools, unnamed := p.unopened()
	return unnamed || tools[tool]
}

// partsLook is what ofOtherParts looks at in the project and the release.
type partsLook struct {
	// configured says whether a config of a source's tool may hold in a folder
	configured func(audit.Source, string) bool
	noPlugin   func(tool string) bool
	// signs is what the files of the unit at an index show
	signs func(int) unitSigns
}

// unconfigured says whether nothing in the folder dir asks for b: its reader
// finds no config there, or nothing reads its tool at all. A tool with a
// reader that names no file, or that takes another key, is asked as before.
func unconfigured(b audit.Binding, sources []audit.Source, look partsLook, dir string) bool {
	if at := slices.IndexFunc(sources, func(s audit.Source) bool { return s.Takes(b) }); at >= 0 {
		src := sources[at]
		return len(src.Files) > 0 && !src.WholeRepo() && !look.configured(src, dir)
	}
	return look.noPlugin(b.Tool) && !audit.ByContract(b) &&
		!slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Tool == b.Tool })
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
