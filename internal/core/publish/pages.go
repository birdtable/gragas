package publish

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/wording"
)

// docsBook is what every page is made from, read once from the store.
type docsBook struct {
	name, language, licence string
	profile                 model.DocsProfile
	// values are each field's values by rule, for the fields that take a column.
	values map[string]map[string][]string
	// say formats numbers, dates and lists in the rulebook's language.
	say wording.Formatter
	// credits are the attributions of each rule's sources.
	credits map[string][]string
	// ruled are the rows of each rule's page, by rule.
	ruled []ruleSource
	// reasons and pairs are each rule's explanation beside its statement.
	reasons map[string]ruleReason
	pairs   map[string][]model.RulePair
}

// DocsPages are the pages of every rule, tag, decision, source, term and guide,
// the rule blocks of the guides and the list of them, of the store rb, in the form profile gives, in the order of their paths. Every
// value comes from a SELECT over the published tables and views, standing
// among them: none is worked out here. With them go the rows of every rule and
// the profile's navigation, and the findings of the links.
func DocsPages(ctx context.Context, rb port.Rulebook, profile model.DocsProfile, pairs map[string][]model.RulePair, beside ...model.DocsPage) ([]model.DocsPage, []Finding, error) {
	book, err := readDocsBook(ctx, rb, profile)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	book.pairs = pairs
	rules, err := book.rulePages(ctx, rb)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	tags, err := book.tagPages(ctx, rb)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	references, err := book.referencePages(ctx, rb)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	guides, err := book.guidePages(ctx, rb)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	pages := slices.Concat(rules, tags, references, guides)
	// the pages that are not the rulebook's: listed and anchored like the others
	pages = append(pages, beside...)
	slices.SortFunc(pages, func(a, b model.DocsPage) int { return strings.Compare(a.Path, b.Path) })
	for i := range pages {
		pages[i].Rendering.Anchors = anchorsOf(pages[i].Data)
	}
	targets, bad, err := DocsTargets(ctx, rb, profile, pages)
	if err != nil {
		return nil, nil, fmt.Errorf("docs pages: %w", err)
	}
	pages = append(pages, book.indexes(pages, targets)...)
	slices.SortFunc(pages, func(a, b model.DocsPage) int { return strings.Compare(a.Path, b.Path) })
	return pages, bad, nil
}

func readDocsBook(ctx context.Context, rb port.Rulebook, profile model.DocsProfile) (*docsBook, error) {
	book := &docsBook{profile: profile, values: map[string]map[string][]string{}}
	head, err := ask(ctx, rb, "rulebook", "SELECT name, language, licence_rules FROM rulebook", "name", "language", "licence_rules")
	if err != nil {
		return nil, err
	}
	if len(head) != 1 {
		return nil, fmt.Errorf("%w: the rulebook table has %d rows, want one", ErrBadTables, len(head))
	}
	book.name, book.language, book.licence = head[0][0], head[0][1], head[0][2]
	book.say = wording.Formatter{Locale: book.language}
	for _, f := range profile.Fields {
		if f.Column == "" {
			continue
		}
		query, params, err := docsQuery(f)
		if err != nil {
			return nil, err
		}
		if book.values[f.Name], err = byRule(ctx, rb, f.Column, query, params...); err != nil {
			return nil, err
		}
	}
	book.credits, err = byRule(ctx, rb, "sources.attribution", `SELECT r.rule_id, s.attribution AS value
FROM rule_sources r JOIN sources s USING (source_id) ORDER BY ALL`)
	if err != nil {
		return nil, err
	}
	book.reasons, err = readReasons(ctx, rb)
	return book, err
}

// docsQuery is the SELECT of a field's values by rule. A column that a rule's
// page does not reach is refused.
func docsQuery(f model.DocsField) (string, []any, error) {
	table, column, _ := strings.Cut(f.Column, ".")
	if !docsColumn.MatchString(f.Column) {
		return "", nil, fmt.Errorf("the profile fills %q from %q, which is no column", f.Name, f.Column)
	}
	pick := "SELECT x.rule_id, CAST(y." + column + " AS VARCHAR) AS value FROM "
	switch table {
	case "rule_tags":
		if f.Dimension != "" {
			return pick + "rule_tags x JOIN rule_tags y USING (rule_id, tag_id) JOIN tags t USING (tag_id) " +
				"WHERE t.dimension_id = ? ORDER BY ALL", []any{f.Dimension}, nil
		}
		fallthrough
	case "rules", "rule_standing", "rules_in_force", "rule_reasoning", "rule_scopes", "rule_sources", "bindings", "exemptions":
		return "SELECT y.rule_id, CAST(y." + column + " AS VARCHAR) AS value FROM " + table + " y ORDER BY ALL", nil, nil
	case "sources":
		return pick + "rule_sources x JOIN sources y USING (source_id) ORDER BY ALL", nil, nil
	case "tags":
		return pick + "rule_tags x JOIN tags y USING (tag_id) ORDER BY ALL", nil, nil
	case "rulebook":
		return pick + "rules x CROSS JOIN rulebook y ORDER BY ALL", nil, nil
	}
	return "", nil, fmt.Errorf("the profile fills %q from %s, which a rule's page does not reach", f.Name, f.Column)
}

// byRule runs a query of rule and value and gathers each rule's values, each
// value once, in the query's order. NULL gives none.
func byRule(ctx context.Context, rb port.Rulebook, what, query string, params ...any) (map[string][]string, error) {
	got, err := rb.Select(ctx, query, params...)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", what, err)
	}
	out := map[string][]string{}
	for _, row := range got.Rows {
		rule, ok := row[0].(string)
		value, held := row[1].(string)
		if ok && held && !slices.Contains(out[rule], value) {
			out[rule] = append(out[rule], value)
		}
	}
	return out, nil
}

// head is the start of a page: the front matter lines given, and the title in
// the place the profile gives it.
func (b *docsBook) head(front string, title []string) string {
	heading := ""
	for _, f := range b.profile.Fields {
		if f.Name != "title" || len(title) == 0 {
			continue
		}
		switch f.Place {
		case model.DocsFrontMatter:
			front = docsFront("title", title, false) + front
		case model.DocsBody:
			heading = "# " + docsInline(strings.Join(title, ", ")) + "\n"
		case model.DocsOmitted:
		}
	}
	if front == "" {
		return heading
	}
	if heading != "" {
		heading = "\n" + heading
	}
	return "---\n" + front + "---\n" + heading
}

// listing is the manifest entry of the page at path.
func (b *docsBook) listing(path string, listed model.Rendering, credits []string) model.Rendering {
	if len(credits) == 0 {
		credits = []string{b.name}
	}
	listed.Path, listed.Language = path, b.language
	listed.Attribution = []model.Attribution{{Kind: "rules", Licence: b.licence, Text: strings.Join(credits, "; ")}}
	return listed
}

// page is the page of id in dir, named by its id, listed for the manifest with what made it. A
// page whose rules' sources credit nobody is credited to the rulebook.
func (b *docsBook) page(dir, id, text string, source []any, listed model.Rendering, credits []string) (model.DocsPage, error) {
	path, err := docsPath(dir, id)
	if err != nil {
		return model.DocsPage{}, err
	}
	listed = b.listing(path, listed, credits)
	return model.DocsPage{Path: path, Title: id, Data: []byte(text), Source: []byte(ordered.JSON(source, -1)), Rendering: listed}, nil
}
