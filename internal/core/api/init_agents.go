package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// agentIndexQuery is the name of the shipped query of the index's subjects.
const agentIndexQuery = "agent-index"

// AgentIndex is the index file of harness for the project rb was loaded with
// (LoadFacts): the harness says where it goes, and the rows of the shipped
// query what it holds. It writes nothing.
func AgentIndex(ctx context.Context, assets port.Assets, rb port.Rulebook, harness plugin.HarnessSpec) (model.AgentFile, error) {
	got, err := RunSaved(ctx, assets, rb, nil, agentIndexQuery)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the agent index: %w", err)
	}
	subjects := make([]model.IndexSubject, len(got.Rows))
	for i, r := range got.Rows {
		if subjects[i], err = indexSubject(r); err != nil {
			return model.AgentFile{}, fmt.Errorf("the agent index: %w", err)
		}
	}
	return model.AgentFile{
		Path: path.Join(harness.Folder, harness.Index),
		Text: project.AgentIndex(subjects, project.AgentIndexBudget),
	}, nil
}

// agentRulesQuery is the name of the shipped query of the rule files' rules.
const agentRulesQuery = "agent-rules"

// AgentRules are the rule files of harness for the project rb was loaded with,
// one for each part and set of file tags that has a rule no tool is proven to
// check. rb holds the standing facts where its loader handed the proof rows
// over; without them nothing reads as proven, so a loader with no proof grid
// says so. It writes nothing.
func AgentRules(ctx context.Context, assets port.Assets, rb port.Rulebook, harness plugin.HarnessSpec) ([]model.AgentFile, error) {
	got, err := RunSaved(ctx, assets, rb, nil, agentRulesQuery)
	if err != nil {
		return nil, fmt.Errorf("the agent rule files: %w", err)
	}
	var groups []model.RuleGroup
	for _, r := range got.Rows {
		var c [8]string
		ok := len(r) == len(c)
		for i := 0; ok && i < len(c); i++ {
			c[i], ok = r[i].(string)
		}
		if !ok {
			return nil, fmt.Errorf("the agent rule files: a row of %s is %v, not %d texts", agentRulesQuery, r, len(c))
		}
		tags, excluded := cellLines(c[2]), cellLines(c[3])
		if n := len(groups); n == 0 || groups[n-1].Part != c[1] || !slices.Equal(groups[n-1].Tags, tags) || !slices.Equal(groups[n-1].Excluded, excluded) {
			groups = append(groups, model.RuleGroup{Rulebook: c[0], Part: c[1], Tags: tags, Excluded: excluded, Patterns: cellLines(c[4])})
		}
		g := &groups[len(groups)-1]
		g.Rules = append(g.Rules, model.GroupRule{ID: c[5], Statement: c[6], Page: model.RulePage(c[7], model.RuleID(c[5]))})
	}
	return project.AgentRules(groups, harness, project.AgentRulesBudget), nil
}

// cellLines are the lines of a cell that holds one value a line, none for "".
func cellLines(cell string) []string {
	if cell == "" {
		return nil
	}
	return strings.Split(cell, "\n")
}

// indexSubject is one row of the agent-index query: dimension, tag, rules,
// rules no tool checks, whether a guide is filed under the tag, whether the
// rules govern no source file, and the rules no tool checks, one a line.
func indexSubject(r []any) (model.IndexSubject, error) {
	if len(r) != 7 {
		return model.IndexSubject{}, fmt.Errorf("a row of %s holds %d cells, not 7", agentIndexQuery, len(r))
	}
	dim, ok1 := r[0].(string)
	tag, ok2 := r[1].(string)
	rules, ok3 := r[2].(int64)
	unchecked, ok4 := r[3].(int64)
	guide, ok5 := r[4].(bool)
	repo, ok6 := r[5].(bool)
	open, ok7 := r[6].(string)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 {
		return model.IndexSubject{}, fmt.Errorf("a row of %s is %v, not two texts, two counts, two truths and a text", agentIndexQuery, r)
	}
	out := model.IndexSubject{Dimension: dim, Tag: tag, Rules: int(rules), Unchecked: int(unchecked), Guide: guide, Repository: repo}
	if open != "" {
		out.Open = strings.Split(open, "\n")
	}
	return out, nil
}
