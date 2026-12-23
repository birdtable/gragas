package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// maskBook hides each login and each listed name in what a rulebook's check
// prints: the gate's and the proof's findings, what is not available, the base
// ref and what maskValidation hides. No caller reads a file by these after it.
func maskBook(names *format.Names, out *model.RulebookCheck) {
	say := loginsThen(names.Mask)
	out.BaseRef = say(out.BaseRef)
	maskValidation(names, &out.Validation)
	out.Gate, out.Proof = saidFindings(out.Gate, say), saidFindings(out.Proof, say)
	// a reason quotes what a plugin or a tool on the machine said
	out.Unavailable = slices.Clone(out.Unavailable)
	for i, u := range out.Unavailable {
		out.Unavailable[i].Name, out.Unavailable[i].Reason = say(u.Name), say(u.Reason)
	}
}

// maskValidation hides each login and each listed name in the rulebook's folder,
// the path of each finding, whose words were masked as the book loaded, and the
// notices. A path that holds a login is hidden whole.
func maskValidation(names *format.Names, v *model.Validation) {
	say := loginsThen(names.Mask)
	v.Dir = say(copyPath(v.Dir))
	v.Findings = slices.Clone(v.Findings)
	for i, f := range v.Findings {
		v.Findings[i].File = say(copyPath(f.File))
	}
	v.Notices = slices.Clone(v.Notices)
	for i, n := range v.Notices {
		n.Entity, n.File, n.Msg = say(n.Entity), say(copyPath(n.File)), say(n.Msg)
		v.Notices[i] = n
	}
}
