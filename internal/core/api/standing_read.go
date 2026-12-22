package coreapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// standingQuery reads what the view rule_standing says of each rule.
const standingQuery = "SELECT rule_id, standing, is_trial, is_blocked, is_unproven FROM rule_standing"

// Standings is the standing and the marks of every rule, in the order of the
// rules, as the view rule_standing says them over the rules, the grid and the
// chain (link.StandingDefinitions). Nothing else decides a rule's standing.
func Standings(ctx context.Context, s port.Store, rules []model.Rule, grid model.Grid, chain model.Chain) (held []model.Held, err error) {
	if len(rules) == 0 {
		return nil, nil
	}
	rows, err := link.StandingRows(rules, grid, chain)
	if err != nil {
		return nil, fmt.Errorf("the rules' standing: %w", err)
	}
	files, err := rowFiles(rows)
	if err != nil {
		return nil, err
	}
	rb, err := loadTables(ctx, s, files)
	if err != nil {
		return nil, fmt.Errorf("load the rules' standing: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	got, err := rb.Select(ctx, standingQuery)
	if err != nil {
		return nil, fmt.Errorf("read the rules' standing: %w", err)
	}
	by := make(map[model.RuleID]model.Held, len(got.Rows))
	for _, row := range got.Rows {
		h, err := heldRow(row)
		if err != nil {
			return nil, err
		}
		by[h.Rule] = h
	}
	held = make([]model.Held, 0, len(rules))
	for _, r := range rules {
		h, ok := by[r.ID]
		if !ok {
			return nil, fmt.Errorf("rule %s has no standing", r.ID)
		}
		held = append(held, h)
	}
	return held, nil
}

// heldRow is one row of standingQuery.
func heldRow(row []any) (model.Held, error) {
	if len(row) == 5 {
		id, ok := row[0].(string)
		standing, stood := row[1].(string)
		h := model.Held{Rule: model.RuleID(id), Standing: model.Standing(standing)}
		for i, m := range []model.Mark{model.MarkTrial, model.MarkBlocked, model.MarkUnproven} {
			set, is := row[2+i].(bool)
			stood = stood && is
			if set {
				h.Marks = append(h.Marks, m)
			}
		}
		if ok && stood {
			return h, nil
		}
	}
	return model.Held{}, fmt.Errorf("a row of rule_standing does not read: %v", row)
}

// rowFiles is rows as the files of their tables, a line a row, in the order of
// the tables' names.
func rowFiles(rows map[string][]any) ([]model.StoreFile, error) {
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	var files []model.StoreFile
	for _, table := range slices.Sorted(maps.Keys(rows)) {
		var data []byte
		for _, row := range rows[table] {
			line, err := json.Marshal(row)
			if err != nil {
				return nil, fmt.Errorf("write the %s rows: %w", table, err)
			}
			data = append(append(data, line...), '\n')
		}
		files = append(files, model.StoreFile{Name: names[table], Data: data})
	}
	return files, nil
}
