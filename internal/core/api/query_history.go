package coreapi

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// historyRow is a row of rule_history. A field its line does not hold is left
// out, and the column is then null.
type historyRow struct {
	Rule     string `json:"rule_id,omitempty"`
	Number   int    `json:"number"`
	Kind     string `json:"kind,omitempty"`
	At       string `json:"at,omitempty"`
	Who      string `json:"who,omitempty"`
	Plan     string `json:"plan,omitempty"`
	Decision string `json:"decision,omitempty"`
	After    string `json:"status_after,omitempty"`
}

// bookHistoryFiles are the files of the history tables for the rulebook in dir
// of root: none when it has no history.jsonl.
func bookHistoryFiles(tree port.Tree, root model.Root, dir string) ([]model.StoreFile, error) {
	data, err := readOr(tree, root, join(dir, format.HistoryFile))
	if err != nil {
		return nil, err
	}
	return historyFiles(lineRows(data))
}

// lineRows is a row for each line of data that is not blank, numbered by its
// place in the file. A line that is no entry has its number alone: check says
// what is wrong with it.
func lineRows(data []byte) []historyRow {
	chain := release.ReadFile(data)
	rows := make([]historyRow, 0, len(chain.Entries)+len(chain.Skipped))
	for _, e := range chain.Entries {
		rows = append(rows, historyRow{Rule: ruleOf(e.Entity), Number: e.Line, Kind: e.Kind, At: e.When,
			Who: e.Who, Plan: string(e.Plan), Decision: e.Decision, After: string(e.After.Status)})
	}
	for _, s := range chain.Skipped {
		rows = append(rows, historyRow{Number: s.Line})
	}
	slices.SortFunc(rows, func(a, b historyRow) int { return a.Number - b.Number })
	return rows
}

// bundleHistory is the rows of a release's history, which its bundle holds in
// the order of the lines it was built from.
func bundleHistory(entries []mc.HistoryEntry) []historyRow {
	rows := make([]historyRow, 0, len(entries))
	for i, e := range entries {
		rows = append(rows, historyRow{Rule: ruleOf(string(e.Entity)), Number: i + 1, Kind: string(e.Kind), At: string(e.When),
			Who: string(e.Who), Plan: string(e.Plan), Decision: held(e.Decision), After: held(e.Status)})
	}
	return rows
}

// held is the text p points to, "" for none.
func held[T ~string](p *T) string {
	if p == nil {
		return ""
	}
	return string(*p)
}

// ruleOf is the rule entity names, "" when it names no rule.
func ruleOf(entity string) string {
	id, ok := strings.CutPrefix(entity, "rule:")
	if !ok {
		return ""
	}
	return id
}

// historyFiles are rows as the file the store reads rule_history from.
func historyFiles(rows []historyRow) ([]model.StoreFile, error) {
	var data []byte
	for _, row := range rows {
		line, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("write the rule_history rows: %w", err)
		}
		data = append(append(data, line...), '\n')
	}
	if data == nil {
		return nil, nil
	}
	return []model.StoreFile{{Name: contract.HistoryTableFiles()["rule_history"], Data: data}}, nil
}
