package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// lockedTools are the tools the pinned release holds a plugin for, by the
// folders of its own list, plugins/<tool>/<version>/, which its fingerprint
// holds; never by what is installed. A release folder holds each locked plugin
// that writes a preset, so a locked plugin with none is not seen here. A
// harness's plugin is of no tool and says nothing of any, so it is passed over;
// one whose manifest cannot be read counts as its folder's tool. nil says it is
// not known: there is no pinned release, or it lists no tool's plugin at all.
func lockedTools(tree port.Tree, got *pinnedRelease) map[string]bool {
	if got == nil {
		return nil
	}
	var out map[string]bool
	for _, e := range got.held.List.Files {
		steps := strings.Split(e.Path, "/")
		if len(steps) != 4 || steps[0] != folderPlugins || steps[3] != pluginbundle.ManifestFile {
			continue
		}
		if m, err := releasedTool(tree, got.held, steps[1], steps[2]); err == nil && m == nil {
			continue
		}
		if out == nil {
			out = map[string]bool{}
		}
		out[steps[1]] = true
	}
	return out
}

// leftTools is rows with the row of each tool that nothing in the project can
// check turned into one that is named and counted and ends no run: it holds
// the tool's rules and which of them are a must, and no Bindings. A tool stays
// as it was where a reader is held for it (a source of sources that is not of
// a tool with no config), where the release holds a plugin for it (locked) or
// one is installed (bound), and where one of its bindings is at rung 0, the
// rung that ended the run before. With locked nil every row stays.
func leftTools(book model.Book, bs []audit.Binding, sources []audit.Source, locked map[string]bool, bound map[string]plugin.Tool, rows []model.NotChecked) []model.NotChecked {
	if locked == nil {
		return rows
	}
	rules := make(map[model.RuleID]model.Rule, len(book.Rules))
	for _, r := range book.Rules {
		rules[r.ID] = r
	}
	for i := range rows {
		row := &rows[i]
		_, installed := bound[row.Tool]
		reads := func(s audit.Source) bool { return s.Tool == row.Tool && s.Kind != audit.KindNoConfig }
		if row.Contract || row.Bindings == 0 || locked[row.Tool] || installed || slices.ContainsFunc(sources, reads) {
			continue
		}
		left, first := &model.RulesLeft{}, false
		var words []string
		for _, b := range bs {
			id := model.RuleID(b.Rule)
			if b.Tool != row.Tool || slices.Contains(left.Rules, id) {
				continue
			}
			r := rules[id]
			first = first || slices.ContainsFunc(r.Bindings, func(bd model.Binding) bool { return bd.Tool == row.Tool && bd.Rung == 0 })
			if r.Strength == model.Must {
				left.MustRules = append(left.MustRules, id)
			}
			left.Rules, words = append(left.Rules, id), append(words, b.Rule)
		}
		if !first {
			*row = model.NotChecked{Tool: row.Tool, Left: left, Msg: row.Tool + ": no reader of it is held and the release holds no plugin for it, so these rules were not checked: " + strings.Join(words, ", ")}
		}
	}
	return rows
}

// saidLeft is a copy of left, each rule as say gives it; nil for nil.
func saidLeft(left *model.RulesLeft, say func(string) string) *model.RulesLeft {
	if left == nil {
		return nil
	}
	said := func(ids []model.RuleID) []model.RuleID {
		out := slices.Clone(ids)
		for i := range out {
			out[i] = model.RuleID(say(string(out[i])))
		}
		return out
	}
	return &model.RulesLeft{Rules: said(left.Rules), MustRules: said(left.MustRules), OtherParts: left.OtherParts}
}

// auditRows are the rows of what the audit could not check, each with how many
// of bs are bound to its tool. Where the packages a tool loads are not
// installed, the row says to install them and names the must rules of the tool:
// where it has several configs, those of the config the row is of, and where
// that is, since another config may hold them.
func auditRows(bs []audit.Binding, open []audit.NotChecked, must func(tool string) []model.RuleID) []model.NotChecked {
	rows := make([]model.NotChecked, 0, len(open))
	for _, n := range open {
		row := model.NotChecked{Tool: n.Tool, Bindings: countOf(bs, n.Tool), Msg: ConfigNotChecked(n).String(), Untracked: n.Untracked}
		if n.Unrun {
			row.Cause, row.Refused = model.CausePlugin, n.Refused
		}
		if n.Uninstalled {
			row.Cause, row.Msg = model.CauseBuild, installThem(row.Msg, must(n.Tool), n.At)
		}
		rows = append(rows, row)
	}
	return rows
}

// installThem is msg, the row of a tool whose packages are not installed, with
// its end: the step, where msg does not say it, then notJudgedIDs over the must rules of the tool; where the row is
// of the config at, over those it is held to, and with where it is.
func installThem(msg string, must []model.RuleID, at *model.ConfigAt) string {
	ids, where := must, ""
	if at != nil {
		ids = slices.DeleteFunc(slices.Clone(must), func(id model.RuleID) bool { return !slices.Contains(at.Rules, id) })
		where = " by the config at " + folderOrRoot(at.Dir)
	}
	if !strings.Contains(msg, installIn) {
		msg += "; install the project's packages"
	}
	return msg + notJudgedIDs(where, ids)
}

// notJudgedIDs is the end of a row that names ids as not judged, with where
// that is, "" for the whole project; "" for none.
func notJudgedIDs(where string, ids []model.RuleID) string {
	if len(ids) == 0 {
		return ""
	}
	words := make([]string, len(ids))
	for i, id := range ids {
		words[i] = string(id)
	}
	return "; not judged" + where + ": " + strings.Join(words, ", ")
}
