package coreapi

// The names list over what status in a project answers, laid on a copy when the
// answer is whole, as over explain's and tools'.

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// maskedStatus is s with each listed name hidden in the pin's words, the tools
// and versions found, the state file's reasons, the warnings and what was not
// checked; with no list it is s. The project's own checks were masked where they
// were made, before they were escaped. What the rulebook says of its rules stays
// as it is.
func maskedStatus(s model.ProjectStatus, names *format.Names) model.ProjectStatus {
	if names == nil {
		return s
	}
	s.Pin, s.Rulebook = names.Mask(s.Pin), names.Mask(s.Rulebook)
	s.Release, s.LastFetch = maskedTold(s.Release, names), maskedTold(s.LastFetch, names)
	s.Parts, s.Kinds = maskedEach(s.Parts, names), maskedEach(s.Kinds, names)
	s.NotChecked = maskedEach(s.NotChecked, names)
	s.Tools, s.Warnings = slices.Clone(s.Tools), slices.Clone(s.Warnings)
	for i := range s.Tools {
		t := &s.Tools[i]
		t.Name, t.Tested, t.Found = names.Mask(t.Name), maskedEach(t.Tested, names), maskedTold(t.Found, names)
	}
	for i := range s.Warnings {
		s.Warnings[i].Msg = names.Mask(s.Warnings[i].Msg)
	}
	return s
}

// maskedTold is t with its value, a copy, and its reason masked.
func maskedTold(t model.Told, names *format.Names) model.Told {
	if t.Value != nil {
		value := names.Mask(*t.Value)
		t.Value = &value
	}
	t.Reason = names.Mask(t.Reason)
	return t
}

// maskedEach is a copy of all with each word masked.
func maskedEach(all []string, names *format.Names) []string {
	out := slices.Clone(all)
	for i := range out {
		out[i] = names.Mask(out[i])
	}
	return out
}
