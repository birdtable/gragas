package coreapi

import (
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// waiverChecks adds to out what the project's waivers say of themselves (spec
// 16.6, S71): a waiver that is expired, by the state it is written with or by
// an expiry before today; one orphaned after a switch, which stays a finding
// until a person closes it or re-keys it; and one whose suppression text does
// not carry its id, so the tool's comment or entry it stands behind cannot be
// traced to it. A closed waiver is a record, never a finding. Each finding
// names the waiver's id and rule, never its path (16.8). With no date, the
// expiry of an active waiver is not judged, and a row says so; it names no
// tool, so the check still ends done. A waiver is recorded, never refused:
// these are findings, and the run ends on one only when --fail-on names its
// kind.
func waiverChecks(l project.Loaded, name, today string, out model.ProjectCheck) model.ProjectCheck {
	if name == "" {
		return out
	}
	file := path.Join(l.Folder, name)
	unjudged := 0
	for _, w := range l.Records.Waivers.Waivers {
		entity := "waiver " + w.ID
		switch {
		case w.State == model.WaiverClosed:
			continue
		case w.State == model.WaiverOrphaned:
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, 0,
				entity+" for "+w.Rule+" is orphaned: no rule took it over after a switch",
				"re-key it to a rule in "+file+", or close it there"))
		case w.State == model.WaiverExpired:
			out.Findings = append(out.Findings, gateFinding(model.GateExpiredWaiver, entity, file, 0,
				entity+" for "+w.Rule+" is written as expired", expiredFix(file)))
		case today == "":
			unjudged++
		case w.Expiry < today:
			out.Findings = append(out.Findings, gateFinding(model.GateExpiredWaiver, entity, file, 0,
				entity+" for "+w.Rule+" expired on "+w.Expiry, expiredFix(file)))
		}
		if w.Suppression != "" && !citesID(w.Suppression, w.ID) {
			out.Findings = append(out.Findings, gateFinding(model.GateWaiverSuppression, entity, file, 0,
				entity+" for "+w.Rule+" has a suppression text that does not carry its id, so the tool's comment or entry cannot be traced to it",
				"write the id "+w.ID+" into its suppression in "+file+", and into the tool's comment or entry"))
		}
	}
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the expiry of " + model.Plural(unjudged, "active waiver") + " was not checked: no date was given"})
	}
	return out
}

// expiredFix is what a person does with an expired waiver.
func expiredFix(file string) string {
	return "write a later expiry with its reason in " + file + ", or close it there"
}

// citesID says whether text holds id as a word of its own: an id inside a
// longer one (w-1 in w-12) is not it.
func citesID(text, id string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], id)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(id)
		if (start == 0 || !idByte(text[start-1])) && (end == len(text) || !idByte(text[end])) {
			return true
		}
		i = start + 1
	}
}

// idByte is a byte an id may hold beside its letters and digits.
func idByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_' || b == '.'
}
