package coreapi

// The names list over what check below a pin prints. Every form (the screen,
// --json and --sarif) takes MaskedProject's copy: the run's own result keeps
// the true text, so that two values that read the same once masked were still
// judged as two.

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// MaskedProject is p with each login, with a names list or with none, and each
// listed name hidden in every string that a project, its files or a plugin can
// have written. The lists it changes are copies. A place that holds a login is
// hidden whole. A masked file path names no file, which is meant. A line to type
// that hiding would change is left out: half a line is no line to type.
// Unmatched, Nested and Wiring stay true: they are counted or printed in no
// form, and whoever prints one masks it here first.
func MaskedProject(p model.ProjectCheck) model.ProjectCheck {
	say := sayNoLogin
	if p.Names != nil {
		say = loginsThen(p.Names.Mask)
	}
	text := func(all ...*string) {
		for _, s := range all {
			*s = say(*s)
		}
	}
	p.Findings = saidFindings(p.Findings, say)
	p.Exempt, p.Claimed = slices.Clone(p.Exempt), slices.Clone(p.Claimed)
	p.NotChecked, p.Own, p.ProjectChecks = slices.Clone(p.NotChecked), slices.Clone(p.Own), slices.Clone(p.ProjectChecks)
	p.Recorded = slices.Clone(p.Recorded)
	p.Suppressed = slices.Clone(p.Suppressed)
	for i := range p.Suppressed {
		p.Suppressed[i].Rule = model.RuleID(say(string(p.Suppressed[i].Rule)))
	}
	p.PrivateRulebooks = slices.Clone(p.PrivateRulebooks)
	for i := range p.PrivateRulebooks {
		text(&p.PrivateRulebooks[i].Rulebook)
	}
	p.Given, p.FileSets = slices.Clone(p.Given), slices.Clone(p.FileSets)
	p.RunShown = slices.Clone(p.RunShown)
	for i := range p.RunShown {
		text(&p.RunShown[i])
	}
	for i := range p.Exempt {
		text(&p.Exempt[i])
	}
	for i := range p.Claimed {
		text(&p.Claimed[i])
	}
	p.Unread = slices.Clone(p.Unread)
	for i := range p.Unread {
		p.Unread[i] = model.RuleID(say(string(p.Unread[i])))
	}
	for i := range p.Given {
		text(&p.Given[i])
	}
	for i := range p.FileSets {
		text(&p.FileSets[i].Rule, &p.FileSets[i].In)
	}
	maskNotChecked(p.NotChecked, say)
	// a run's list is a *format.Names, and a value is read as JSON by it
	list, isList := p.Names.(*format.Names)
	for i := range p.Own {
		e := &p.Own[i]
		if p.Names != nil && !isList {
			text(&e.Value, &e.Options)
		} else {
			e.Value, e.Options = maskedValue(list, e.Value), maskedValue(list, e.Options)
		}
		e.File = copyPath(e.File)
		text(&e.File, &e.Tool, &e.Key, &e.Severity, &e.Msg)
	}
	for i := range p.ProjectChecks {
		r := &p.ProjectChecks[i]
		r.File = copyPath(r.File)
		text(&r.Rule, &r.Command, &r.File, &r.Name, &r.Why)
	}
	for i := range p.Recorded {
		r := &p.Recorded[i]
		text(&r.Rule, &r.Run)
		r.Why, r.Own = maskedAll(r.Why, say), maskedAll(r.Own, say)
	}
	text(&p.PinRulebook, &p.PinVersion)
	p.Listed = maskedListed(p.Listed, say)
	return p
}

// maskNotChecked hides in rows, which the caller owns, what say does not let
// be said.
func maskNotChecked(rows []model.NotChecked, say func(string) string) {
	for i := range rows {
		r := &rows[i]
		r.Tool, r.Msg = say(r.Tool), say(r.Msg)
		// A line to type with a name hidden in it runs nothing: it is left out,
		// and the line the cause has of its own is said.
		if say(r.Next) != r.Next {
			r.Next = ""
		}
		r.Left = saidLeft(r.Left, say)
		// it goes into a line to type, so it too is left out whole
		if say(r.Untracked) != r.Untracked {
			r.Untracked = ""
		}
	}
}

// maskedListed is the rows of --list, each string of them as say lets it be
// said, in lists of its own.
func maskedListed(rows []model.ListedRule, say func(string) string) []model.ListedRule {
	out := slices.Clone(rows)
	for i := range out {
		r := &out[i]
		r.Rule, r.From, r.Why = model.RuleID(say(string(r.Rule))), say(r.From), say(r.Why)
		r.NoTool = model.Shown(say(r.NoTool))
		r.Differences = maskedDifferences(r.Differences, say)
		r.Now, r.Was = maskedStanding(r.Now, say), maskedStanding(r.Was, say)
	}
	return out
}

func maskedStanding(at *model.RuleStanding, say func(string) string) *model.RuleStanding {
	if at == nil {
		return nil
	}
	out := *at
	out.From, out.Differences = say(out.From), maskedDifferences(out.Differences, say)
	return &out
}

func maskedDifferences(all []model.RuleDifference, say func(string) string) []model.RuleDifference {
	out := slices.Clone(all)
	for i := range out {
		d := &out[i]
		// the kind is one of gragas's own words, which no names list hides
		d.Kind = sayNoLogin(d.Kind)
		d.Path, d.Reason, d.Owner = say(d.Path), say(d.Reason), say(d.Owner)
		d.ApprovedBy, d.Until, d.Value = say(d.ApprovedBy), say(d.Until), say(d.Value)
		d.Package, d.Lifted = say(d.Package), say(d.Lifted)
	}
	return out
}

// maskedAll is each text of all as say lets it be said, in a list of its own.
func maskedAll(all []string, say func(string) string) []string {
	out := slices.Clone(all)
	for i := range out {
		out[i] = say(out[i])
	}
	return out
}

// maskedValue is the canonical JSON held with each login and each listed name
// hidden in its strings and member names, at every depth. Both are found in the
// string a value holds, not in its escaped text. The whole gives way to the mask
// where hiding would make two member names one, or where held is no JSON.
func maskedValue(names *format.Names, held string) string {
	if held == "" {
		return held
	}
	out, err := saidJSON([]byte(held), loginsThen(names.Mask), names.Mask)
	if err != nil {
		return format.MaskedName
	}
	return strings.TrimSuffix(string(out), "\n")
}
