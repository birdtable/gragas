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

// MaskedProject is p with each listed name hidden in every string that a
// project, its files or a plugin can have written. The lists it changes are
// copies. A finding's place that holds a login is hidden, with a names list or
// with none. A masked file path names no file, which is meant.
// Unmatched, Nested and Wiring stay true: they are counted or printed in no
// form, and whoever prints one masks it here first.
func MaskedProject(p model.ProjectCheck) model.ProjectCheck {
	p.Findings = slices.Clone(p.Findings)
	for i := range p.Findings {
		p.Findings[i].File = copyPath(p.Findings[i].File)
	}
	names := p.Names
	if names == nil {
		return p
	}
	text := func(all ...*string) {
		for _, s := range all {
			*s = names.Mask(*s)
		}
	}
	p.Exempt = slices.Clone(p.Exempt)
	p.NotChecked, p.Own, p.ProjectChecks = slices.Clone(p.NotChecked), slices.Clone(p.Own), slices.Clone(p.ProjectChecks)
	p.Given = slices.Clone(p.Given)
	for i := range p.Findings {
		f := &p.Findings[i]
		// the id a file cites that no rule has is the file's own words
		f.Rule = model.RuleID(names.Mask(string(f.Rule)))
		text(&f.File, &f.Entity, &f.Msg, &f.Fix)
	}
	for i := range p.Exempt {
		text(&p.Exempt[i])
	}
	for i := range p.Given {
		text(&p.Given[i])
	}
	for i := range p.NotChecked {
		text(&p.NotChecked[i].Tool, &p.NotChecked[i].Msg)
	}
	// a run's list is a *format.Names, and a value is read as JSON by it
	list, isList := names.(*format.Names)
	for i := range p.Own {
		e := &p.Own[i]
		if !isList {
			text(&e.Value, &e.Options)
		} else {
			e.Value, e.Options = maskedValue(list, e.Value), maskedValue(list, e.Options)
		}
		text(&e.File, &e.Tool, &e.Key, &e.Severity, &e.Msg)
	}
	for i := range p.ProjectChecks {
		r := &p.ProjectChecks[i]
		text(&r.Rule, &r.Command, &r.File, &r.Name, &r.Why)
	}
	return p
}

// maskedValue is the canonical JSON held with each listed name hidden in its
// strings and member names, at every depth. A name is found in the string a
// value holds, not in its escaped text. The whole gives way to the mask where
// hiding would make two member names one, or where held is no JSON.
func maskedValue(names *format.Names, held string) string {
	if names == nil || held == "" {
		return held
	}
	out, err := maskedJSON([]byte(held), names)
	if err != nil {
		return format.MaskedName
	}
	return strings.TrimSuffix(string(out), "\n")
}
