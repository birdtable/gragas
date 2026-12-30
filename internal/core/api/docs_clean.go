package coreapi

// What a docs export says of the rulebook holds no name of the list and no
// character that reorders or hides a line.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// maskedBook is a store whose every text cell is said as rowSay has it.
type maskedBook struct {
	port.Rulebook
	names *format.Names
}

func (m maskedBook) Select(ctx context.Context, query string, params ...any) (model.StoreRows, error) {
	rows, err := m.Rulebook.Select(ctx, query, params...)
	if err != nil {
		return rows, maskErr(m.names, err)
	}
	say := rowSay(m.names)
	for _, row := range rows.Rows {
		for i, cell := range row {
			if s, ok := cell.(string); ok {
				row[i] = say(s)
			}
		}
	}
	return rows, nil
}

// shownExport is the answer of a write as it may be said: its paths and its
// reasons come from the folder's manifest too, which no load masked.
func shownExport(got model.DocsExport, names *format.Names) model.DocsExport {
	got.Why, got.Hint = textSaid(names, got.Why), textSaid(names, got.Hint)
	got.NotJudged = textSaid(names, got.NotJudged)
	for _, paths := range [][]string{got.Written, got.Removed, got.Edited, got.Left} {
		for i := range paths {
			paths[i] = textSaid(names, copyPath(paths[i]))
		}
	}
	got.Findings = shownFindings(got.Findings, names)
	return got
}

// shownFindings are found as a terminal and a list may hold them.
func shownFindings(found []model.Finding, names *format.Names) []model.Finding {
	out := []model.Finding{}
	for _, f := range found {
		f.File = textSaid(names, copyPath(f.File))
		f.Entity, f.Msg = model.Shown(textSaid(names, f.Entity)), model.Shown(textSaid(names, f.Msg))
		out = append(out, f)
	}
	return out
}
