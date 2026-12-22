package asking

import (
	"fmt"

	"github.com/birdtable/gragas/internal/answer"
	"github.com/birdtable/gragas/internal/model"
)

// Guard is rows from offset on, held to limit tokens, and what was left out,
// nil where rows is whole. A page holds at least one row, so that the next one
// always moves on. The columns count in every page, and each row as its values
// by the answer's own estimate. offset is at most the number of rows.
func Guard(rows model.StoreRows, offset, limit int) (model.StoreRows, *model.QueryCut) {
	head := 0
	for _, c := range rows.Columns {
		head += answer.Estimate(c + " ")
	}
	whole, page, to := head, head, offset
	for i, r := range rows.Rows {
		size := answer.Estimate(fmt.Sprintln(r...))
		whole += size
		if i == to && (i == offset || page+size <= limit) {
			page, to = page+size, i+1
		}
	}
	if offset == 0 && to == len(rows.Rows) {
		return rows, nil
	}
	cut := &model.QueryCut{From: offset, Total: len(rows.Rows), Tokens: whole, Limit: limit}
	rows.Rows = rows.Rows[offset:to]
	return rows, cut
}
