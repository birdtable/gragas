package publish

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// uncited is the heading of the rules that cite a guide and no section of it.
const uncited = "Rules that cite this guide but no section of it"

// guide is the rows a guide's page is made from.
type guide struct {
	ID, Source, Title string
	Sections          []guideSection
}

type guideSection struct{ Heading, Body string }

type guideCite struct{ Rule, Location string }

// guideRule is the rows a rule block is made from.
type guideRule struct {
	Rule, Statement, Strength, ReplacedBy string
	Standing                              docsStanding
}

// guideBooks is what the guides of a store are made of.
type guideBooks struct {
	guides []guide
	cites  map[string][]guideCite // by source
	rules  map[string]guideRule
	credit map[string]string // a guide's source's attribution, by source
}

// guidePages are the page of every guide, the include file of every rule a
// guide carries, and the list of guides by tag.
func (b *docsBook) guidePages(ctx context.Context, rb port.Rulebook) ([]model.DocsPage, error) {
	read, err := readGuides(ctx, rb)
	if err != nil {
		return nil, err
	}
	pages := []model.DocsPage{}
	carried := map[string]bool{}
	for _, g := range read.guides {
		page, rules, err := b.guidePage(g, read)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
		for _, r := range rules {
			carried[r] = true
		}
	}
	for _, id := range sortedKeys(carried) {
		r := read.rules[id]
		block, err := ruleBlock(r)
		if err != nil {
			return nil, err
		}
		listed := model.Rendering{Rules: []model.RenderingRule{{Rule: r.Rule, Standing: r.Standing.Word}}}
		page, err := b.page("blocks", r.Rule, block, r.rows(), listed, b.credits[r.Rule])
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	list, err := b.guideList(ctx, rb)
	if err != nil {
		return nil, err
	}
	return append(pages, list), nil
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func readGuides(ctx context.Context, rb port.Rulebook) (guideBooks, error) {
	read := guideBooks{cites: map[string][]guideCite{}, rules: map[string]guideRule{}, credit: map[string]string{}}
	documents, err := ask(ctx, rb, "documents", `SELECT d.document_id, d.source_id, d.title, s.attribution
FROM documents d JOIN sources s USING (source_id) ORDER BY d.document_id`,
		"document_id", "source_id", "title", "attribution")
	if err != nil {
		return read, err
	}
	sections, err := ask(ctx, rb, "document_sections", "SELECT document_id, heading, body FROM document_sections ORDER BY document_id, n",
		"document_id", "heading", "body")
	if err != nil {
		return read, err
	}
	for _, d := range documents {
		g := guide{ID: d[0], Source: d[1], Title: d[2]}
		for _, s := range sections {
			if s[0] == g.ID {
				g.Sections = append(g.Sections, guideSection{Heading: s[1], Body: s[2]})
			}
		}
		read.guides = append(read.guides, g)
		read.credit[g.Source] = d[3]
	}
	cites, err := ask(ctx, rb, "rule_sources", "SELECT source_id, rule_id, location FROM rule_sources ORDER BY source_id, rule_id, location",
		"source_id", "rule_id", "location")
	if err != nil {
		return read, err
	}
	for _, c := range cites {
		read.cites[c[0]] = append(read.cites[c[0]], guideCite{Rule: c[1], Location: c[2]})
	}
	rules, err := ask(ctx, rb, "rule_standing", `SELECT r.rule_id, r.statement, r.strength, r.replaced_by_rule_id, s.standing,
CAST(s.is_trial AS VARCHAR) AS is_trial, CAST(s.is_blocked AS VARCHAR) AS is_blocked, CAST(s.is_unproven AS VARCHAR) AS is_unproven, CAST(s.is_warns AS VARCHAR) AS is_warns
FROM rules r JOIN rule_standing s USING (rule_id) ORDER BY r.rule_id`,
		"rule_id", "statement", "strength", "replaced_by_rule_id", "standing", "is_trial", "is_blocked", "is_unproven", "is_warns")
	if err != nil {
		return read, err
	}
	for _, r := range rules {
		read.rules[r[0]] = guideRule{Rule: r[0], Statement: r[1], Strength: r[2], ReplacedBy: r[3], Standing: standingOf(r[4:])}
	}
	return read, nil
}

// ruleBlock is a rule as a guide shows it, and as its include file holds it:
// the one and the other stand one folder below the rules' pages' parent. A
// replaced rule shows no words a reader could follow.
func ruleBlock(r guideRule) (string, error) {
	to, err := docsPath("rules", r.Rule)
	if err != nil {
		return "", err
	}
	block := "- [" + docsInline(r.Rule) + "](../" + to + ")"
	switch {
	case r.ReplacedBy != "":
		by, err := docsPath("rules", r.ReplacedBy)
		if err != nil {
			return "", err
		}
		block += "\n  - Replaced by [" + docsInline(r.ReplacedBy) + "](../" + by + ")."
	default:
		block += ": " + docsInline(r.Statement)
		if r.Strength != "" {
			block += "\n  - Strength: " + docsInline(r.Strength)
		}
	}
	return block + "\n  - Standing: " + r.Standing.shown() + "\n", nil
}

func (r guideRule) rows() []any {
	return []any{r.Rule, r.Statement, r.Strength, r.ReplacedBy, docsValues(r.Standing.words())}
}

// placed is the rules under each section of g, by the section's place in the
// guide, and the rules that cite the guide under no section of it. anchors are
// the anchors of the sections' headings.
func placed(g guide, anchors []string, cites []guideCite) (under [][]string, rest []string) {
	under = make([][]string, len(g.Sections))
	for _, c := range cites {
		found := false
		for i, s := range g.Sections {
			if c.Location != "" && (c.Location == s.Heading || c.Location == anchors[i]) {
				found = true
				if !slices.Contains(under[i], c.Rule) {
					under[i] = append(under[i], c.Rule)
				}
			}
		}
		if !found && !slices.Contains(rest, c.Rule) {
			rest = append(rest, c.Rule)
		}
	}
	return under, rest
}

// anchors are the anchors of the headings of g's sections, and every anchor
// its page has taken for them and its title.
func (g guide) anchors() (map[string]int, []string) {
	taken := map[string]int{}
	anchorOf(docsOneLine(g.Title), taken)
	anchors := make([]string, len(g.Sections))
	for i, s := range g.Sections {
		anchors[i] = anchorOf(docsOneLine(s.Heading), taken)
	}
	return taken, anchors
}

// guidePage is a guide's page and the ids of the rules it carries.
func (b *docsBook) guidePage(g guide, read guideBooks) (model.DocsPage, []string, error) {
	taken, anchors := g.anchors()
	under, rest := placed(g, anchors, read.cites[g.Source])
	if len(rest) > 0 {
		anchorOf(uncited, taken)
	}
	body := bodyWriter{own: taken}
	c := carrier{book: b, rules: read.rules, source: []any{g.ID, g.Title}, listed: []model.RenderingRule{}}
	var parts []string
	section := func(heading, text string, rules []string) error {
		blocks, err := c.blocks(rules)
		if err != nil {
			return err
		}
		parts = append(parts, "## "+heading+"\n")
		for _, p := range []string{text, blocks} {
			if p != "" {
				parts = append(parts, p)
			}
		}
		return nil
	}
	for i, s := range g.Sections {
		c.source = append(c.source, []any{s.Heading, s.Body})
		text := body.write(s.Body)
		if text != "" {
			text += "\n"
		}
		if err := section(docsInline(s.Heading), text, under[i]); err != nil {
			return model.DocsPage{}, nil, err
		}
	}
	if len(rest) > 0 {
		if err := section(uncited, "", rest); err != nil {
			return model.DocsPage{}, nil, err
		}
	}
	text := b.head("", []string{g.Title})
	if len(parts) > 0 {
		text += "\n" + strings.Join(parts, "\n")
	}
	if credit := read.credit[g.Source]; credit != "" {
		c.credits = append(c.credits, credit)
	}
	slices.Sort(c.credits)
	listed := model.Rendering{Rules: c.listed}
	page, err := b.page("guides", g.ID, text, c.source, listed, slices.Compact(c.credits))
	page.Title = g.Title
	return page, c.carried, err
}

// carrier gathers what the rule blocks of one guide bring to its page: their
// rules, their rows and their sources credits.
type carrier struct {
	book             *docsBook
	rules            map[string]guideRule
	carried, credits []string
	listed           []model.RenderingRule
	source           []any
}

// blocks are the blocks of the rules named, one after another.
func (c *carrier) blocks(rules []string) (string, error) {
	var out strings.Builder
	for _, id := range rules {
		r, held := c.rules[id]
		if !held {
			continue
		}
		block, err := ruleBlock(r)
		if err != nil {
			return "", err
		}
		out.WriteString(block)
		c.source = append(c.source, r.rows())
		if !slices.Contains(c.carried, id) {
			c.carried = append(c.carried, id)
			c.listed = append(c.listed, model.RenderingRule{Rule: id, Standing: r.Standing.Word})
			c.credits = append(c.credits, c.book.credits[id]...)
		}
	}
	return out.String(), nil
}

// guideList is every tag that has a guide, and every part's tag without one,
// which is not written yet.
func (b *docsBook) guideList(ctx context.Context, rb port.Rulebook) (model.DocsPage, error) {
	tags, err := ask(ctx, rb, "tags", "SELECT tag_id, dimension_id FROM tags ORDER BY tag_id", "tag_id", "dimension_id")
	if err != nil {
		return model.DocsPage{}, err
	}
	rows, err := ask(ctx, rb, "document_tags", `SELECT t.tag_id, d.document_id, d.title
FROM document_tags t JOIN documents d USING (document_id) ORDER BY t.tag_id, d.document_id`,
		"tag_id", "document_id", "title")
	if err != nil {
		return model.DocsPage{}, err
	}
	var text strings.Builder
	text.WriteString(b.head("", []string{"Guides"}) + "\n")
	source := []any{}
	for _, tag := range tags {
		var links []string
		for _, r := range rows {
			if r[0] != tag[0] {
				continue
			}
			to, err := docsPath("guides", r[1])
			if err != nil {
				return model.DocsPage{}, err
			}
			links = append(links, "["+docsInline(r[2])+"]("+to+")")
			source = append(source, docsValues(r))
		}
		shown := b.say.List(links)
		if len(links) == 0 {
			if tag[1] != model.PartDimension {
				continue
			}
			shown = "not written"
			source = append(source, []any{tag[0]})
		}
		text.WriteString("- " + docsInline(tag[0]) + ": " + shown + "\n")
	}
	page := model.DocsPage{Path: guideList, Title: "Guides", Data: []byte(text.String()), Source: []byte(ordered.JSON(source, -1))}
	page.Rendering = b.listing(page.Path, model.Rendering{Rules: []model.RenderingRule{}}, nil)
	return page, nil
}
