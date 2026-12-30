package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// filesAsk is a query of files alone: what was asked, its paths as the
// project has them, and the listed names.
type filesAsk struct {
	q     model.QueryAsk
	files []string
	names *format.Names
	// folder is the --try-rulebook folder, "" without one.
	folder string
	// base is what the answer holds beside its rules.
	base model.QueryAnswer
}

// ruled answers the rules for the files of in from f. The answer is grouped by
// the scope that held, held to the size guard, and rendered as q asks, each
// listed name hidden. It follows the rule of every query where a package that
// holds one of the files declares no tag a dimension asks for: refused, or
// answered with the number of rules not decided.
func ruled(ctx context.Context, assets port.Assets, f loadedFacts, own fs.FS, in filesAsk) (model.QueryAnswer, error) {
	q, files, names := in.q, in.files, in.names
	settings, findings, err := settingsOf(ctx, f.rb, own, q.Flags, names)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	got, err := RulesForFiles(ctx, assets, f.rb, files, q.All)
	if err != nil {
		return model.QueryAnswer{}, err
	}
	out, err := judgedFiles(ctx, f, files, model.QueryAnswer{Findings: findings})
	if err != nil || out.Refused != "" {
		return out, err
	}
	rules := &model.QueryRules{Groups: len(got.Groups)}
	for _, g := range got.Groups {
		rules.Rows += len(g.Rows)
	}
	if q.Offset > rules.Rows {
		return model.QueryAnswer{}, pastAnswer(q.Offset, rules.Rows)
	}
	maskGrouped(names, &got)
	o := answer.Options{Limit: settings.SizeGuard.Value, Offset: q.Offset, Next: q.Next}
	if q.Next != nil && nextHidden(names, q, in.folder) {
		o.Next = func(offset int) string { return fmt.Sprintf("the same command with --offset %d", offset) }
	}
	o.Short = &rules.Cut
	if q.Printed != nil {
		o.Printed = func(text string) string { return printedRules(in, out, *rules, text) }
	}
	if q.JSON {
		rules.Text, err = got.JSON(o)
	} else {
		var text string
		text, err = got.Text(o)
		rules.Text = []byte(text)
	}
	if err != nil {
		return model.QueryAnswer{}, fmt.Errorf("the rules for the files: %w", err)
	}
	out.Rules = rules
	return out, nil
}

// printedRules is all a hook prints for the rules rendered as text.
func printedRules(in filesAsk, out model.QueryAnswer, rules model.QueryRules, text string) string {
	page := in.base
	page.Findings, page.Undecided, page.Undeclared = slices.Clone(out.Findings), out.Undecided, out.Undeclared
	page.Nested = slices.Clone(page.Nested)
	rules.Text, rules.Cut = []byte(text), false
	page.Rules = &rules
	return in.q.Printed(maskAnswer(in.names, page))
}

// maskGrouped hides a login in an address and each listed name of the grouped
// answer.
func maskGrouped(names *format.Names, g *answer.Grouped) {
	say := rowSay(names)
	for i := range g.Unknown {
		g.Unknown[i] = say(g.Unknown[i])
	}
	// two ids that hide to one text are numbered: each group is its own key
	seen := map[string]int{}
	for i := range g.Groups {
		group := &g.Groups[i]
		group.ID, group.Description = say(group.ID), say(group.Description)
		if seen[group.ID]++; seen[group.ID] > 1 {
			group.ID = fmt.Sprintf("%s (%d)", group.ID, seen[group.ID])
		}
		for j := range group.Tags {
			group.Tags[j] = say(group.Tags[j])
		}
		for j := range group.Rows {
			row := &group.Rows[j]
			row.ID, row.Text = say(row.ID), say(row.Text)
			// a row in two groups shares its exemptions, so they are copied
			row.Except = slices.Clone(row.Except)
			for k, e := range row.Except {
				row.Except[k] = answer.Exemption{Paths: say(e.Paths), Reason: say(e.Reason)}
			}
		}
	}
}
