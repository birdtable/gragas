package format

import (
	"context"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries that answer what the rules cite and are worded in, each in the
// order its rows are read.
const (
	termsQuery     = `SELECT term_id, definition, literal, status FROM terms ORDER BY term_id`
	citedQuery     = `SELECT source_id, kind, title, locator, attribution, verified FROM sources ORDER BY source_id`
	decisionsQuery = `SELECT decision_id, title, text, who, decided_on, supersedes, superseded_by FROM decisions ORDER BY decided_on, position NULLS LAST, decision_id`
	// decisionListsQuery is every item of each decision's lists, one row an
	// item, in the list's order; the n column only orders the rows.
	decisionListsQuery = `SELECT decision_id, list, n, item FROM (SELECT decision_id, 'rejected' AS list, generate_subscripts(rejected, 1) AS n, unnest(rejected) AS item FROM decisions UNION ALL SELECT decision_id, 'sources', generate_subscripts(cited_sources, 1), unnest(cited_sources) FROM decisions UNION ALL SELECT decision_id, 'rules', generate_subscripts(cited_rules, 1), unnest(cited_rules) FROM decisions UNION ALL SELECT decision_id, 'bindings', generate_subscripts(cited_bindings, 1), unnest(cited_bindings) FROM decisions) ORDER BY decision_id, list, n`
)

// readEntities adds the terms, sources and decisions the tables hold to book,
// each in the order of its slugs.
func readEntities(ctx context.Context, rb port.Rulebook, book *model.Book) error {
	rows, err := ask(ctx, rb, "terms", termsQuery, "term_id", "definition", "literal", "status")
	if err != nil {
		return err
	}
	for _, r := range rows {
		book.Terms = append(book.Terms, model.Term{Slug: r[0], Definition: r[1], Literal: r[2], Status: model.Status(r[3])})
	}
	rows, err = ask(ctx, rb, "sources", citedQuery, "source_id", "kind", "title", "locator", "attribution", "verified")
	if err != nil {
		return err
	}
	for _, r := range rows {
		book.Sources = append(book.Sources, model.Source{Slug: r[0], Kind: model.SourceKind(r[1]), Title: r[2], Locator: r[3], Attribution: r[4], Verified: r[5]})
	}
	return readDecisions(ctx, rb, book)
}

func readDecisions(ctx context.Context, rb port.Rulebook, book *model.Book) error {
	rows, err := ask(ctx, rb, "decisions", decisionsQuery, "decision_id", "title", "text", "who", "decided_on", "supersedes", "superseded_by")
	if err != nil {
		return err
	}
	at := map[string]int{}
	for _, r := range rows {
		at[r[0]] = len(book.Decisions)
		book.Decisions = append(book.Decisions, model.Decision{Slug: r[0], Title: r[1], Text: r[2], Who: r[3], Date: r[4], Supersedes: r[5], SupersededBy: r[6]})
	}
	got, err := rb.Select(ctx, decisionListsQuery)
	if err != nil {
		return fmt.Errorf("reading the lists of decisions: %w", err)
	}
	if want := []string{"decision_id", "list", "n", "item"}; !slices.Equal(got.Columns, want) {
		return fmt.Errorf("%w: the lists of decisions answered the columns %v, want %v", ErrBadTables, got.Columns, want)
	}
	for i, r := range got.Rows {
		slug, okSlug := r[0].(string)
		list, okList := r[1].(string)
		item, okItem := r[3].(string)
		j, known := at[slug]
		if !okSlug || !okList || !okItem || !known || !addToDecision(&book.Decisions[j], list, item) {
			return fmt.Errorf("%w: the lists of decisions, row %d, names no decision, no list or is not text", ErrBadTables, i+1)
		}
	}
	return nil
}

// addToDecision adds item to the list of d that list names, and reports false
// for a name that is none of its lists.
func addToDecision(d *model.Decision, list, item string) bool {
	if list == "rejected" {
		d.Rejected = append(d.Rejected, item)
		return true
	}
	cites := d.Cites
	if cites == nil {
		cites = &model.Cites{}
	}
	switch list {
	case "sources":
		cites.Sources = append(cites.Sources, item)
	case "rules":
		cites.Rules = append(cites.Rules, model.RuleID(item))
	case "bindings":
		cites.Bindings = append(cites.Bindings, item)
	default:
		return false
	}
	d.Cites = cites
	return true
}
