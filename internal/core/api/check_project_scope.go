package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// scoped is what the units make of the book: the bindings of the rules in
// scope in at least one unit, in the book's order (the project's bindings),
// the bindings in scope in each unit, and a line for each rule an exemption
// lifts in a unit.
type scoped struct {
	// by judges the tools read by their plugin.
	by     pluginTools
	all    []audit.Binding
	inUnit [][]audit.Binding
	exempt []string
	// unnarrowed counts the rules scoped or exempted by kind that a pin with
	// no kinds left as they are.
	unnarrowed int
	read       *heldInputs
	// shared is the run of the plugin reads, ended once the configs are
	// judged.
	shared *sharedRead
}

// scopeBook holds each active and trial rule with a config binding below the review rung to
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

// unitKinds is the kinds the units declare, each once, in the units' order.
func unitKinds(units []unit) []string {
	var out []string
	for _, u := range units {
		for _, k := range u.scope.Kinds {
			if !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}

// unitVerdicts is what the book makes of a rule in the unit of a file, a
// slash path from the repository's root: the unit is the deepest whose
// folder holds the file, and a file of no unit, or a rule the book does not
// hold, is judged, as the whole repository was before units.
func unitVerdicts(b model.Book, units []unit) func(rule, file string) audit.Unit {
	rules := map[string]model.Rule{}
	for _, r := range b.Rules {
		rules[string(r.ID)] = r
	}
	return func(rule, file string) audit.Unit {
		r, ok := rules[rule]
		at := deepestUnit(units, file)
		if !ok || at < 0 {
			return audit.UnitJudged
		}
		switch units[at].scope.Applies(r, units[at].dir, folderGlob).Verdict {
		case project.Exempt:
			return audit.UnitLifted
		case project.OutOfScope:
			return audit.UnitOutside
		case project.InScope:
		}
		return audit.UnitJudged
	}
}

// unitKindsAt is the kinds the deepest unit whose folder holds a file, a
// slash path from the repository's root, declares: none for a file of no
// unit.
func unitKindsAt(units []unit) func(file string) []string {
	return func(file string) []string {
		if at := deepestUnit(units, file); at >= 0 {
			return units[at].scope.Kinds
		}
		return nil
	}
}

// deepestUnit is the index of the deepest unit whose folder holds file, or -1.
func deepestUnit(units []unit, file string) int {
	at := -1
	for i, u := range units {
		if (u.dir == "" || strings.HasPrefix(file, u.dir+"/")) && (at < 0 || len(u.dir) > len(units[at].dir)) {
			at = i
		}
	}
	return at
}

// configBindings are r's (tool, key) bindings below the review rung that a config is judged
// against: the program's own keys are not, since it computes them or a
// recorded run shows them.
func configBindings(r model.Rule) []audit.Binding {
	var out []audit.Binding
	for _, bd := range r.Bindings {
		if bd.Rung >= model.MaxRung || bd.Tool == "" || bd.Key == "" || bd.Tool == audit.Program && audit.Computed(bd.Key) || proof.IsRecorded(bd) {
			continue
		}
		out = append(out, audit.Binding{Rule: string(r.ID), Tool: bd.Tool, Key: bd.Key, Off: bd.Severity == model.SeverityOff, Reason: bd.Reason, Owner: ownerPlace(bd.Owner)})
	}
	return out
}

// ownerPlace is the place o lets a project name, "" for none.
func ownerPlace(o *model.BindingOwner) string {
	if o == nil {
		return ""
	}
	return o.Filled().Place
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
