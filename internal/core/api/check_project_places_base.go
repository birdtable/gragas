package coreapi

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// The project's places against the ones the merge base's pin named: a place
// may take in more where the rule holds in it, and fewer where it is let
// through there, and the other way is a finding.

// placesBaseChecks adds to out each place of the pin that holds less than it
// did at the merge base. A file counts, not a pattern's text: one both take in
// is the same, and a file that was moved with its pattern is none lost.
func placesBaseChecks(ctx context.Context, l project.Loaded, rules baseRules, ask ProjectAsk, out model.ProjectCheck) model.ProjectCheck {
	unchecked := func(why string) model.ProjectCheck {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a place holds less than at the merge base was not checked: " + maskName(rules.list, why)})
		return out
	}
	data, why, there, linked := fileAtBase(ctx, l, l.PinPath, ask)
	switch {
	case linked != "":
		return unchecked(linked + " is a symbolic link at the merge base")
	case why != "" && (there || len(l.Pin.Places) > 0):
		return unchecked(why)
	case data == nil:
		return out
	}
	named, err := project.PinPlaces(data)
	if err != nil {
		return unchecked(l.PinPath + " at the merge base " + err.Error())
	}
	if len(named) == 0 && len(l.Pin.Places) == 0 {
		return out
	}
	_, groups := examples(rules.book.Vocabulary.Places)
	was, err := namedPlaces(named, rules.book.Vocabulary.Places, groups)
	if err != nil {
		return unchecked("at the merge base, " + err.Error())
	}
	now, err := namedPlaces(l.Pin.Places, rules.book.Vocabulary.Places, groups)
	if err != nil {
		return unchecked(err.Error())
	}
	return comparePlaces(ctx, l, rules, ask, [2]map[string]link.Place{was, now}, out)
}

// comparePlaces is a finding or a line for each place, and each group of a set,
// that holds less in the second of held, the pin's, than in the first, the
// merge base's, and a line for each pattern an exempting place gains that
// takes in no file yet.
func comparePlaces(ctx context.Context, l project.Loaded, rules baseRules, ask ProjectAsk, held [2]map[string]link.Place, out model.ProjectCheck) model.ProjectCheck {
	files, known := filesUnder(trackedFiles(ctx, l.Root, ask.OpenHistory), l.Folder)
	for _, d := range rules.book.Vocabulary.Places {
		old, current := heldBy(d.ID, held[0][d.ID]), heldBy(d.ID, held[1][d.ID])
		for _, label := range slices.Sorted(maps.Keys(joined(old, current))) {
			before, after := old[label], current[label]
			if !known && d.Shape != "words" && !slices.Equal(before, after) {
				out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether " + label + " holds less than at the merge base was not checked: the tracked files could not be listed"})
				continue
			}
			if lost := weaker(d, before, after, files); lost != "" {
				out = placeWeaker(l, rules, weakened{d.ID, label, lost}, dateOf(ask.Today), out)
			}
			out.NotChecked = append(out.NotChecked, ahead(d, label, before, after, files)...)
		}
	}
	return out
}

// ahead is a line for each pattern after holds and before does not, in a place
// the rule is let through in, that takes in no file: the files put under it
// later are let through with the pin unchanged, so nothing else says it.
func ahead(d model.Place, label string, before, after, files []string) (out []model.NotChecked) {
	if !d.Exempts || d.Shape == "words" {
		return nil
	}
	for _, p := range after {
		if !slices.Contains(before, p) && !slices.ContainsFunc(files, func(f string) bool { return takes(readAs(d, []string{p}), f) }) {
			why := "it takes in no tracked file yet"
			if sign := unreadSign(d, []string{p}); sign != "" {
				why = "it could not be matched" + sign
			}
			out = append(out, model.NotChecked{Msg: "what " + label + " lets through by " + shown([]string{p}) + " was not checked: " + why})
		}
	}
	return out
}

// weakened is a place, or a group of a set, that holds less than it did: the
// place's id, the name a fill has for it, and how.
type weakened struct{ id, label, lost string }

// heldBy is what the place holds by the name a fill has for it: the place's id,
// or id.group for each group of a set.
func heldBy(id string, p link.Place) map[string][]string {
	out := map[string][]string{}
	if len(p.Values) > 0 {
		out[id] = p.Values
	}
	for group, values := range p.Groups {
		out[id+"."+group] = values
	}
	return out
}

// joined is the names of a and b.
func joined(a, b map[string][]string) map[string]bool {
	out := map[string]bool{}
	for name := range a {
		out[name] = true
	}
	for name := range b {
		out[name] = true
	}
	return out
}

