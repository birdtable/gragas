package link

import "github.com/birdtable/gragas/internal/model"

// The rows of the explorer page's rows.json that no query gives: the engine
// derives them with its link functions, and the page derives none of them.

// PageColumn is one column of such a set, a text column. With Values it holds
// one of them.
type PageColumn struct {
	Name   string
	Values []string
}

// PageSet is one computed set of rows, under the name rows.json holds it by.
type PageSet struct {
	Name    string
	Columns []PageColumn
	Rows    []map[string]any
}

// PageSets is what Derive found, as the page reads it: "standing" holds one row
// a rule and "marks" one row a mark beside a rule's standing. With no held rule
// it gives the sets' names and columns, which the page's types are made from.
func PageSets(held []model.Held) []PageSet {
	id := PageColumn{Name: "id"}
	standing := PageSet{Name: "standing", Columns: []PageColumn{id, {Name: "standing", Values: []string{
		string(model.StandingProposed), string(model.StandingEnforced), string(model.StandingReviewed),
		string(model.StandingPlanned), string(model.StandingAdvisory), string(model.StandingRetired),
	}}}, Rows: []map[string]any{}}
	marks := PageSet{Name: "marks", Columns: []PageColumn{id, {Name: "mark", Values: []string{
		string(model.MarkTrial), string(model.MarkBlocked), string(model.MarkUnproven),
	}}}, Rows: []map[string]any{}}
	for _, h := range held {
		standing.Rows = append(standing.Rows, map[string]any{"id": string(h.Rule), "standing": string(h.Standing)})
		for _, m := range h.Marks {
			marks.Rows = append(marks.Rows, map[string]any{"id": string(h.Rule), "mark": string(m)})
		}
	}
	return []PageSet{standing, marks}
}
