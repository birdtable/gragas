package lifecycle

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Fixes are what gragas fix offers over a book, as of today: for each finding
// the book's structure says it can mend, the correction that mends it, and for
// every other one the command that mends it by hand. findings are the load's.
// Offers are read from structure alone (Book.Clashed and the attention kinds),
// never from the words of a finding.
//
// A rule whose id two rules took is offered its renumber alone: until the later
// rule has an id of its own, a change to the id would land on the later rule
// (format.Render's clash pin), so what else that id needs waits for a second
// run.
func Fixes(b model.Book, today string, findings []model.Finding) model.FixMenu {
	out := model.FixMenu{Offers: []model.FixOffer{}, Unoffered: []model.FixUnoffered{}}
	clashed := map[model.RuleID]bool{}
	for _, r := range b.Clashed {
		if clashed[r.ID] {
			continue
		}
		clashed[r.ID] = true
		out.Offers = append(out.Offers, model.FixOffer{Rule: r.ID, Correction: model.CorrectRenumber,
			Why:  "two rules took the id " + string(r.ID),
			Does: "gives the later of them the next number its concern never held; the first keeps the id"})
	}
	var sources []string
	for _, s := range b.Sources {
		sources = append(sources, s.Slug)
	}
	// The menu judges no proof (nil held): an unproven binding has no fix to
	// offer, and gragas attention lists it.
	for _, it := range Attend(b, nil, today).Items {
		by := func(why string) model.FixUnoffered {
			return model.FixUnoffered{What: string(it.Rule) + ": " + why, Fix: it.Fix}
		}
		offer := model.FixOffer{Rule: it.Rule, Why: it.Why}
		switch {
		case it.Kind == model.AttentionComplete:
			continue
		case clashed[it.Rule]:
			out.Unoffered = append(out.Unoffered, by(it.Why+", and two rules took the id: renumber first, then run gragas fix again"))
			continue
		case it.Kind == model.AttentionNoSource && len(sources) == 0:
			u := by(it.Why + ", and the book holds no source to cite")
			u.Fix = "gragas source new, then " + it.Fix
			out.Unoffered = append(out.Unoffered, u)
			continue
		case it.Kind == model.AttentionNoSource:
			offer.Correction, offer.Does, offer.Values, offer.Takes = model.CorrectCite, "cites a source the book holds", sources, "<source slug>"
		case it.Kind == model.AttentionOverdue:
			offer.Correction, offer.Does = model.CorrectConfirm, "confirms it, and moves its review-by on by the book's review days"
		case it.Kind == model.AttentionNoOwner:
			offer.Correction, offer.Does, offer.Takes = model.CorrectOwner, "names its owner", "<name>"
		default:
			out.Unoffered = append(out.Unoffered, by(it.Why))
			continue
		}
		out.Offers = append(out.Offers, offer)
	}
	for _, f := range findings {
		what := f.Msg
		if f.Entity != "" {
			what = f.Entity + ": " + f.Msg
		}
		fix := f.Fix
		if fix == "" {
			fix = "gragas validate"
		}
		out.Unoffered = append(out.Unoffered, model.FixUnoffered{What: what, Fix: fix})
	}
	return out
}

// PlanFix folds the corrections picked into one plan: one delta, and one
// history entry for each correction, the first as the Record and the rest in
// Also, so the plan has one yes and one digest. Each correction is planned by
// the plan function its command has, over the same book. Before any of them is
// planned, a pick that sets a field another pick of the same rule sets is
// refused, naming both; then a pick fix does not offer, naming what it does.
func PlanFix(b model.Book, r model.FixRequest, m Moment) (Plan, error) {
	if err := CheckFix(b, r, m.Date); err != nil {
		return Plan{}, err
	}
	var out Plan
	for i, p := range r.Picks {
		pl, err := planPick(b, p, r.Why, m)
		if err != nil {
			return Plan{}, err
		}
		out.Delta.Changes = append(out.Delta.Changes, pl.Delta.Changes...)
		if i == 0 {
			out.Record = pl.Record
		} else {
			out.Also = append(out.Also, pl.Record)
		}
		out.Also = append(out.Also, pl.Also...)
		out.Sections = mergeSections(out.Sections, pl.Sections)
	}
	return out, nil
}

// CheckFix is the refusals of PlanFix that come before any correction is
// planned: no pick, two picks that set one field of one rule, a pick not
// offered as of today, a value the offer does not take, and renumbers one plan
// cannot hold together. The caller may run it before it places the files of
// the picks, so that a rule fix offers nothing for is refused in fix's words.
func CheckFix(b model.Book, r model.FixRequest, today string) error {
	if len(r.Picks) == 0 {
		return refuseAs(model.Usage, "pick one with --pick <rule>:<correction>; gragas fix at a terminal lists what is offered", "nothing is picked")
	}
	set := map[string]model.FixPick{}
	for _, p := range r.Picks {
		key := string(p.Rule) + " " + p.Correction.Field()
		if was, ok := set[key]; ok {
			return refuseAs(model.Usage, "pick one of them, and run gragas fix again for the other",
				"%s and %s both set the %s of %s", pickOf(was), pickOf(p), p.Correction.Field(), p.Rule)
		}
		set[key] = p
	}
	return offered(Fixes(b, today, nil), r)
}

