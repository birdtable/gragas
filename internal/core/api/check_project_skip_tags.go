package coreapi

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// What the project check says of the pin's lines of skip that name a tag.

// scopeNow is the project's scope as it is in the work tree.
type scopeNow struct {
	l project.Loaded
	// declared is the scope of the pin's tags, with what they imply.
	declared project.Scope
	units    []unit
	nested   project.Nested
	rules    []model.Rule
	imp      project.Implications
	day      string
	show     func(string) string
}

// at is the scope of a folder of the project.
func (s scopeNow) at(dir string) project.Scope {
	if i := deepestUnit(s.units, path.Join(dir, "x")); i >= 0 {
		return s.units[i].scope
	}
	return s.declared
}

// folders are the folders k's in names, from the repository's root, or the
// project's own.
func (s scopeNow) folders(k model.Skip) []string {
	if len(k.In) == 0 {
		return []string{s.l.Folder}
	}
	out := make([]string, len(k.In))
	for i, in := range k.In {
		out[i] = path.Join(s.l.Folder, in)
	}
	return out
}

// answered are the tags that lines of the pin's skip answer for in dir: each
// line of a tag whose until has not passed and whose tag is not in play where
// it stands. One with an in answers for the folders it names alone, and one
// with none for the project's folder, and for its packages too where the pin
// itself no longer has the tag.
func (s scopeNow) answered(dir string) []string {
	var out []string
	for _, k := range s.l.Pin.Skips {
		if k.Tag == "" || k.Until != "" && (s.day == "" || k.Until < s.day) || slices.Contains(s.at(dir).Declared(), k.Tag) {
			continue
		}
		if slices.Contains(s.folders(k), dir) || len(k.In) == 0 && !slices.Contains(s.declared.Declared(), k.Tag) {
			out = append(out, k.Tag)
		}
	}
	return out
}

// tagSkipChecks adds to out what the lines of skip of a tag say of themselves:
// one whose tag is still in play where it stands leaves out nothing, and one
// past its until is a finding. One that answers is listed, with its last day
// where it has one. A finding names the tag and the line, never a folder (16.8).
func tagSkipChecks(s scopeNow, out model.ProjectCheck) model.ProjectCheck {
	unjudged := 0
	for _, k := range s.l.Pin.Skips {
		if k.Tag == "" {
			continue
		}
		entity := "skip of " + s.show(k.Tag)
		switch {
		case slices.ContainsFunc(s.folders(k), func(dir string) bool { return slices.Contains(s.at(dir).Declared(), k.Tag) }):
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, s.l.PinPath, k.Line,
				entity+" leaves out nothing: the tag is still in play where the line stands",
				"take the line out of "+s.l.PinPath+", or take the tag out where the line stands"))
		case k.Until != "" && s.day == "":
			unjudged++
		case k.Until != "" && k.Until < s.day:
			out.Findings = append(out.Findings, gateFinding(model.GateExpiredWaiver, entity, s.l.PinPath, k.Line,
				entity+" ended on "+k.Until+", and the tag is still out",
				"declare the tag again and take the line out of "+s.l.PinPath+", or write a later until with its reason"))
		default:
			out.Exempt = append(out.Exempt, entity+": "+leftOutAsItStands(k))
		}
	}
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the until of " + model.Plural(unjudged, "skip") + " of a tag was not checked: no date was given"})
	}
	return out
}
