package coreapi

import (
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// loginsThen is the mask of a text a finding, a row or a note says: each login
// is hidden first (sayNoLogin), on the words as they were read, and then what
// mask hides. A caller that escapes or cuts a text asks this before it does.
func loginsThen(mask func(string) string) func(string) string {
	return func(text string) string { return mask(sayNoLogin(text)) }
}

// textSaid is text without its logins, and then without the names of the list.
func textSaid(names *format.Names, text string) string {
	said, _ := saidHiding(names, text)
	return said
}

// saidHiding is textSaid, and whether it hid anything.
func saidHiding(names *format.Names, text string) (string, bool) {
	said := loginsThen(names.Mask)(text)
	return said, said != text
}

// saidWhole is f as say lets each of its words be said. Its place is hidden
// whole where it holds a login.
func saidWhole(f model.Finding, say func(string) string) model.Finding {
	f.File = say(copyPath(f.File))
	f.Entity, f.Msg, f.Fix = say(f.Entity), say(f.Msg), say(f.Fix)
	return f
}

// saidFinding is f, of a gate or a proof, as saidWhole says it.
func saidFinding(f model.GateFinding, say func(string) string) model.GateFinding {
	// the id a file cites that no rule has is the file's own words
	f.Rule = model.RuleID(say(string(f.Rule)))
	f.Finding = saidWhole(f.Finding, say)
	return f
}

// saidFindings are copies of found, each as say lets it be said.
func saidFindings(found []model.GateFinding, say func(string) string) []model.GateFinding {
	if found == nil {
		return nil
	}
	out := make([]model.GateFinding, len(found))
	for i, f := range found {
		out[i] = saidFinding(f, say)
	}
	return out
}

// said is p with the logins hidden in what a tool's find, a plugin, the pairs or
// the grid's judge said. The caller hides the listed names.
func (p Proved) said() Proved {
	p.Why, p.Findings = sayNoLogin(p.Why), saidFindings(p.Findings, sayNoLogin)
	p.PairFindings, p.Unconfigured = slices.Clone(p.PairFindings), slices.Clone(p.Unconfigured)
	for _, list := range [][]string{p.PairFindings, p.Unconfigured} {
		for i := range list {
			list[i] = sayNoLogin(list[i])
		}
	}
	p.Missing = maps.Clone(p.Missing)
	for tool, why := range p.Missing {
		p.Missing[tool] = sayNoLogin(why)
	}
	return p
}
