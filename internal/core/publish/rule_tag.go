package publish

import (
	"context"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ruleSource is the rows a rule's page is made from.
type ruleSource struct {
	Rule       string
	Standing   docsStanding
	ReplacedBy string
	Fields     []docsValue
	Credits    []string
	Why        ruleReason
	Pairs      []model.RulePair
}

type docsValue struct {
	Field, Place string
	Values       []string
}

func (b *docsBook) rulePages(ctx context.Context, rb port.Rulebook) ([]model.DocsPage, error) {
	rows, err := ask(ctx, rb, "rule_standing", `SELECT r.rule_id, r.replaced_by_rule_id, s.standing,
CAST(s.is_trial AS VARCHAR) AS is_trial, CAST(s.is_blocked AS VARCHAR) AS is_blocked, CAST(s.is_unproven AS VARCHAR) AS is_unproven, CAST(s.is_warns AS VARCHAR) AS is_warns
FROM rules r JOIN rule_standing s USING (rule_id) ORDER BY r.rule_id`,
		"rule_id", "replaced_by_rule_id", "standing", "is_trial", "is_blocked", "is_unproven", "is_warns")
	if err != nil {
		return nil, err
	}
	pages := []model.DocsPage{}
	for _, r := range rows {
		src := ruleSource{Rule: r[0], ReplacedBy: r[1], Standing: standingOf(r[2:]), Credits: b.credits[r[0]],
			Why: b.reasons[r[0]], Pairs: b.pairs[r[0]]}
		b.ruled = append(b.ruled, src)
		page, err := b.rulePage(src)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

// standingOf reads the five cells standing, is_trial, is_blocked, is_unproven,
// is_warns.
func standingOf(cells []string) docsStanding {
	return docsStanding{Word: cells[0], Trial: cells[1] == "true", Blocked: cells[2] == "true", Unproven: cells[3] == "true", Warns: cells[4] == "true"}
}

// rulePage is a rule's page. A replaced rule's page holds its id and the way to
// the rule that replaced it, and no words a reader could follow instead.
func (b *docsBook) rulePage(src ruleSource) (model.DocsPage, error) {
	listed := model.Rendering{Rules: []model.RenderingRule{{Rule: src.Rule, Standing: src.Standing.Word}}}
	if src.ReplacedBy != "" {
		// the page shows neither, so its source holds neither
		src.Why, src.Pairs = ruleReason{}, nil
		to, err := docsPath("rules", src.ReplacedBy)
		if err != nil {
			return model.DocsPage{}, err
		}
		text := b.head("", []string{src.Rule}) +
			"\nReplaced by [" + docsInline(src.ReplacedBy) + "](" + strings.TrimPrefix(to, "rules/") + ").\n"
		return b.page("rules", src.Rule, text, src.rows(), listed, src.Credits)
	}
	var front, description, list strings.Builder
	var title []string
	for _, f := range b.profile.Fields {
		values := b.fieldValues(f, src)
		src.Fields = append(src.Fields, docsValue{Field: f.Name, Place: string(f.Place), Values: values})
		switch {
		case f.Place == model.DocsOmitted:
			listed.Omitted = append(listed.Omitted, f.Name)
		case f.Name == "title":
			title = values
		case len(values) == 0:
		case f.Place == model.DocsFrontMatter:
			front.WriteString(docsFront(f.Name, values, listField(f.Name)))
		case f.Name == "description":
			description.WriteString("\n" + docsInline(strings.Join(values, ", ")) + "\n")
		default:
			list.WriteString("- " + strings.ToUpper(f.Name[:1]) + f.Name[1:] + ": " + b.shownValues(f, src, values) + "\n")
		}
	}
	text := b.head(front.String(), title) + description.String()
	if list.Len() > 0 {
		text += "\n" + list.String()
	}
	explained, err := explanation(src.Why, src.Pairs)
	if err != nil {
		return model.DocsPage{}, err
	}
	page, err := b.page("rules", src.Rule, text+explained, src.rows(), listed, src.Credits)
	if len(title) > 0 {
		page.Title = strings.Join(title, ", ")
	}
	return page, err
}

// standingColumn is the column a field takes the standing from: its value is
// the standing's word and the words of the rule's marks.
const standingColumn = "rule_standing.standing"

func (b *docsBook) fieldValues(f model.DocsField, src ruleSource) []string {
	switch {
	case f.Value != "":
		return []string{f.Value}
	case f.Column == standingColumn:
		return src.Standing.words()
	}
	var out []string
	for _, v := range b.values[f.Name][src.Rule] {
		out = append(out, model.Shown(v))
	}
	return out
}

// shownValues are a field's values as a line of the body holds them.
func (b *docsBook) shownValues(f model.DocsField, src ruleSource, values []string) string {
	if f.Column == standingColumn {
		return src.Standing.shown()
	}
	shown := make([]string, len(values))
	for i, v := range values {
		shown[i] = docsInline(v)
	}
	return b.say.List(shown)
}

func (s ruleSource) rows() []any {
	fields := make([]any, len(s.Fields))
	for i, f := range s.Fields {
		fields[i] = []any{f.Field, f.Place, docsValues(f.Values)}
	}
	return []any{s.Rule, docsValues(s.Standing.words()), s.ReplacedBy, fields, docsValues(s.Credits), s.Why.reasonRows(), pairRows(s.Pairs)}
}

// listField answers whether a field may hold several values, so that a host
// reads one type for it on every page.
func listField(name string) bool {
	return name == "owner" || name == "enforced by" || name == "sources" || name == "attribution"
}

// tagSource is the rows a tag's page is made from.
type tagSource struct {
	Tag, Description string
	TitlePlace       string
	Rules            []tagRule
}

type tagRule struct {
	Rule, Statement, Strength string
	Standing                  docsStanding
	Credits                   []string
}

// tagPages are the pages of every tag, a part's among them, each with the rules
// in force filed under it.
func (b *docsBook) tagPages(ctx context.Context, rb port.Rulebook) ([]model.DocsPage, error) {
	tags, err := ask(ctx, rb, "tags", "SELECT tag_id, description FROM tags ORDER BY tag_id", "tag_id", "description")
	if err != nil {
		return nil, err
	}
	rows, err := ask(ctx, rb, "rule_tags", `SELECT t.tag_id, r.rule_id, r.statement, r.strength, s.standing,
CAST(s.is_trial AS VARCHAR) AS is_trial, CAST(s.is_blocked AS VARCHAR) AS is_blocked, CAST(s.is_unproven AS VARCHAR) AS is_unproven, CAST(s.is_warns AS VARCHAR) AS is_warns
FROM rule_tags t JOIN rules_in_force f USING (rule_id) JOIN rule_standing s USING (rule_id) JOIN rules r USING (rule_id)
ORDER BY t.tag_id, r.rule_id`,
		"tag_id", "rule_id", "statement", "strength", "standing", "is_trial", "is_blocked", "is_unproven", "is_warns")
	if err != nil {
		return nil, err
	}
	filed := map[string][]tagRule{}
	for _, r := range rows {
		filed[r[0]] = append(filed[r[0]], tagRule{Rule: r[1], Statement: r[2], Strength: r[3], Standing: standingOf(r[4:]),
			Credits: b.credits[r[1]]})
	}
	title := ""
	for _, f := range b.profile.Fields {
		if f.Name == "title" {
			title = string(f.Place)
		}
	}
	pages := []model.DocsPage{}
	for _, tag := range tags {
		page, err := b.tagPage(tagSource{Tag: tag[0], Description: tag[1], TitlePlace: title, Rules: filed[tag[0]]})
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}

func (s tagSource) rows() []any {
	rules := make([]any, len(s.Rules))
	for i, r := range s.Rules {
		rules[i] = []any{r.Rule, r.Statement, r.Strength, docsValues(r.Standing.words()), docsValues(r.Credits)}
	}
	return []any{s.Tag, s.Description, s.TitlePlace, rules}
}

func (b *docsBook) tagPage(src tagSource) (model.DocsPage, error) {
	var text strings.Builder
	text.WriteString(b.head("", []string{src.Tag}))
	if src.Description != "" {
		text.WriteString("\n" + docsInline(src.Description) + "\n")
	}
	if len(src.Rules) == 0 {
		text.WriteString("\nNo rule in force is filed under this tag.\n")
	} else {
		text.WriteString("\n| Rule | Statement | Strength | Standing |\n| --- | --- | --- | --- |\n")
	}
	listed := model.Rendering{Rules: []model.RenderingRule{}}
	var credits []string
	for _, r := range src.Rules {
		credits = append(credits, r.Credits...)
		to, err := docsPath("rules", r.Rule)
		if err != nil {
			return model.DocsPage{}, err
		}
		text.WriteString("| [" + docsInline(r.Rule) + "](../" + to + ") | " + docsInline(r.Statement) + " | " +
			docsInline(r.Strength) + " | " + r.Standing.shown() + " |\n")
		listed.Rules = append(listed.Rules, model.RenderingRule{Rule: r.Rule, Standing: r.Standing.Word})
	}
	slices.Sort(credits)
	return b.page("tags", src.Tag, text.String(), src.rows(), listed, slices.Compact(credits))
}
