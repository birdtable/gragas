package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// unserved is whether bd is at a target that its tool's plugin does not serve,
// so that no release ships it and no project is held to it. Of a tool whose
// plugin is not known here nothing is said: it is false.
func (p pluginTools) unserved(bd model.Binding) bool {
	m, ok := p.bound[bd.Tool]
	return ok && !servedAt(m.Targets, bd)
}

// shipped is r without each binding that is unserved.
func (p pluginTools) shipped(r model.Rule) model.Rule {
	r.Bindings = slices.DeleteFunc(slices.Clone(r.Bindings), p.unserved)
	return r
}

// servedFor is whether bd, a binding of b's tool, is at a target that the plugin
// b names serves, or b names none.
func servedFor(b audit.Binding, bd model.Binding) bool {
	return b.Plugin == nil || servedAt(b.Plugin.Targets, bd)
}

// servedOf is bs without each binding that its rule has only at targets that
// are unserved. One at a served target too is kept, and each kept one names
// its tool's plugin, where that is known.
func (p pluginTools) servedOf(bs []audit.Binding) []audit.Binding {
	out := slices.Clone(bs)
	for i, b := range out {
		if m, ok := p.bound[b.Tool]; ok {
			out[i].Plugin = &m
		}
	}
	return slices.DeleteFunc(out, func(b audit.Binding) bool {
		found, served := false, false
		for _, r := range p.book.Rules {
			if string(r.ID) != b.Rule {
				continue
			}
			for _, bd := range r.Bindings {
				if bd.Rung < model.MaxRung && bd.Tool == b.Tool && bd.Key == b.Key {
					found, served = true, served || !p.unserved(bd)
				}
			}
		}
		return found && !served
	})
}

// unservedRules are the must rules in force whose every binding below the last
// rung is unserved, and that nothing else judged. Those that a row or a skip of
// the whole project stands for are exempt.
func unservedRules(book model.Book, inPlay []audit.Binding, by pluginTools, out model.ProjectCheck, held heldOff) (found []unjudgedRule, exempt []string) {
	for _, id := range mustHeldBy(book, inPlay, toolsInPlay(inPlay), held.skipped) {
		at := by.onlyUnserved(book, id)
		if len(at) == 0 || held.judged(id, out) {
			continue
		}
		var ok bool
		if exempt, ok = cleared(exempt, id, held.clears); ok {
			continue
		}
		bind := "take a release that binds it"
		if slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return r.ID == id && r.Own }) {
			bind = "bind it in the project's own rule"
		}
		found = append(found, unjudgedRule{id, "is bound only where no plugin of its tool serves it: " + strings.Join(at, ", "),
			bind + " at a target its tool's plugin serves, or add a skip of the rule for the whole project"})
	}
	return found, exempt
}

// onlyUnserved are the tools and targets the rule is bound at, each once, where
// all of them are unserved; none where one is served or not known.
func (p pluginTools) onlyUnserved(book model.Book, id model.RuleID) []string {
	var at []string
	for _, r := range book.Rules {
		if r.ID != id {
			continue
		}
		for _, bd := range r.Bindings {
			if bd.Rung >= model.MaxRung {
				continue
			}
			if !p.unserved(bd) {
				return nil
			}
			at = addNew(at, []string{bd.Tool + " at " + string(bd.Target)})
		}
	}
	return at
}
