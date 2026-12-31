package coreapi

// The checker code of a rulebook kept in tables: the rows of checkers.jsonl.

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tableCode is checkerCode for the rulebook l, kept in tables: its
// declarations are the rows of its table, and no file of checkers/ is one.
func tableCode(p port.Ports, root model.Root, l format.Loaded) (code link.CheckerCode, written []model.File, err error) {
	code, written, err = checkerCode(p, root, l.Dir, l.Book)
	code.Table, code.Rows = release.CheckerTable, saidRows(l.Checkers)
	return code, written, err
}

// saidRows is a copy of rows with each cell a finding may write as
// release.SaidCell says it.
func saidRows(rows []model.CheckerRecord) []model.CheckerRecord {
	out := slices.Clone(rows)
	for i := range out {
		r := &out[i]
		r.Name, r.Tool = release.SaidCell(r.Name), release.SaidCell(r.Tool)
		r.Publisher, r.From = release.SaidCell(r.Publisher), release.SaidCell(r.From)
	}
	return out
}

// tableRows is the finding, if any, about the words of rows, the table of
// checker code in the rulebook's folder dir: what a project would refuse the
// release for.
func tableRows(dir string, rows []model.CheckerRecord) []format.Finding {
	err := release.CheckerRows(rows)
	if err == nil {
		return nil
	}
	return []format.Finding{{File: below(dir, release.CheckerTable), Msg: err.Error(), Fix: "mend that row"}}
}

// ownFrom is why a row of the rulebook's own is refused for saying from, which
// a release over a base alone writes: nil where none does.
func ownFrom(rows []model.CheckerRecord) error {
	for _, r := range rows {
		if r.From != "" {
			return &release.Refusal{
				Msg:    fmt.Sprintf("%s: the check %s says from, which a release over a base writes", release.CheckerTable, model.ShownApart(r.Name)),
				Hint:   "take the row out, and bind the base's check by its name",
				Advice: true,
			}
		}
	}
	return nil
}
