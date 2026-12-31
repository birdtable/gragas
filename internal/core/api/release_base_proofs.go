package coreapi

// A rule of a base that binds a check of the base: a release over the base
// runs none of its code (docs/spec.md S4). The binding stands as the direct
// base's release has it, and no line or rule of the rulebook changes or adds
// one.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// binds is whether b names a check taken from the base.
func (c takenCode) binds(b model.Binding) bool {
	return slices.ContainsFunc(c.rows, func(r model.CheckerRecord) bool { return r.Name == b.Checker })
}

// untouched refuses what the rulebook does to a check of the base: a value of
// diffs that changes a binding of kept on one, and a binding of its own on
// one, own being the names its own lines bind.
func (c takenCode) untouched(kept []model.Rule, diffs []project.BaseDifference, own map[string]bool) error {
	const why = " a release over a base runs none of the base's code, so it can prove neither: take that out, and bind an own check instead"
	for _, r := range c.rows {
		if own[r.Name] {
			return fmt.Errorf("%s: the rulebook binds the check %s of its base on a line of its own.%s", format.RulebookFile, model.ShownApart(r.Name), why)
		}
	}
	for _, d := range diffs {
		if d.Kind != project.DiffValue {
			continue
		}
		for _, r := range kept {
			if r.ID == d.Rule && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return b.Tool == d.Tool && b.Key == d.Key && c.binds(b) }) {
				return fmt.Errorf("%s: %s changes a value of %s, which binds a check of the base.%s", format.RulebookFile, model.ShownApart(string(d.Rule)), model.ShownApart(d.Key), why)
			}
		}
	}
	return nil
}

// standing is cells with those of each binding of book on a check of the base
// as the base's release has them in its proof grid, and no other: what the
// base proved is proven, and what it didn't is not. A check the base holds as
// its own was judged there by the base's tested set, which the rulebook's set
// replaces: its bindings get a cell not run for each version that set names
// and the base has no cell for, and no cell where the set doesn't name the
// tool. One the base took from below holds such cells already.
func (c takenCode) standing(book model.Book, cells []model.Cell) []model.Cell {
	taken := map[string]bool{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if c.binds(b) {
				taken[proof.BindingText(b.Ref(r.ID))] = true
			}
		}
	}
	out := slices.DeleteFunc(slices.Clone(cells), func(x model.Cell) bool { return taken[x.Binding] })
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if c.binds(b) {
				out = append(out, c.asTheBase(r.ID, b)...)
			}
		}
	}
	return out
}

// asTheBase are the cells of the binding b of the rule id, a check of the base,
// as the direct base's release judges it.
func (c takenCode) asTheBase(id model.RuleID, b model.Binding) []model.Cell {
	text := proof.BindingText(b.Ref(id))
	var out []model.Cell
	for _, x := range c.cells {
		if x.Binding == text {
			out = append(out, x)
		}
	}
	if !c.direct[b.Checker] || b.Rung >= model.MaxRung || !c.tested.NamesTools() {
		return out
	}
	named := false
	for _, v := range c.tested.Tools {
		if v.Name != b.Tool {
			continue
		}
		named = true
		if !slices.ContainsFunc(out, func(x model.Cell) bool { return x.ToolVersion == v.Version }) {
			out = append(out, model.Cell{Binding: text, Tool: b.Tool, ToolVersion: v.Version, Rung: int(b.Rung),
				Result: model.TruthNotRun, Reason: model.ReasonNoPair, Level: model.RunPair})
		}
	}
	if !named {
		return nil
	}
	return out
}

// said names the release the proof of the bindings on checks of the base is
// from, one line, and none where book has no such binding with a proof there.
func (c takenCode) said(book model.Book) []project.Said {
	n := 0
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			if c.binds(b) && slices.ContainsFunc(c.cells, func(x model.Cell) bool { return x.Binding == proof.BindingText(b.Ref(r.ID)) }) {
				n++
			}
		}
	}
	if n == 0 {
		return nil
	}
	line := fmt.Sprintf("bindings on checks of the base: %d, their proof taken from release %s of %s, since no code of a base runs here", n, model.ShownApart(c.at.Version), model.ShownApart(c.at.Name))
	return []project.Said{func(say func(string) string) string { return say(line) }}
}
