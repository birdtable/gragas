package coreapi

// How one entry of a tool's effective config is said in explain and tools in a
// project: the rules that hold it, the sentence of an unmapped or an excluded
// one, and the page and explorer links of its first rule.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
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
