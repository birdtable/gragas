package coreapi

// The text for agents of a project's own rules: a file of its own, since a
// draft is in no rule file of the rulebook.

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ownAgentFile is the file's name, without the harness's extension. No file of
// the rulebook's groups has it: their names write "_" as an escape.
const ownAgentFile = "own_rules"

// ownForAgents are the own rules of the project at start, none where its pin
// names no folder of them, with each replaced rule as a skip of the whole
// project.
func ownForAgents(ctx context.Context, p port.Ports, start, namesFile string) ([]model.Rule, []model.Skip, error) {
	l, err := loadProject(p, namesFile, start, projectPinPath)
	if err != nil || l.Own == "" {
		return nil, nil, err
	}
	own, err := loadOwnBook(ctx, p, l, namesFile)
	if err != nil {
		return nil, nil, err
	}
	return own.Rules, ownSkips(own.Rules), nil
}

// ownSkips is each rule the own rules replace, as a skip of the whole project.
func ownSkips(own []model.Rule) (skips []model.Skip) {
	for _, r := range own {
		if replaces(r) {
			skips = append(skips, model.Skip{Rule: string(r.Replaces.Rule), Reason: r.Replaces.Reason})
		}
	}
	return skips
}

// checkOwnForAgents holds the own rules of the project at start to the rulebook
// its pin names, as check does, and to the ids of the tables rb was loaded
// with, which may be of another release.
func checkOwnForAgents(ctx context.Context, p port.Ports, start string, ask ProjectAsk, rb port.Rulebook, own []model.Rule) error {
	if len(own) == 0 {
		return nil
	}
	l, err := loadAtLock(ctx, p, start, projectPinPath, ask)
	if err != nil {
		return projectNotReady(err)
	}
	rep, _, err := rulebookOf(ctx, p, l, ask)
	if err != nil {
		return err
	}
	got, err := rb.Select(ctx, "SELECT rule_id FROM rules")
	if err != nil {
		return fmt.Errorf("read the rulebook's ids: %w", err)
	}
	book := rep.Book
	book.Rules = slices.Clone(book.Rules)
	for _, row := range got.Rows {
		if id, ok := row[0].(string); ok {
			book.Rules = append(book.Rules, model.Rule{ID: model.RuleID(id)})
		}
	}
	if err := ownFaults(own, l.Pin.Name, book); err != nil {
		return fmt.Errorf("%w: %s: %w", ErrNotReady, ownFolder, err)
	}
	return nil
}

// withOwnAgentFile is files with the own rules: in the one review file of a
// harness that has no rule files, else in a file of their own.
func withOwnAgentFile(files []model.AgentFile, folder, index string, single bool, own []model.Rule, say func(string) string) []model.AgentFile {
	if len(own) == 0 {
		return files
	}
	text := ownAgentText(own, say)
	if single && len(files) == 1 {
		files[0].Text = strings.TrimRight(files[0].Text, "\n") + "\n\n" + text
		return files
	}
	return append(files, model.AgentFile{Path: path.Join(folder, ownAgentFile+path.Ext(index)), Text: text})
}

// ownAgentText lists as many own rules as the budget of a rule file takes, and
// counts the rest. The folder is the project's to write, so each statement is
// one line.
func ownAgentText(own []model.Rule, say func(string) string) string {
	text := "# Your own rules\n\nThese are this project's own rules, not the rulebook's. A draft is not in force yet.\n\n"
	for i, r := range own {
		mark := ""
		if r.Status == model.Proposed {
			mark = " (draft)"
		}
		line := say(string(r.ID)+mark+": "+oneLine(r.Statement)) + "\n"
		more := fmt.Sprintf("%d more: `gragas check --list` lists every rule.\n", len(own)-i)
		if len(text)+len(line)+len(more) > project.AgentRulesBudget {
			return text + more
		}
		text += line
	}
	return text
}
