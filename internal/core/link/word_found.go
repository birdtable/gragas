package link

import (
	"fmt"

	"github.com/birdtable/gragas/internal/model"
)

// wordCells is how many cells of a row the ranking reads: the item, its length,
// the words of the text it holds, and the count and length of all items.
const wordCells = 5

// Ranked is got, rows shaped as searchWords answers them with any further
// cells of the item behind them, as the five items that match best, best
// first: the item, its further cells and its score.
func Ranked(got model.StoreRows) (model.StoreRows, error) {
	rows, items, total, err := wordRows(got.Rows)
	if err != nil {
		return model.StoreRows{}, err
	}
	out := model.StoreRows{Columns: []string{"score"}}
	if len(got.Columns) >= wordCells {
		out.Columns = append(append([]string{got.Columns[0]}, got.Columns[wordCells:]...), "score")
	}
	further := make(map[string][]any, len(got.Rows))
	for i, row := range rows {
		further[row.Item] = got.Rows[i][wordCells:]
	}
	for _, m := range RankWords(rows, items, total) {
		row := append(append([]any{m.Item}, further[m.Item]...), m.Score)
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// wordRows reads the first wordCells cells of each row, and the count and
// length of all items, which every row carries.
func wordRows(cells [][]any) (rows []WordRow, items, total int, err error) {
	rows = make([]WordRow, 0, len(cells))
	for _, c := range cells {
		row, ok := WordRow{}, len(c) >= wordCells
		var length, all, words int64
		var held string
		if ok {
			var is [wordCells]bool
			row.Item, is[0] = c[0].(string)
			length, is[1] = c[1].(int64)
			held, is[2] = c[2].(string)
			all, is[3] = c[3].(int64)
			words, is[4] = c[4].(int64)
			ok = is == [wordCells]bool{true, true, true, true, true}
		}
		if !ok {
			return nil, 0, 0, fmt.Errorf("link: search the words: the store answered the row %v", c)
		}
		row.Length, items, total = int(length), int(all), int(words)
		if row.Held, err = heldWords(held); err != nil {
			return nil, 0, 0, err
		}
		rows = append(rows, row)
	}
	return rows, items, total, nil
}
