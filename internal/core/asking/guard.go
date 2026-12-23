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

// GuardPrinted is Guard where the guard counts all that is printed: size is the
// estimate of that for some rows and what they leave out, nil for the whole
// answer. A page holds at least one row, however long what is printed with it.
func GuardPrinted(rows model.StoreRows, offset, limit int, size func(model.StoreRows, *model.QueryCut) int) (model.StoreRows, *model.QueryCut) {
	all := rows.Rows
	if offset == 0 && size(rows, nil) <= limit {
		return rows, nil
	}
	cut := &model.QueryCut{From: offset, Total: len(all), Limit: limit, Tokens: size(rows, nil)}
	page := func(n int) model.StoreRows {
		rows.Rows = all[offset : offset+n]
		return rows
	}
	// the longest page within the guard: what is printed grows with its rows
	over, most := 0, len(all)-offset
	for over < most {
		if mid := (over + most) / 2; size(page(mid+1), cut) > limit {
			most = mid
		} else {
			over = mid + 1
		}
	}
	return page(max(over, min(1, len(all)-offset))), cut
}
