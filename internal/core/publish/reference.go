package publish

import (
	"context"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// referencePages are the pages of every decision, source and term.
func (b *docsBook) referencePages(ctx context.Context, rb port.Rulebook) ([]model.DocsPage, error) {
	book, err := readReferences(ctx, rb)
	if err != nil {
		return nil, err
	}
	// a rule cites a decision in its reasoning, or through a source of the
	// kind own-decision whose locator names it
	decided, err := byRule(ctx, rb, "the rules of decisions", `SELECT decision, rule_id AS value FROM (
SELECT decision, rule_id FROM rule_reasoning WHERE decision IS NOT NULL
UNION SELECT regexp_replace(s.locator, '^decision:', ''), r.rule_id FROM rule_sources r JOIN sources s USING (source_id)
WHERE s.kind = 'own-decision') ORDER BY ALL`)
	if err != nil {
		return nil, err
	}
	cited, err := byRule(ctx, rb, "rule_sources", "SELECT source_id, rule_id AS value FROM rule_sources ORDER BY ALL")
	if err != nil {
		return nil, err
	}
	// every rule's words, whatever its status, with its standing
	prose, err := ask(ctx, rb, "rules", `SELECT r.rule_id, concat_ws(' ', r.statement, g.definition) AS prose, s.standing,
CAST(s.is_trial AS VARCHAR) AS is_trial, CAST(s.is_blocked AS VARCHAR) AS is_blocked, CAST(s.is_unproven AS VARCHAR) AS is_unproven, CAST(s.is_warns AS VARCHAR) AS is_warns
FROM rules r JOIN rule_standing s USING (rule_id) LEFT JOIN rule_reasoning g USING (rule_id) ORDER BY r.rule_id`,
		"rule_id", "prose", "standing", "is_trial", "is_blocked", "is_unproven", "is_warns")
	if err != nil {
		return nil, err
	}
	pages := []model.DocsPage{}
	add := func(page model.DocsPage, err error) error {
		pages = append(pages, page)
		return err
	}
	for _, d := range book.decisions {
		if err := add(b.decisionPage(d, decided[d.Slug])); err != nil {
			return nil, err
		}
	}
	for _, s := range book.sources {
		if err := add(b.sourcePage(s, cited[s.Slug])); err != nil {
			return nil, err
		}
	}
	for _, t := range book.terms {
		if err := add(b.termPage(t, usersOf(t, prose))); err != nil {
			return nil, err
		}
	}
	return pages, nil
}

// termUser is a rule that uses a term.
type termUser struct {
	rule     string
	standing docsStanding
}

// usersOf are the rules whose statement or definition uses the term. rows hold
// a rule's id, its words and its standing's cells.
func usersOf(t model.Term, rows [][]string) []termUser {
	words := termWords(t.Slug)
	var out []termUser
	for _, r := range rows {
		if termUsed(words, r[1]) {
			out = append(out, termUser{rule: r[0], standing: standingOf(r[2:])})
		}
	}
	return out
}

// refPage gathers a decision's, source's or term's page: the lines of its
// fields, its paragraphs and its lists of links.
type refPage struct {
	fields, text strings.Builder
	// source are the rows, as they are added.
	source []any
	// rules are those whose standing the page shows.
	rules []model.RenderingRule
	err   error
}

func (p *refPage) field(label, value string) {
	p.source = append(p.source, []any{label, value})
	if value != "" {
		p.fields.WriteString("- " + label + ": " + docsInline(value) + "\n")
	}
}

// unlinked is a field whose value no host makes a link of: an address is
// written as code.
func (p *refPage) unlinked(label, value string) {
	p.source = append(p.source, []any{label, value})
	if value != "" {
		shown := docsInline(value)
		// a host finds addresses again in decoded text, but none in code
		if strings.Contains(value, "://") || strings.Contains(value, "www.") {
			shown = codeSpan(docsOneLine(value), false)
		}
		p.fields.WriteString("- " + label + ": " + shown + "\n")
	}
}

func (p *refPage) paragraph(heading, value string) {
	p.source = append(p.source, []any{heading, value})
	if value == "" {
		return
	}
	if heading != "" {
		p.text.WriteString("\n## " + heading + "\n")
	}
	p.text.WriteString("\n" + docsInline(value) + "\n")
}

// list is a heading over one item for each id: a link to its page in dir, or
// the id's words where dir is empty. A list with no item says empty, or is left
// out when empty says nothing.
func (p *refPage) list(heading, dir, empty string, ids []string) {
	p.source = append(p.source, []any{heading, docsValues(ids)})
	items := make([]string, len(ids))
	for i, id := range ids {
		items[i] = docsInline(id)
		if dir != "" {
			items[i] = p.link(dir, id)
		}
	}
	p.items(heading, empty, items)
}

// link is a link to the page of id in dir from a page of a folder beside it.
func (p *refPage) link(dir, id string) string {
	to, err := docsPath(dir, id)
	if err != nil {
		p.err = err
	}
	return "[" + docsInline(id) + "](../" + to + ")"
}

func (p *refPage) items(heading, empty string, items []string) {
	if len(items) == 0 && empty == "" {
		return
	}
	p.text.WriteString("\n## " + heading + "\n\n")
	if len(items) == 0 {
		p.text.WriteString(empty + "\n")
	}
	for _, item := range items {
		p.text.WriteString("- " + item + "\n")
	}
}

// done is the page of id in dir under title, listed for the manifest.
func (b *docsBook) done(p *refPage, dir, id, title string) (model.DocsPage, error) {
	if p.err != nil {
		return model.DocsPage{}, p.err
	}
	text := b.head("", []string{title})
	if p.fields.Len() > 0 {
		text += "\n" + p.fields.String()
	}
	source := append([]any{id, title}, p.source...)
	if p.rules == nil {
		p.rules = []model.RenderingRule{}
	}
	page, err := b.page(dir, id, text+p.text.String(), source, model.Rendering{Rules: p.rules}, nil)
	page.Title = title
	return page, err
}

func (b *docsBook) decisionPage(d model.Decision, rules []string) (model.DocsPage, error) {
	var p refPage
	p.field("Decided by", d.Who)
	p.field("Decided on", b.date(d.Date))
	for _, other := range []struct{ label, id string }{{"Supersedes", d.Supersedes}, {"Superseded by", d.SupersededBy}} {
		p.source = append(p.source, []any{other.label, other.id})
		if other.id == "" {
			continue
		}
		p.fields.WriteString("- " + other.label + ": " + p.link("decisions", other.id) + "\n")
	}
	p.paragraph("", d.Text)
	p.list("Rejected", "", "", d.Rejected)
	cites := model.Cites{}
	if d.Cites != nil {
		cites = *d.Cites
	}
	rests := make([]string, len(cites.Rules))
	for i, r := range cites.Rules {
		rests[i] = string(r)
	}
	p.list("Sources it rests on", "sources", "", cites.Sources)
	p.list("Rules it rests on", "rules", "", rests)
	p.list("Bindings it rests on", "", "", cites.Bindings)
	p.list("Rules that cite it", "rules", "No rule cites this decision.", rules)
	return b.done(&p, "decisions", d.Slug, d.Title)
}

func (b *docsBook) sourcePage(s model.Source, rules []string) (model.DocsPage, error) {
	var p refPage
	p.field("Kind", string(s.Kind))
	// the locator is text, never a link: it is the rulebook's own words
	p.unlinked("Where", s.Locator)
	p.field("Attribution", s.Attribution)
	p.field("Verified", b.date(s.Verified))
	p.list("Rules that cite it", "rules", "No rule cites this source.", rules)
	title := s.Title
	if title == "" {
		title = s.Slug
	}
	return b.done(&p, "sources", s.Slug, title)
}

func (b *docsBook) termPage(t model.Term, users []termUser) (model.DocsPage, error) {
	var p refPage
	p.field("Literal", t.Literal)
	p.field("Status", string(t.Status))
	p.paragraph("", t.Definition)
	items := make([]string, len(users))
	for i, u := range users {
		items[i] = p.link("rules", u.rule) + ": " + u.standing.shown()
		p.rules = append(p.rules, model.RenderingRule{Rule: u.rule, Standing: u.standing.Word})
		p.source = append(p.source, []any{u.rule, docsValues(u.standing.words())})
	}
	p.items("Rules that use it", "No rule uses this term.", items)
	return b.done(&p, "terms", t.Slug, t.Slug)
}

// date is a day the store holds as YYYY-MM-DD, said in the rulebook's
// language; other text stays as it is.
func (b *docsBook) date(value string) string {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	return b.say.Date(day)
}
