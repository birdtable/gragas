package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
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
func AgentIndex(ctx context.Context, assets port.Assets, rb port.Rulebook, harness plugin.HarnessSpec, said AgentSaid) (model.AgentFile, error) {
	got, err := RunSaved(ctx, assets, rb, nil, agentIndexQuery)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the agent index: %w", err)
	}
	subjects := make([]model.IndexSubject, len(got.Rows))
	for i, r := range got.Rows {
		if subjects[i], err = indexSubject(r); err != nil {
			return model.AgentFile{}, fmt.Errorf("the agent index: %w", err)
		}
		for j, open := range subjects[i].Open {
			id, statement, _ := strings.Cut(open, ": ")
			subjects[i].Open[j] = id + ": " + said.statement(id, statement)
		}
	}
	budget, err := agentFileBudget(ctx, rb, project.AgentIndexBudget)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the agent index: %w", err)
	}
	return model.AgentFile{
		Path: path.Join(harness.Folder, harness.Index),
		Text: project.AgentIndex(subjects, budget),
	}, nil
}

// agentRulesQuery is the name of the shipped query of the rule files' rules.
const agentRulesQuery = "agent-rules"

const reviewRulesQuery = "review-rules"

// AgentRules are the rule files of harness for the project rb was loaded with,
// one for each part and set of file tags that has a rule no tool is proven to
// check. rb holds the standing facts where its loader handed the proof rows
// over; without them nothing reads as proven, so a loader with no proof grid
// says so. It writes nothing.
func AgentRules(ctx context.Context, assets port.Assets, rb port.Rulebook, harness plugin.HarnessSpec, said AgentSaid) ([]model.AgentFile, error) {
	got, err := RunSaved(ctx, assets, rb, nil, agentRulesQuery)
	if err != nil {
		return nil, fmt.Errorf("the agent rule files: %w", err)
	}
	out, err := leftOutEverywhere(ctx, rb)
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
		if out[c[5]] {
			continue
		}
		tags, excluded := cellLines(c[2]), cellLines(c[3])
		of := model.RuleGroup{Rulebook: c[0], Part: c[1], Tags: tags, Excluded: excluded, Patterns: cellLines(c[4])}
		groups = inGroup(groups, of, model.GroupRule{ID: c[5], Statement: said.statement(c[5], c[6]), Page: model.RulePage(c[7], model.RuleID(strings.TrimPrefix(c[5], c[0]+":")))})
	}
	budget, err := agentFileBudget(ctx, rb, project.AgentRulesBudget)
	if err != nil {
		return nil, fmt.Errorf("the agent rule files: %w", err)
	}
	files, err := project.AgentRules(groups, harness, budget)
	if err != nil {
		return nil, fmt.Errorf("the agent rule files: %w", err)
	}
	return files, nil
}

// leftOutEverywhere are the rules the project leaves out of every package they
// apply to, as a skip of the whole project does, or takes in none. A rule left
// out of one folder is not among them.
func leftOutEverywhere(ctx context.Context, rb port.Rulebook) (map[string]bool, error) {
	got, err := rb.Select(ctx, "SELECT rule_id FROM rule_answers GROUP BY rule_id HAVING bool_and(verdict IN ('left_out', 'not_taken'))")
	if err != nil {
		return nil, fmt.Errorf("read the rules left out: %w", err)
	}
	out := make(map[string]bool, len(got.Rows))
	for _, r := range got.Rows {
		if len(r) > 0 {
			if id, ok := r[0].(string); ok {
				out[id] = true
			}
		}
	}
	return out, nil
}

// inGroup is groups with rule in the last of them, which of begins where it has
// another part or other tags. The rows come ordered by both.
func inGroup(groups []model.RuleGroup, of model.RuleGroup, rule model.GroupRule) []model.RuleGroup {
	if n := len(groups); n == 0 || groups[n-1].Rulebook != of.Rulebook || groups[n-1].Part != of.Part || !slices.Equal(groups[n-1].Tags, of.Tags) || !slices.Equal(groups[n-1].Excluded, of.Excluded) {
		groups = append(groups, of)
	}
	last := &groups[len(groups)-1]
	last.Rules = append(last.Rules, rule)
	return groups
}

