package coreapi

// What check says of the fields the project and its rulebooks ask of a line
// (project.Asking): a line without one is a finding that names the line, the
// field and who asks, and so is a review_by that has passed where one is asked
// for. A passed day nobody asks for is listed and fails nothing.

import (
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// askedLine is one line of the project as check says it.
type askedLine struct {
	entity, file string
	line         int
	has          project.LineFields
	asked        []project.Asked
}

// askedLines are the skip, change and level lines of the project and its
// packages, each with what is asked of it.
func askedLines(l project.Loaded, asking project.Asking) []askedLine {
	var out []askedLine
	for _, s := range l.Pin.Skips {
		if project.BySubject(s) {
			continue // the subject's line speaks for its rules
		}
		entity := "skip of " + s.Rule
		switch {
		case s.Tag != "":
			entity = "skip of " + s.Tag
		case project.OfSubject(s):
			entity = "skip of subject " + s.Subject
		}
		out = append(out, askedLine{model.Shown(entity), l.PinPath, s.Line,
			project.LineFields{Reason: s.Reason, Owner: s.Owner, ApprovedBy: s.ApprovedBy, ReviewBy: s.ReviewBy}, asking.Skip(s)})
	}
	for _, c := range l.Pin.Changes {
		out = append(out, askedLine{model.Shown("change of " + c.Rule), l.PinPath, c.Line,
			project.LineFields{Reason: c.Reason, Owner: c.Owner, ApprovedBy: c.ApprovedBy, ReviewBy: c.ReviewBy}, asking.Change(c)})
	}
	for _, k := range l.Levels() {
		entity, file := "level of "+model.Shown(k.For), l.PinPath
		if k.Package != "" {
			entity, file = entity+", package "+model.Shown(k.Package), k.File
		}
		out = append(out, askedLine{entity, file, k.Line,
			project.LineFields{Reason: k.Reason, Owner: k.Owner, ApprovedBy: k.ApprovedBy, ReviewBy: k.ReviewBy}, asking.Level(k)})
	}
	return out
}

// requiredChecks is out with what each line lacks of the fields asked of it,
// and the review_by days that have passed on today. With no date no day is
// judged, and a row says so.
func requiredChecks(l project.Loaded, book model.Book, today string, out model.ProjectCheck) model.ProjectCheck {
	unjudged := 0
	for _, k := range askedLines(l, project.AskingOf(l.Pin, book)) {
		reviewAsked := ""
		for _, a := range k.asked {
			if k.has.Of(a.Field) == "" {
				out.Findings = append(out.Findings, gateFinding(model.GateRequiredField, k.entity, k.file, k.line,
					k.entity+" holds no "+a.Field+", which "+a.By()+" for",
					"write "+a.Field+" on that line of "+k.file+", or take the line out"))
			}
			if a.Field == project.FieldReviewBy {
				reviewAsked = a.By()
			}
		}
		day := k.has.ReviewBy
		switch {
		case day == "":
		case today == "":
			unjudged++
		case day >= today:
		case reviewAsked == "":
			out.Exempt = append(out.Exempt, k.entity+": its review_by "+day+" has passed")
		default:
			out.Findings = append(out.Findings, gateFinding(model.GateRequiredField, k.entity, k.file, k.line,
				k.entity+": its review_by "+day+" has passed, and "+reviewAsked+" for review_by",
				"look at the line again and write a later review_by in "+k.file+", or take the line out"))
		}
	}
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the review_by of " + model.Plural(unjudged, "line") + " was not checked: no date was given"})
	}
	return out
}
