package publish

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// The files of an export that are no page. No page takes their names: a page
// stands in a folder, but for the list of guides.
const (
	rowsFile        = "rows.json"
	guideList       = "guides.md"
	markdownNavFile = "nav.md"
	docusaurusFile  = "sidebar.json"
)

// indexes are the rows of every rule and, where the profile takes one, the
// navigation of pages. targets are where each rule is published.
func (b *docsBook) indexes(pages []model.DocsPage, targets []model.DocsTarget) []model.DocsPage {
	out := []model.DocsPage{b.ruleRows(targets)}
	switch b.profile.Nav {
	case model.DocsNavMarkdown:
		out = append(out, b.index(markdownNavFile, markdownNav(sections(pages))))
	case model.DocsNavDocusaurus:
		out = append(out, b.index(docusaurusFile, docusaurusNav(sections(pages))))
	}
	return out
}

// index is a file made from the pages alone, listed with no rule.
func (b *docsBook) index(path, data string) model.DocsPage {
	listed := b.listing(path, model.Rendering{Rules: []model.RenderingRule{}}, nil)
	return model.DocsPage{Path: path, Data: []byte(data), Source: []byte(data), Rendering: listed}
}

// ruleRows is every rule's fields as the profile takes them, by rule, the
// values as the store holds them, and its links where an address is set. A
// replaced rule's row holds the rule that replaced it and no words.
func (b *docsBook) ruleRows(targets []model.DocsTarget) model.DocsPage {
	links := map[string]model.DocsTarget{}
	for _, t := range targets {
		if t.Rule != "" {
			links[t.Rule] = t
		}
	}
	rows := ordered.NewMap(0)
	listed := model.Rendering{Rules: []model.RenderingRule{}}
	for _, f := range b.profile.Fields {
		if f.Place == model.DocsOmitted {
			listed.Omitted = append(listed.Omitted, f.Name)
		}
	}
	var credits []string
	for _, src := range b.ruled {
		row := ordered.NewMap(0)
		if src.ReplacedBy != "" {
			row.Set("replaced by", src.ReplacedBy, 0)
		} else {
			b.setFields(row, src)
		}
		for _, link := range []struct{ name, to string }{{"url", links[src.Rule].URL}, {"explorer", links[src.Rule].Explorer}} {
			if link.to != "" {
				row.Set(link.name, link.to, 0)
			}
		}
		rows.Set(src.Rule, row, 0)
		listed.Rules = append(listed.Rules, model.RenderingRule{Rule: src.Rule, Standing: src.Standing.Word})
		credits = append(credits, src.Credits...)
	}
	slices.Sort(credits)
	data := []byte(ordered.JSON(rows, 2) + "\n")
	return model.DocsPage{Path: rowsFile, Data: data, Source: data, Rendering: b.listing(rowsFile, listed, slices.Compact(credits))}
}

// setFields puts the fields of a rule into its row. A field of several values
// is a list on every row.
func (b *docsBook) setFields(row *ordered.Map, src ruleSource) {
	for _, f := range b.profile.Fields {
		values := b.fieldValues(f, src)
		switch {
		case f.Place == model.DocsOmitted || len(values) == 0:
		case listField(f.Name) || f.Column == standingColumn:
			row.Set(f.Name, docsValues(values), 0)
		default:
			row.Set(f.Name, strings.Join(values, ", "), 0)
		}
	}
}

// navSection is the pages of one folder, under its heading.
type navSection struct {
	label string
	pages []model.DocsPage
}

// sections are the pages a navigation lists, by folder, with no include file.
// A section with no page is left out.
func sections(pages []model.DocsPage) []navSection {
	var out []navSection
	for _, s := range []struct{ folder, label string }{
		{"rules", "Rules"}, {"tags", "Tags"}, {"decisions", "Decisions"},
		{"sources", "Sources"}, {"terms", "Terms"}, {"guides", "Guides"},
		{"handbook", "Handbook"},
	} {
		section := navSection{label: s.label}
		for _, p := range pages {
			// the list of guides stands beside their folder
			if p.Path == s.folder+".md" || strings.HasPrefix(p.Path, s.folder+"/") {
				section.pages = append(section.pages, p)
			}
		}
		if len(section.pages) > 0 {
			out = append(out, section)
		}
	}
	return out
}

func markdownNav(sections []navSection) string {
	var b strings.Builder
	for _, s := range sections {
		b.WriteString("- " + s.label + "\n")
		for _, p := range s.pages {
			b.WriteString("  - [" + docsInline(p.Title) + "](" + p.Path + ")\n")
		}
	}
	return b.String()
}

// docusaurusNav is the items of a sidebar, as data: a host's script reads it,
// and none is written.
func docusaurusNav(sections []navSection) string {
	items := []any{}
	for _, s := range sections {
		docs := []any{}
		for _, p := range s.pages {
			doc := ordered.NewMap(0)
			doc.Set("type", "doc", 0)
			doc.Set("id", strings.TrimSuffix(p.Path, ".md"), 0)
			doc.Set("label", docsOneLine(p.Title), 0)
			docs = append(docs, doc)
		}
		category := ordered.NewMap(0)
		category.Set("type", "category", 0)
		category.Set("label", s.label, 0)
		category.Set("items", docs, 0)
		items = append(items, category)
	}
	return ordered.JSON(items, 2) + "\n"
}