// fileGroups are the groups of rule_file_groups, each with the ids of its rules.
func fileGroups(ctx context.Context, rb port.Rulebook) ([]model.RuleGroup, error) {
	got, err := rb.Select(ctx, "SELECT part, tags, excluded, patterns, rule_id FROM rule_file_groups ORDER BY part, tags, excluded, rule_id")
	if err != nil {
		return nil, fmt.Errorf("read the rule file groups: %w", err)
	}
	var groups []model.RuleGroup
	for _, r := range got.Rows {
		var c [5]string
		ok := len(r) == len(c)
		for i := 0; ok && i < len(c); i++ {
			c[i], ok = r[i].(string)
		}
		if !ok {
			return nil, fmt.Errorf("a row of rule_file_groups is %v, not %d texts", r, len(c))
		}
		of := model.RuleGroup{Part: c[0], Tags: cellLines(c[1]), Excluded: cellLines(c[2]), Patterns: cellLines(c[3])}
		groups = inGroup(groups, of, model.GroupRule{ID: c[4]})
	}
	return groups, nil
}

// agentFileBudget is the most bytes of one file written for agents: what rb's
// rulebook sets, else own.
func agentFileBudget(ctx context.Context, rb port.Rulebook, own int) (int, error) {
	got, err := rb.Select(ctx, "SELECT agents_max_file_bytes FROM rulebook")
	if err != nil {
		return 0, fmt.Errorf("read the rulebook's settings: %w", err)
	}
	for _, row := range got.Rows {
		if n, ok := row[0].(int64); ok && n > 0 {
			return int(n), nil
		}
	}
	return own, nil
}

// ReviewFile is the review file of a reviewer's harness: each rule in force
// that a review holds, under the file patterns of its group, with its questions
// and the example pair of the first, which pair reads, nil where it has none to
// give. A pair it cannot read
// ends the render, so a passing fault never writes another file. It writes
// nothing.
func ReviewFile(ctx context.Context, assets port.Assets, rb port.Rulebook, pair func(model.RuleID, int) (*model.RulePair, error), harness plugin.HarnessSpec, said AgentSaid) (model.AgentFile, error) {
	got, err := RunSaved(ctx, assets, rb, nil, reviewRulesQuery)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the review file: %w", err)
	}
	out, err := leftOutEverywhere(ctx, rb)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the review file: %w", err)
	}
	var rules []model.ReviewRule
	for _, r := range got.Rows {
		if len(r) != 5 {
			return model.AgentFile{}, fmt.Errorf("the review file: a row of %s holds %d cells, not 5", reviewRulesQuery, len(r))
		}
		id, ok1 := r[0].(string)
		question, ok2 := r[1].(string)
		value, ok3 := r[2].(string)
		number, ok4 := r[3].(int64)
		checked, ok5 := r[4].(bool)
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			return model.AgentFile{}, fmt.Errorf("the review file: a row of %s is %v, not three texts, a count and a truth", reviewRulesQuery, r)
		}
		if out[id] {
			continue
		}
		if n := len(rules); n == 0 || rules[n-1].ID != id {
			got, err := pair(model.RuleID(id), int(number))
			if err != nil {
				// the reader's words may hold a full path, so none are passed on.
				return model.AgentFile{}, fmt.Errorf("the review file: the example pair %d of %s could not be read", number, id)
			}
			rules = append(rules, model.ReviewRule{ID: id, ToolChecked: checked, Words: said.Words[id], Pair: got})
		}
		last := &rules[len(rules)-1]
		last.Questions = append(last.Questions, model.ReviewQuestion{Question: project.WithChange(oneLine(question), said.Changed[id]), When: oneLine(entryText(value))})
	}
	groups, err := fileGroups(ctx, rb)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the review file: %w", err)
	}
	files, err := ruleFiles(ctx, rb)
	if err != nil {
		return model.AgentFile{}, fmt.Errorf("the review file: %w", err)
	}
	for i := range rules {
		rules[i].Files = project.NarrowedTo(files[rules[i].ID])
	}
	return model.AgentFile{Path: path.Join(harness.Folder, harness.Index), Text: project.ReviewFile(rules, groups, project.ReviewFileBudget)}, nil
}

// ruleFiles is the patterns of each rule's own files, by its id, as the
// rulebook orders them.
func ruleFiles(ctx context.Context, rb port.Rulebook) (map[string][]string, error) {
	got, err := rb.Select(ctx, "SELECT rule_id, unnest(files) FROM rules")
	if err != nil {
		return nil, fmt.Errorf("read the rules' files: %w", err)
	}
	out := map[string][]string{}
	for _, r := range got.Rows {
		id, ok1 := r[0].(string)
		pattern, ok2 := r[1].(string)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("a rule's files row is %v, not two texts", r)
		}
		out[id] = append(out[id], pattern)
	}
	return out, nil
}

// oneLine is rulebook text on one line, as the rule files write a statement, so
// that none of it starts a line of its own.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// entryText is a binding's value as a reader reads it: a text as itself,
// whether the store gives it bare or as JSON, and any other value as its JSON.
func entryText(value string) string {
	v, err := canon.Decode([]byte(value))
	if s, ok := v.(canon.String); err == nil && ok {
		return string(s)
	}
	return value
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
