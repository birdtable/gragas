package coreapi

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// uncompared counts the active and trial rules in scope in a unit that are
// bound to a tool: how many, how many of them no config was compared with,
// and those by tool. undecided is that such a rule could not be decided.
type uncompared struct {
	bound, not int
	undecided  bool
	byTool     map[string]int
}

// uncomparedRules counts b's rules in units. A binding of gragas's own, or one
// at the review rung, binds no tool here. A rule is compared only where each of
// its bindings to a tool is one a config is judged against (configBindings), at
// any rung below review; else it
// counts once, and under each tool that has a binding that is not. by says
// which bindings no release ships.
func uncomparedRules(b model.Book, units []unit, by pluginTools) uncompared {
	out := uncompared{byTool: map[string]int{}}
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		bound, tools := toolsNotCompared(r, by)
		if !bound {
			continue
		}
		if !slices.ContainsFunc(units, func(u unit) bool {
			a := u.scope.Applies(r)
			return a.Verdict == project.InScope && u.holds(a)
		}) {
			out.undecided = out.undecided || slices.ContainsFunc(units, func(u unit) bool {
				return u.scope.Applies(r).Verdict == project.Undecided
			})
			continue
		}
		out.bound++
		if len(tools) == 0 {
			continue
		}
		out.not++
		for _, t := range tools {
			out.byTool[t]++
		}
	}
	return out
}

// toolsNotCompared is whether r is bound to a tool at all, and the tools, each
// once, that have a binding of r no config is compared with: one that is
// unserved is none, but where r has its key at a served target too.
func toolsNotCompared(r model.Rule, by pluginTools) (bound bool, tools []string) {
	compared := configBindings(by.shipped(r))
	for _, bd := range r.Bindings {
		if bd.Tool == "" || bd.Tool == audit.Program || bd.Rung == model.MaxRung {
			continue
		}
		bound = true
		// a binding with no key is not among them
		looked := bd.Rung < model.MaxRung && slices.ContainsFunc(compared, func(c audit.Binding) bool { return c.Tool == bd.Tool && c.Key == bd.Key })
		if !looked && !slices.Contains(tools, bd.Tool) {
			tools = append(tools, bd.Tool)
		}
	}
	return bound, tools
}

// toolRuleRows are the lines that name no tool and say what of the rules bound
// to a tool was compared: that no rule is bound at all, or how many were not
// compared.
func toolRuleRows(b model.Book, units []unit, by pluginTools, compared []audit.Binding, parts []string) []model.NotChecked {
	others := uncomparedRules(b, units, by)
	switch row := others.row(); {
	case row != "":
		return []model.NotChecked{{Msg: row}}
	case len(compared) == 0 && others.bound == 0 && !others.undecided:
		return []model.NotChecked{{Msg: noneBinds(parts) + " binds a tool, so no tool config was judged"}}
	}
	return nil
}

// row is the line that says how many were not compared, "" when all were.
func (u uncompared) row() string {
	if u.not == 0 {
		return ""
	}
	tools := slices.Sorted(maps.Keys(u.byTool))
	slices.SortStableFunc(tools, func(a, b string) int { return u.byTool[b] - u.byTool[a] })
	counts, sum := make([]string, len(tools)), 0
	for i, t := range tools {
		counts[i], sum = fmt.Sprintf("%s %d", t, u.byTool[t]), sum+u.byTool[t]
	}
	by := strings.Join(counts, ", ")
	if sum > u.not {
		by += "; some by more than one tool"
	}
	rules, was, them, their := "rules", "were", "them", "their rules"
	if u.bound == 1 {
		rules = "rule"
	}
	if u.not == 1 {
		was, them, their = "was", "it", "its rule"
	}
	return fmt.Sprintf("tool rules: %d of the %d %s bound to a tool %s not compared with this project's own config (%s). "+
		"A tool holds %s only where its config or its command names the files gragas placed and leaves %s on, and this count doesn't say whether it does",
		u.not, u.bound, rules, was, by, them, their)
}
