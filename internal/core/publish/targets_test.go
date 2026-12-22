package publish

import (
	"context"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func linkedBook(docs, explorer any) answers {
	rows := func(columns []string, cells ...[]any) model.StoreRows {
		return model.StoreRows{Columns: columns, Rows: cells}
	}
	return answers{rows: map[string]model.StoreRows{
		"docs_url":                  rows([]string{"docs_url", "explorer_url"}, []any{docs, explorer}),
		"SELECT rule_id FROM rules": rows([]string{"rule_id"}, []any{"a.1"}, []any{"b c?#"}),
		"CAST(y.rule_id":            rows([]string{"rule_id", "value"}, []any{"a.1", "a.1"}, []any{"b c?#", "b c?#"}),
		"FROM documents d":          rows([]string{"document_id", "source_id", "title", "attribution"}, []any{"g", "s", "Guide", ""}),
		"FROM document_sections":    rows([]string{"document_id", "heading", "body"}, []any{"g", "Errors", ""}, []any{"g", "Errors", ""}),
		"FROM rule_sources ORDER":   rows([]string{"source_id", "rule_id", "location"}),
		"JOIN rule_standing": rows([]string{"rule_id", "statement", "strength", "replaced_by_rule_id", "standing",
			"is_trial", "is_blocked", "is_unproven"}),
	}}
}

// With a base URL every link is the profile's pattern, each value escaped, and
// a link to a page the export does not hold is a finding; without one there is
// no link and nothing to find.
func TestEveryLinkIsThePatternUnderTheBaseURL(t *testing.T) {
	t.Parallel()
	profile := model.DocsProfile{RuleURL: "rules/{rules.rule_id}", GuideURL: "guides/{documents.document_id}#{document_sections.heading}"}
	pages := []model.DocsPage{{Path: "rules/a.1.md"}, {Path: "guides/g.md",
		Data: []byte("# Guide\n\n## Errors\n\n### Errors\n\n## Errors\n\n## Not a section\n")}}
	got, bad, err := DocsTargets(context.Background(), linkedBook("https://h/docs/", "https://x"), profile, pages)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.DocsTarget{
		{Rule: "a.1", URL: "https://h/docs/rules/a.1", Explorer: "https://x/a.1"},
		{Rule: "b c?#", URL: "https://h/docs/rules/b%20c%3F%23", Explorer: "https://x/b%20c%3F%23"},
		{Guide: "g", Anchor: "errors", URL: "https://h/docs/guides/g#errors"},
		{Guide: "g", Anchor: "errors-2", URL: "https://h/docs/guides/g#errors-2"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("targets = %+v, want %+v", got, want)
	}
	if len(bad) != 1 || bad[0].Entity != "b c?#" {
		t.Errorf("findings = %+v, want one, of the rule with no page", bad)
	}
	got, bad, err = DocsTargets(context.Background(), linkedBook(nil, nil), profile, nil)
	if err != nil || len(bad) != 0 || len(got) != 4 {
		t.Fatalf("without a base: %d targets, findings %v, err %v", len(got), bad, err)
	}
	for _, g := range got {
		if g.URL != "" || g.Explorer != "" {
			t.Errorf("a link was made with no address: %+v", g)
		}
	}
}
