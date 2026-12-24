package publish

import (
	"context"
	"slices"
	"strings"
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
			"is_trial", "is_blocked", "is_unproven", "is_warns"}),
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
		{Rule: "a.1", URL: "https://h/docs/rules/a.1", Explorer: "https://x#/rules/a.1"},
		{Rule: "b c?#", URL: "https://h/docs/rules/b_20c_3f_23", Explorer: "https://x#/rules/b%20c%3F%23"},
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

// An id's page has a spelled name, and the URL takes it; the explorer's address
// is a hash route, whether its base ends in a slash or not. An anchor too long
// for the manifest is no target.
func TestALinkNamesThePageAsItsFileDoes(t *testing.T) {
	t.Parallel()
	profile := model.DocsProfile{RuleURL: "rules/{rules.rule_id}", GuideURL: "guides/{documents.document_id}#{document_sections.heading}"}
	rb := linkedBook("https://h", "https://x/e/")
	rb.rows["SELECT rule_id FROM rules"] = table("rule_id", "go:a_b")
	rb.rows["CAST(y.rule_id"] = table("rule_id value", "go:a_b;go:a_b")
	rb.rows["FROM document_sections"] = table("document_id heading body", "g;"+strings.Repeat("a", longestName+1)+";")
	path, err := docsPath("rules", "go:a_b")
	if err != nil {
		t.Fatal(err)
	}
	got, bad, err := DocsTargets(context.Background(), rb, profile, []model.DocsPage{{Path: path}})
	if err != nil {
		t.Fatal(err)
	}
	want := []model.DocsTarget{{Rule: "go:a_b", URL: "https://h/rules/go~a_5fb", Explorer: "https://x/e/#/rules/go:a_b"}}
	if !slices.Equal(got, want) || len(bad) != 0 || path != "rules/go~a_5fb.md" {
		t.Errorf("targets = %+v, findings %v, the file %s", got, bad, path)
	}
}

// Over the most the manifest lists, a page's anchors are not said, and none of
// the last export's is called gone.
func TestTooManyAnchorsAreNotKnown(t *testing.T) {
	t.Parallel()
	var page strings.Builder
	// equal headings, which are numbered one after the other
	for range mostAnchors + 1 {
		page.WriteString("## a\n\n")
	}
	data := []byte(page.String())
	if got := anchorsOf(data); got != nil {
		t.Fatalf("%d anchors are listed", len(got))
	}
	last := model.RenderingManifest{Renderings: []model.Rendering{{Path: "p.md", Anchors: []string{"gone"}}}}
	if bad := MovedAnchors(last, []model.DocsPage{{Path: "p.md", Data: data}}); len(bad) != 0 {
		t.Errorf("findings %v", bad)
	}
}

// The explorer's link is its address untouched, then the rule's route.
func TestTheExplorersAddressIsKeptAsWritten(t *testing.T) {
	t.Parallel()
	for _, base := range []string{"https://h/x/explorer/", "https://h/x/explorer", "https://h/x/index.html"} {
		got, _, err := DocsTargets(context.Background(), linkedBook(nil, base), model.DocsProfile{}, nil)
		if err != nil || len(got) == 0 || got[0].Explorer != base+"#/rules/a.1" {
			t.Errorf("of %s: %+v, %v", base, got, err)
		}
	}
}

// An explorer address with a "#" of its own gives no explorer link and one
// finding, however many rules there are.
func TestAnExplorerAddressWithAHashIsOneFinding(t *testing.T) {
	t.Parallel()
	got, bad, err := DocsTargets(context.Background(), linkedBook(nil, "https://h/#/app"), model.DocsProfile{}, nil)
	if err != nil || len(got) == 0 || len(bad) != 1 || bad[0].Entity != "rulebook" {
		t.Fatalf("%d targets, findings %v, err %v", len(got), bad, err)
	}
	for _, g := range got {
		if g.Explorer != "" {
			t.Errorf("a link was made: %+v", g)
		}
	}
}
