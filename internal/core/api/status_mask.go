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
// as it is.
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
	return s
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
