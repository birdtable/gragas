package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// maskBook hides each listed name in what a rulebook's check prints: the gate's
// and the proof's findings, the notices, what is not available, the base ref,
// the rulebook's folder and
// the path of each of validate's findings, whose words were masked as the book
// loaded. No caller reads a file by these after it.
func maskBook(names *format.Names, out *model.RulebookCheck) {
	if names == nil {
		return
	}
	out.BaseRef, out.Validation.Dir = names.Mask(out.BaseRef), names.Mask(out.Validation.Dir)
	out.Validation.Findings = slices.Clone(out.Validation.Findings)
	for i, f := range out.Validation.Findings {
		out.Validation.Findings[i].File = names.Mask(f.File)
	}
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
	out.Validation.Notices = slices.Clone(out.Validation.Notices)
	for i, n := range out.Validation.Notices {
		n.Entity, n.File, n.Msg = names.Mask(n.Entity), names.Mask(n.File), names.Mask(n.Msg)
		out.Validation.Notices[i] = n
	}
}
