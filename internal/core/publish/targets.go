package publish

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// linker makes the targets of one export.
type linker struct {
	base, explorer string
	// held are the paths of the export's pages.
	held    map[string][]byte
	targets []model.DocsTarget
	bad     []Finding
}

// DocsTargets are where each rule's page and each guide's section is published,
// by the rulebook's addresses and the profile's URL patterns, and a finding for
// each link to a page that pages, the export's, does not hold. No address is
// guessed: without a base URL there is no link.
func DocsTargets(ctx context.Context, rb port.Rulebook, profile model.DocsProfile, pages []model.DocsPage) ([]model.DocsTarget, []Finding, error) {
	head, err := ask(ctx, rb, "rulebook", "SELECT docs_url, explorer_url FROM rulebook", "docs_url", "explorer_url")
	if err != nil {
		return nil, nil, fmt.Errorf("docs targets: %w", err)
	}
	if len(head) != 1 {
		return nil, nil, fmt.Errorf("docs targets: %w: the rulebook table has %d rows, want one", ErrBadTables, len(head))
	}
	l := &linker{base: strings.TrimRight(head[0][0], "/"), explorer: head[0][1],
		held: map[string][]byte{}, targets: []model.DocsTarget{}}
	for _, p := range pages {
		l.held[p.Path] = p.Data
	}
	if strings.Contains(l.explorer, "#") {
		l.bad = append(l.bad, Finding{Entity: "rulebook", Msg: "explorer_url holds a \"#\", which a route of the explorer cannot follow: no explorer link is made"})
	}
	if err := l.rules(ctx, rb, profile.RuleURL); err != nil {
		return nil, nil, fmt.Errorf("docs targets: %w", err)
	}
	if err := l.sections(ctx, rb, profile.GuideURL); err != nil {
		return nil, nil, fmt.Errorf("docs targets: %w", err)
	}
	return l.targets, l.bad, nil
}

func (l *linker) rules(ctx context.Context, rb port.Rulebook, pattern string) error {
	ids, err := ask(ctx, rb, "rules", "SELECT rule_id FROM rules ORDER BY rule_id", "rule_id")
	if err != nil {
		return err
	}
	values := map[string]map[string][]string{}
	for _, hole := range docsHole.FindAllStringSubmatch(pattern, -1) {
		query, params, err := docsQuery(model.DocsField{Name: "the rule's URL", Column: hole[1]})
		if err != nil {
			return err
		}
		if values[hole[1]], err = byRule(ctx, rb, hole[1], query, params...); err != nil {
			return err
		}
	}
	for _, row := range ids {
		id := row[0]
		held := map[string]string{}
		for column, of := range values {
			if got := of[id]; len(got) == 1 {
				held[column] = got[0]
			}
		}
		t := model.DocsTarget{Rule: id}
		t.Explorer = model.ExplorerLink(l.explorer, model.RuleID(id))
		t.URL = l.link(id, pattern, held)
		l.targets = append(l.targets, t)
	}
	return nil
}

func (l *linker) sections(ctx context.Context, rb port.Rulebook, pattern string) error {
	for _, hole := range docsHole.FindAllStringSubmatch(pattern, -1) {
		if !slices.Contains([]string{"documents.document_id", "document_sections.heading"}, hole[1]) {
			return fmt.Errorf("the guide's URL pattern takes %s, and a section has a document and a heading", hole[1])
		}
	}
	read, err := readGuides(ctx, rb)
	if err != nil {
		return err
	}
	for _, g := range read.guides {
		anchors, err := l.anchors(g)
		if err != nil {
			return err
		}
		for _, anchor := range anchors {
			// the manifest cannot list it, and a cut one leads elsewhere
			if tooLong(anchor) {
				continue
			}
			t := model.DocsTarget{Guide: g.ID, Anchor: anchor}
			t.URL = l.link(g.ID+"#"+anchor, pattern, map[string]string{
				"documents.document_id": g.ID, "document_sections.heading": anchor})
			l.targets = append(l.targets, t)
		}
	}
	return nil
}

// anchors are the anchors of g's sections as its page has them: the page's
// headings of the second level, in order, since a body's stand below them. A
// heading inside a body takes a number from an equal section after it. Without
// the page they are those of the sections' headings alone.
func (l *linker) anchors(g guide) ([]string, error) {
	_, anchors := g.anchors()
	path, err := docsPath("guides", g.ID)
	if err != nil {
		return nil, err
	}
	page, held := l.held[path]
	if !held {
		return anchors, nil
	}
	n := 0
	for _, h := range headings(page) {
		if h.level == 2 && n < len(anchors) {
			anchors[n] = h.anchor
			n++
		}
	}
	return anchors, nil
}

// link is pattern filled with values under the base URL, "" without a base or
// with a hole no value fills. A link to a page the export does not hold is a
// finding of entity.
func (l *linker) link(entity, pattern string, values map[string]string) string {
	if l.base == "" || pattern == "" {
		return ""
	}
	filled := true
	fill := func(s string, escape func(string) string) string {
		return docsHole.ReplaceAllStringFunc(s, func(hole string) string {
			column := strings.Trim(hole, "{}")
			v := model.Shown(values[column])
			// an id that names a page stands as the page's file does
			if v != "" && (column == "rules.rule_id" || column == "documents.document_id") {
				v = pageName(v)
			}
			// a dot segment would lead out of the base URL
			filled = filled && v != "" && v != "." && v != ".."
			return escape(v)
		})
	}
	to := fill(pattern, url.PathEscape)
	page, _, _ := strings.Cut(pattern, "#")
	for _, end := range []string{"/", ".md", ".mdx", ".html"} {
		page = strings.TrimSuffix(page, end)
	}
	page = fill(page, func(v string) string { return v }) + ".md"
	if !filled {
		return ""
	}
	to = l.base + "/" + to
	if _, held := l.held[page]; !held {
		l.bad = append(l.bad, Finding{Entity: entity, Msg: "the link " + to + " is to a page the export does not hold"})
	}
	return to
}