// offered refuses a pick fix does not offer, or one whose value is not one
// the offer takes, and the renumbers one plan cannot hold together.
func offered(menu model.FixMenu, r model.FixRequest) error {
	concerns := map[string]model.FixPick{}
	renumbers := 0
	for _, p := range r.Picks {
		names, hit := offersFor(menu, p)
		switch {
		case len(names) == 0:
			return refuseAs(model.Usage, "gragas fix at a terminal lists what is offered", "no fix is offered for %s", p.Rule)
		case hit == nil:
			return refuseAs(model.Usage, "pick "+strings.Join(names, " or ")+" for "+string(p.Rule),
				"%s is not offered for %s: it is offered %s", p.Correction, p.Rule, strings.Join(names, ", "))
		}
		if err := valueOf(*hit, p); err != nil {
			return err
		}
		if p.Correction != model.CorrectRenumber {
			continue
		}
		renumbers++
		concern := partOf(string(p.Rule)) + "." + concernOf(string(p.Rule))
		if was, ok := concerns[concern]; ok {
			return refuseAs(model.Usage, "renumber one of them, and run gragas fix again for the other",
				"%s and %s both renumber in %s, and would take the same next number", pickOf(was), pickOf(p), concern)
		}
		concerns[concern] = p
	}
	switch {
	case renumbers > 1 && r.Why.New != nil:
		return refuseAs(model.Usage, "cite one decision for them all with --decision <slug>, or renumber one at a time",
			"%d renumbers are picked, and one new decision cannot be taken by each", renumbers)
	case renumbers == 0 && (r.Why.New != nil || r.Why.Cite != ""):
		return refuseAs(model.Usage, "leave out the decision flags, or pick a renumber", "a decision is given, and only a renumber stands on one")
	}
	return nil
}

// offersFor is the corrections the menu offers for the rule p picks, in the
// menu's order, and the offer p picks among them, nil when it is not one.
func offersFor(menu model.FixMenu, p model.FixPick) (names []string, hit *model.FixOffer) {
	for i, o := range menu.Offers {
		if o.Rule != p.Rule {
			continue
		}
		names = append(names, string(o.Correction))
		if o.Correction == p.Correction {
			hit = &menu.Offers[i]
		}
	}
	return names, hit
}

// valueOf refuses a pick whose value is not one the offer takes.
func valueOf(o model.FixOffer, p model.FixPick) error {
	switch {
	case o.Takes == "" && p.Value != "":
		return refuseAs(model.Usage, "pick it as "+o.Pick(""), "%s takes no value, and %q is given", pickOf(p), p.Value)
	case o.Takes != "" && p.Value == "":
		hint := "pick it as " + o.Pick(o.Takes)
		if len(o.Values) > 0 {
			hint += ", one of " + strings.Join(o.Values, ", ")
		}
		return refuseAs(model.Usage, hint, "%s needs a value: %s", pickOf(p), o.Takes)
	case len(o.Values) > 0 && !slices.Contains(o.Values, p.Value):
		return refuseAs(model.Usage, "pick one of "+strings.Join(o.Values, ", "),
			"%s is not a source the book holds", p.Value)
	}
	return nil
}

// planPick is the plan of one correction, by the plan function of its command.
func planPick(b model.Book, p model.FixPick, why model.Why, m Moment) (Plan, error) {
	id := string(p.Rule)
	switch p.Correction {
	case model.CorrectRenumber:
		return PlanRuleRenumber(b, model.RenumberRule{ID: id, Why: why, Files: p.Files}, m)
	case model.CorrectCite:
		return PlanRuleEdit(b, model.EditRule{ID: id, Cite: []string{p.Value}, Files: p.Files}, m)
	case model.CorrectOwner:
		v := p.Value
		return PlanRuleEdit(b, model.EditRule{ID: id, Owner: &v, Files: p.Files}, m)
	case model.CorrectConfirm:
		return PlanConfirm(b, model.ConfirmRule{ID: id, Files: p.Files}, m)
	}
	return Plan{}, fmt.Errorf("the correction %q has no plan", p.Correction)
}

// mergeSections adds the sections of one more plan to those so far: lines
// under a title already there go under it, in order, a line said already is
// not said twice, and a new title goes last.
func mergeSections(to, more []model.Section) []model.Section {
	for _, s := range more {
		i := slices.IndexFunc(to, func(t model.Section) bool { return t.Title == s.Title })
		if i < 0 {
			to = append(to, model.Section{Title: s.Title})
			i = len(to) - 1
		}
		for _, l := range s.Lines {
			if !slices.Contains(to[i].Lines, l) {
				to[i].Lines = append(to[i].Lines, l)
			}
		}
	}
	return to
}

// pickOf is the pick as a person types it.
func pickOf(p model.FixPick) string {
	s := string(p.Rule) + ":" + string(p.Correction)
	if p.Value != "" {
		s += "=" + p.Value
	}
	return s
}
