package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// maskBook hides each listed name in what a rulebook's check prints: the gate's
// and the proof's findings, what is not available, the base ref and what
// maskValidation hides. No caller reads a file by these after it.
func maskBook(names *format.Names, out *model.RulebookCheck) {
	if names == nil {
		return
	}
	out.BaseRef = names.Mask(out.BaseRef)
	maskValidation(names, &out.Validation)
	for _, list := range []*[]model.GateFinding{&out.Gate, &out.Proof} {
		*list = slices.Clone(*list)
		for i, f := range *list {
			f.Rule = model.RuleID(names.Mask(string(f.Rule)))
			f.Entity, f.File, f.Msg, f.Fix = names.Mask(f.Entity), names.Mask(f.File), names.Mask(f.Msg), names.Mask(f.Fix)
			(*list)[i] = f
		}
	}
	// a reason quotes what a plugin or a tool on the machine said
	out.Unavailable = slices.Clone(out.Unavailable)
	for i, u := range out.Unavailable {
		out.Unavailable[i].Name, out.Unavailable[i].Reason = names.Mask(u.Name), names.Mask(u.Reason)
	}
}

// maskValidation hides each listed name in the rulebook's folder, the path of
// each finding, whose words were masked as the book loaded, and the notices.
func maskValidation(names *format.Names, v *model.Validation) {
	if names == nil {
		return
	}
	v.Dir = names.Mask(v.Dir)
	v.Findings = slices.Clone(v.Findings)
	for i, f := range v.Findings {
		v.Findings[i].File = names.Mask(f.File)
	}
	v.Notices = slices.Clone(v.Notices)
	for i, n := range v.Notices {
		n.Entity, n.File, n.Msg = names.Mask(n.Entity), names.Mask(n.File), names.Mask(n.Msg)
		v.Notices[i] = n
	}
}
