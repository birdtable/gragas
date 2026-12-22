package publish

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// references are the decisions, sources and terms the store holds.
type references struct {
	decisions []model.Decision
	sources   []model.Source
	terms     []model.Term
}

// readReferences reads them, each kind in one order whatever order the store
// keeps.
func readReferences(ctx context.Context, rb port.Rulebook) (references, error) {
	var out references
	rows, err := ask(ctx, rb, "terms", "SELECT term_id, definition, literal, status FROM terms ORDER BY term_id",
		"term_id", "definition", "literal", "status")
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.terms = append(out.terms, model.Term{Slug: r[0], Definition: r[1], Literal: r[2], Status: model.Status(r[3])})
	}
	rows, err = ask(ctx, rb, "sources", "SELECT source_id, kind, title, locator, attribution, verified FROM sources ORDER BY source_id",
		"source_id", "kind", "title", "locator", "attribution", "verified")
	if err != nil {
		return out, err
	}
	for _, r := range rows {
		out.sources = append(out.sources, model.Source{Slug: r[0], Kind: model.SourceKind(r[1]), Title: r[2], Locator: r[3], Attribution: r[4], Verified: r[5]})
	}
	out.decisions, err = readDecisions(ctx, rb)
	return out, err
}

// decisionListsQuery is every item of each decision's lists, one row an item,
// in the list's order.
const decisionListsQuery = `SELECT decision_id, list, item FROM (
SELECT decision_id, 'rejected' AS list, generate_subscripts(rejected, 1) AS n, unnest(rejected) AS item FROM decisions
UNION ALL SELECT decision_id, 'sources', generate_subscripts(cited_sources, 1), unnest(cited_sources) FROM decisions
UNION ALL SELECT decision_id, 'rules', generate_subscripts(cited_rules, 1), unnest(cited_rules) FROM decisions
UNION ALL SELECT decision_id, 'bindings', generate_subscripts(cited_bindings, 1), unnest(cited_bindings) FROM decisions)
ORDER BY decision_id, list, n`

func readDecisions(ctx context.Context, rb port.Rulebook) ([]model.Decision, error) {
	rows, err := ask(ctx, rb, "decisions", "SELECT decision_id, title, text, who, decided_on, supersedes, superseded_by FROM decisions ORDER BY decision_id",
		"decision_id", "title", "text", "who", "decided_on", "supersedes", "superseded_by")
	if err != nil {
		return nil, err
	}
	items, err := ask(ctx, rb, "the lists of decisions", decisionListsQuery, "decision_id", "list", "item")
	if err != nil {
		return nil, err
	}
	lists := map[string]map[string][]string{}
	for _, r := range items {
		if lists[r[0]] == nil {
			lists[r[0]] = map[string][]string{}
		}
		lists[r[0]][r[1]] = append(lists[r[0]][r[1]], r[2])
	}
	out := make([]model.Decision, len(rows))
	for i, r := range rows {
		of := lists[r[0]]
		delete(lists, r[0])
		rules := make([]model.RuleID, len(of["rules"]))
		for j, id := range of["rules"] {
			rules[j] = model.RuleID(id)
		}
		out[i] = model.Decision{
			Slug: r[0], Title: r[1], Text: r[2], Who: r[3], Date: r[4], Supersedes: r[5], SupersededBy: r[6],
			Rejected: of["rejected"], Cites: &model.Cites{Sources: of["sources"], Rules: rules, Bindings: of["bindings"]},
		}
	}
	if len(lists) > 0 {
		return nil, fmt.Errorf("%w: the lists of decisions name a decision the table does not hold", ErrBadTables)
	}
	return out, nil
}
