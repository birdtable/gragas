package coreapi

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// conflictRow is a row of entry_conflicts: a rule in an open conflict.
type conflictRow struct {
	N       int      `json:"n"`
	Rule    string   `json:"rule_id"`
	Tool    string   `json:"tool"`
	Target  string   `json:"target"`
	Key     string   `json:"key"`
	Differs []string `json:"differs"`
	Message string   `json:"message"`
	Fix     string   `json:"fix"`
}

// conflictFiles are the rows of entry_conflicts for chain, as the file the
// store reads them from: none where no conflict is open. The message and the
// fix are check's finding's.
func conflictFiles(chain model.Chain) ([]model.StoreFile, error) {
	var data []byte
	n := 0
	for _, c := range chain.Conflicts {
		for _, f := range link.Findings(link.Facts{Conflicts: []model.Conflict{c}}) {
			n++
			var seen []model.RuleID
			for _, s := range c.Sides {
				if slices.Contains(seen, s.Rule) {
					continue
				}
				seen = append(seen, s.Rule)
				line, err := json.Marshal(conflictRow{N: n, Rule: string(s.Rule), Tool: c.Entry.Tool, Target: string(c.Entry.Target),
					Key: c.Entry.Key, Differs: c.Differs, Message: f.Msg, Fix: f.Fix})
				if err != nil {
					return nil, fmt.Errorf("write the entry_conflicts rows: %w", err)
				}
				data = append(append(data, line...), '\n')
			}
		}
	}
	if data == nil {
		return nil, nil
	}
	return []model.StoreFile{{Name: contract.StandingTableFiles()["entry_conflicts"], Data: data}}, nil
}
