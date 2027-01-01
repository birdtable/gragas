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
	by pluginTools
	// judges, when set, are the weighing of the other tools' configs of a
	// folder, counted from the repository's root.
	judges func(folder string) (audit.Weigh, audit.Against)
	all    []audit.Binding
	inUnit [][]audit.Binding
	exempt []string
	// undecided are, for each unit, the rules whose answer turns on a kind the
	// unit does not declare: none of them is judged there.
	undecided [][]string
	read      *heldInputs
	// shared is the run of the plugin reads, ended once the configs are
	// judged.
	shared *sharedRead
}

// scopeBook holds each active and trial rule with a config binding below the review rung to
// each unit (project.Scope.Applies) whose files its globs leave it one of.
func scopeBook(b model.Book, units []unit) scoped {
	out := scoped{inUnit: make([][]audit.Binding, len(units)), undecided: make([][]string, len(units))}
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		out.add(r, units)
	}
	return out
}

// add holds the rule r to each of units.
func (out *scoped) add(r model.Rule, units []unit) {
	bs := configBindings(r)
	in := false
	for i, u := range units {
		a := u.scope.Applies(r)
		if a.Verdict == project.Undecided {
			out.undecided[i] = append(out.undecided[i], string(r.ID))
			continue
		}
		if len(bs) == 0 {
			continue
		}
		switch a.Verdict {
		case project.InScope:
			if u.holds(a) {
				in = true
				out.inUnit[i] = append(out.inUnit[i], bs...)
			}
			out.exceptLines(string(r.ID), a.Except)
		case project.Exempt:
			out.exempt = append(out.exempt, exemptLine(string(r.ID), u.dir, a))
		case project.OutOfScope, project.Undecided, project.LeftOut, project.NotTaken, project.Tie:
		}
	}
	if in {
		out.all = append(out.all, bs...)
	}
}

// exceptLines says, once each, the files an exemption takes away from a rule.
func (out *scoped) exceptLines(rule string, except []model.Exemption) {
	for _, e := range except {
		line := rule + ": exempt in the files " + strings.Join(e.Paths, ", ") + ": " + e.Reason
		if !slices.Contains(out.exempt, line) {
			out.exempt = append(out.exempt, line)
		}
	}
}

// holds is whether u's config is asked to hold a rule answered a: one the pin
// takes in u, with no globs, or one that reaches a file of u.
func (u unit) holds(a project.Applied) bool {
	if u.files != nil && !a.TakenAt(u.dir, u.files) {
		return false
	}
	if u.files == nil || len(a.Files) == 0 && len(a.Except) == 0 {
		return true
	}
	return slices.ContainsFunc(u.files, func(f string) bool { return a.File(f, project.InFolder(u.root, folderGlob)) == project.InScope })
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
		switch units[at].scope.Applies(r).File(file, project.InFolder(units[at].root, folderGlob)) {
		case project.Exempt:
			return audit.UnitLifted
		case project.OutOfScope, project.Undecided, project.LeftOut, project.NotTaken, project.Tie:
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
		out = append(out, audit.Binding{Rule: string(r.ID), Tool: bd.Tool, Key: bd.Key, Off: bd.Severity == model.SeverityOff, Reason: bd.Reason, Owner: ownerPlace(bd.Owner), Soft: softRule(r)})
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

// exemptLine is the line of the Exempt block for a rule an exemption lifts in
// the unit at dir: "go.errors.4: exempt in pkg-lib (kind library): It has no
// main package."
func exemptLine(rule, dir string, a project.Applied) string {
	var why []string
	switch len(a.Kinds) {
	case 0:
	case 1:
		why = append(why, "kind "+a.Kinds[0])
	default:
		why = append(why, "kinds "+strings.Join(a.Kinds, " and "))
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
