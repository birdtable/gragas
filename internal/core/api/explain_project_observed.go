package coreapi

// How one entry of a tool's effective config is said in explain and tools in a
// project: the rules that hold it, the sentence of an unmapped or an excluded
// one, and the page and explorer links of its first rule.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// observed is o as the row says it: with the rules that hold the entry, the
// sentence of an unmapped or an excluded one, and the links of its first rule.
func (r *projectRead) observed(tool string, target model.TargetType, o model.Observation) model.ObservedEntry {
	out := model.ObservedEntry{Tool: tool, Target: target, Key: o.Key, Word: o.Word, Reason: o.Reason, Rules: []model.RuleID{}, Provenance: o.Provenance}
	var dropped []project.IndexBinding
	for _, b := range r.idx.Preset {
		if b.Tool != tool || model.TargetType(b.Target) != target || b.Key != o.Key {
			continue
		}
		if id := model.RuleID(b.Rule); !slices.Contains(out.Rules, id) {
			out.Rules = append(out.Rules, id)
		}
		if b.Excluded {
			dropped = append(dropped, b)
		}
	}
	switch {
	case o.Word == model.ObservedExcluded:
		out.Text = "excluded: " + droppedText(dropped) + "; the effective config does not hold the entry"
	case o.Word == model.ObservedUnmapped && len(dropped) > 0:
		out.Text = "unmapped: no rule explains this entry (" + tool + "); " + droppedText(dropped)
	case o.Word == model.ObservedUnmapped:
		out.Text = "unmapped: no rule explains this entry (" + tool + ")"
	}
	if len(out.Rules) > 0 {
		out.Page, out.Explorer = pageLink(r.idx.DocsURL, out.Rules[0]), model.ExplorerLink(r.idx.ExplorerURL, out.Rules[0])
	}
	return out
}

// droppedText names the overlay and the decision that dropped each rule.
func droppedText(dropped []project.IndexBinding) string {
	var parts []string
	for _, b := range dropped {
		parts = append(parts, fmt.Sprintf("rule %s was dropped by the overlay %s, decision %s", b.Rule, b.Overlay, b.Dropped))
	}
	return strings.Join(parts, "; ")
}

// pageLink is the address of the rule below base, "" where the identity gives
// none: an address is never guessed (S72).
func pageLink(base string, id model.RuleID) string {
	if base == "" {
		return ""
	}
	return fmt.Sprintf("%s/%s", strings.TrimRight(base, "/"), id)
}

// toolRow is tool's row in the unit at dir: its config files and the
// observation of each entry, at each target the release binds it at.
func (r *projectRead) toolRow(ctx context.Context, tool, dir string) model.ProjectTool {
	row := model.ProjectTool{Tool: tool, Files: []string{}, Observations: []model.ObservedEntry{}}
	if r.ask.Readers.Refused != "" {
		row.Unknown = "the tool configs were not read: " + r.ask.Readers.Refused
		return row
	}
	if m, found, err := r.manifestOf(ctx, tool); err != nil {
		row.Unknown = err.Error()
		return row
	} else if found && m.Config != nil && m.Config.RuleFiles != nil {
		return r.ruleFileRow(ctx, row, m, dir)
	}
	files, err := r.configOf(ctx, tool, dir)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
	for _, f := range files {
		row.Files = append(row.Files, f.Path)
	}
	preset, err := r.preset(ctx)
	if err != nil {
		row.Unknown = err.Error()
		return row
	}
	tracked, base := trackedFiles(ctx, r.l.Root, r.ask.OpenHistory), ""
	if len(files) > 0 && path.Dir(files[0].Path) != "." {
		base = path.Dir(files[0].Path)
	}
	for _, target := range r.targetsOf(tool) {
		entries, err := r.entriesOf(ctx, tool, target, files)
		if err != nil {
			row.Unknown = err.Error()
			row.Observations = nil
			return row
		}
		held, err := r.heldWords(ctx, tool, target, entries)
		if err != nil {
			row.Unknown, row.Observations = err.Error(), nil
			return row
		}
		for _, o := range link.Observe(tool, target, entries, preset).Entries {
			if said, ok := held[o.Key]; ok {
				o.Word, o.Reason = said.word, said.reason
			}
			seen := r.observed(tool, target, o)
			r.sayMasked(&seen, tracked, base, o.Key, entries)
			row.Observations = append(row.Observations, seen)
		}
	}
	return row
}

// sayMasked gives seen what it quotes of the config, its reason and its
// exceptions, each masked by the names list and then escaped.
func (r *projectRead) sayMasked(seen *model.ObservedEntry, tracked audit.TrackedFiles, base, key string, entries []plugin.Entry) {
	show := maskedShown(r.names)
	seen.Reason = show(seen.Reason)
	seen.Except = exceptLines(tracked, base, key, entries, show)
}