// weaker is how a place that held before falls short holding after, "" when it
// does not. Where the rule is let through in the place, more is weaker.
func weaker(d model.Place, before, after, files []string) string {
	if !d.Exempts && len(before) > 0 && len(after) == 0 {
		return "it is not named now"
	}
	from, to, says := before, after, "no longer takes in "
	if d.Exempts {
		from, to, says = after, before, "now takes in "
	}
	var over []string
	if d.Shape == "words" {
		for _, word := range from {
			if !slices.Contains(to, word) {
				over = append(over, word)
			}
		}
	} else {
		from, to = readAs(d, from), readAs(d, to)
		for _, file := range files {
			if takes(from, file) && !takes(to, file) {
				over = append(over, file)
			}
		}
	}
	if len(over) == 0 {
		return ""
	}
	if len(over) == 1 {
		return says + audit.Unlogged(over[0])
	}
	return fmt.Sprintf("%s%s and %d more", says, audit.Unlogged(over[0]), len(over)-1)
}

// takes is whether a pattern takes the file in, itself or by a folder above it.
// The patterns of a place are read by readAs first.
func takes(patterns []string, file string) bool {
	for at := file; at != "." && at != "/"; at = path.Dir(at) {
		if slices.ContainsFunc(patterns, func(p string) bool { return project.PathGlob(p, at) }) {
			return true
		}
	}
	return false
}

// filesUnder is the tracked files of folder by their paths from it.
func filesUnder(tracked audit.TrackedFiles, folder string) ([]string, bool) {
	if folder == "" || folder == "." {
		return tracked.Paths, tracked.Known
	}
	var out []string
	for _, p := range tracked.Paths {
		if rest, ok := strings.CutPrefix(p, folder+"/"); ok {
			out = append(out, rest)
		}
	}
	return out, tracked.Known
}

// placeWeaker is a finding for the rules in force that fill from the place and
// that no live waiver of the pin's file clears on the day today, and with none
// in force the line that says so.
func placeWeaker(l project.Loaded, rules baseRules, at weakened, today string, out model.ProjectCheck) model.ProjectCheck {
	// a group's name is the project's text
	label := model.Shown(maskName(rules.list, at.label))
	var held []string
	var from string
	for _, r := range rules.book.Rules {
		if !slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return fillsFrom(b, at.id) }) {
			continue
		}
		from = string(r.ID)
		if rules.inForce(l, from) {
			held = append(held, from)
		}
	}
	switch {
	case from == "":
		return out
	case len(held) == 0:
		out.NotChecked = append(out.NotChecked, wentOut("the place "+label, from, "weakened"))
		return out
	}
	pin := strings.TrimPrefix(l.PinPath, l.Folder+"/")
	for _, id := range held {
		// a skip that names the pin clears it, none of a folder
		// above it
		if project.SkippedAt(l.Pin.Skips, model.RuleID(id), pin, today) {
			out.Exempt = append(out.Exempt, "place "+label+": "+id+": weaker than at the merge base, and a skip that names "+l.PinPath+" clears it")
			continue
		}
		out.Findings = append(out.Findings, ruleFinding(id, gateFinding(model.GateTrackedFiles, "place "+label, l.PinPath, 0,
			id+" (place "+label+"): weaker than at the merge base: "+model.Shown(maskName(rules.list, at.lost)),
			"name "+label+" in "+l.PinPath+" as the merge base has it, or, where a person agreed to it, record why with gragas waive "+id+" --path "+pin)))
	}
	return out
}

// placesRefused adds the one finding of a pin whose places the release
// refuses, which no waiver clears. It names the place or the form, never a
// value.
func placesRefused(book model.Book, l project.Loaded, list NameList, out model.ProjectCheck) model.ProjectCheck {
	if _, err := newPlaceFill(book, l.Pin.Places); err != nil {
		out.Findings = append(out.Findings, gateFinding(model.GateTrackedFiles, "places", l.PinPath, 0,
			"the release refuses the places "+l.PinPath+" names: "+model.Shown(maskName(list, err.Error())),
			"mend places in "+l.PinPath+", or write them again with gragas init --places <file>"))
	}
	return out
}

// fillsFrom is whether b fills a spot with the place id, or a group of it.
func fillsFrom(b model.Binding, id string) bool {
	return slices.Contains(placeIDs(b.Fills), id)
}

// placeIDs are the places fills names, a group by its set.
func placeIDs(fills any) []string {
	lines, ok := fills.(map[string]any)
	if !ok {
		return nil
	}
	var ids []string
	for _, v := range lines {
		if text, ok := v.(string); ok {
			id, _, _ := strings.Cut(strings.TrimPrefix(link.PlaceNamed(text), "!"), ".")
			ids = append(ids, id)
		}
	}
	return ids
}
