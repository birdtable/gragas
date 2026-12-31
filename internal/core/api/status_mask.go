package coreapi

// The logins and the listed names in what status in a project answers, hidden in
// a copy when the answer is whole, as in explain's and tools'.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// maskedStatus is s with each login, with a list or with none, and each listed
// name hidden in the pin's words, the tools
// and versions found, the state file's reasons, the warnings and what was not
// checked. The project's own checks were masked where they
// were made, before they were escaped. What the rulebook says of its rules stays
// as it is, but why no tool can judge one, which is masked and escaped.
func maskedStatus(s model.ProjectStatus, names *format.Names) model.ProjectStatus {
	say := loginsThen(names.Mask)
	s.Pin, s.Rulebook = say(s.Pin), say(s.Rulebook)
	s.Release, s.LastFetch = maskedTold(s.Release, say), maskedTold(s.LastFetch, say)
	s.Parts, s.Kinds = maskedEach(s.Parts, say), maskedEach(s.Kinds, say)
	s.NotChecked = maskedEach(s.NotChecked, say)
	s.Tools, s.Warnings = slices.Clone(s.Tools), slices.Clone(s.Warnings)
	for i := range s.Tools {
		t := &s.Tools[i]
		t.Name, t.Tested, t.Found = say(t.Name), maskedEach(t.Tested, say), maskedTold(t.Found, say)
	}
	for i := range s.Warnings {
		s.Warnings[i].Msg = say(s.Warnings[i].Msg)
	}
	s.Holds = maskedHolds(s.Holds, say)
	s.Groups = slices.Clone(s.Groups)
	for i := range s.Groups {
		g := &s.Groups[i]
		g.Rules = slices.Clone(g.Rules)
		for j := range g.Rules {
			g.Rules[j].NoTool = model.Shown(say(g.Rules[j].NoTool))
		}
	}
	return s
}

// maskedHolds is h with the words read from the file as say gives them,
// escaped: the file is in the project, where anyone can write it.
func maskedHolds(h *model.StatusHolds, say func(string) string) *model.StatusHolds {
	if h == nil || h.Counts == nil {
		return h
	}
	counts := *h.Counts
	counts.Open = slices.Clone(counts.Open)
	for i := range counts.Open {
		o := &counts.Open[i]
		o.Rule, o.Why = model.RuleID(model.Shown(say(string(o.Rule)))), model.Shown(say(o.Why))
	}
	counts.LeftOut = slices.Clone(counts.LeftOut)
	for i := range counts.LeftOut {
		r := &counts.LeftOut[i]
		r.Rule, r.Path = model.RuleID(model.Shown(say(string(r.Rule)))), model.Shown(say(r.Path))
	}
	return &model.StatusHolds{Counts: &counts}
}

// maskedTold is t with its value, a copy, and its reason as say gives them.
func maskedTold(t model.Told, say func(string) string) model.Told {
	if t.Value != nil {
		value := say(*t.Value)
		t.Value = &value
	}
	t.Reason = say(t.Reason)
	return t
}

// maskedEach is a copy of all with each word as say gives it.
func maskedEach(all []string, say func(string) string) []string {
	out := slices.Clone(all)
	for i := range out {
		out[i] = say(out[i])
	}
	return out
}
