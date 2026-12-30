package coreapi

import "github.com/birdtable/gragas/internal/model"

// planShown is what PlanDocument gives: the changes and the
// sections, a listed name masked as on the screen.
type planShown struct {
	Delta    planDelta     `json:"delta"`
	Sections []planSection `json:"sections"`
}

type planDelta struct {
	Changes []planRow `json:"changes"`
}

type planRow struct {
	Entity string `json:"entity"`
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type planSection struct {
	Title string   `json:"title"`
	Lines []string `json:"lines"`
}

// PlanDocument is the data of a plan's --json answer, as the answer holds it.
func PlanDocument(made model.Plan, mask func(string) string) any {
	if mask == nil {
		mask = func(s string) string { return s }
	}
	out := planShown{Delta: planDelta{Changes: []planRow{}}, Sections: []planSection{}}
	for _, c := range made.Delta.Changes {
		out.Delta.Changes = append(out.Delta.Changes, planRow{mask(c.Entity), c.Field, mask(c.Before), mask(c.After)})
	}
	for _, sec := range made.Sections {
		if sec.Shown != nil {
			sec = *sec.Shown
		}
		lines := make([]string, len(sec.Lines))
		for i, l := range sec.Lines {
			lines[i] = mask(l)
		}
		out.Sections = append(out.Sections, planSection{mask(sec.Title), lines})
	}
	return out
}
