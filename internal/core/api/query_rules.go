package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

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
}

// ruled answers the rules for the files of in from rb, which
// it closes. The answer is grouped by the scope that held, held to the size
// guard, and rendered as q asks, each listed name hidden.
func ruled(ctx context.Context, assets port.Assets, rb port.Rulebook, own fs.FS, in filesAsk) (model.QueryAnswer, error) {
	q, files, names := in.q, in.files, in.names
	settings, findings, err := settingsOf(ctx, rb, own, q.Flags)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	got, err := RulesForFiles(ctx, assets, rb, files, q.All)
	if err != nil {
		return model.QueryAnswer{}, errors.Join(err, rb.Close())
	}
	if err := rb.Close(); err != nil {
		return model.QueryAnswer{}, fmt.Errorf("close the store: %w", err)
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
	if q.Next != nil && names != nil && holdsName(names, q) {
		o.Next = func(offset int) string { return fmt.Sprintf("the same command with --offset %d", offset) }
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
	return model.QueryAnswer{Findings: findings, Rules: rules}, nil
}

// maskGrouped hides each listed name of the grouped answer.
func maskGrouped(names *format.Names, g *answer.Grouped) {
	if names == nil {
		return
	}
	for i := range g.Unknown {
		g.Unknown[i] = names.Mask(g.Unknown[i])
	}
	for i := range g.Groups {
		group := &g.Groups[i]
		group.ID, group.Description = names.Mask(group.ID), names.Mask(group.Description)
		for j := range group.Tags {
			group.Tags[j] = names.Mask(group.Tags[j])
		}
		for j := range group.Rows {
			group.Rows[j].ID, group.Rows[j].Text = names.Mask(group.Rows[j].ID), names.Mask(group.Rows[j].Text)
		}
	}
}
