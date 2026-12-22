package link

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/port"
)

// foldOpen and foldClose stand around a text and make SQL that answers its
// words: runs of letters and digits, in lower case. The table and a search
// both fold by them, so a word is found however either writes it.
const (
	foldOpen  = `regexp_extract_all(lower(`
	foldClose = `), '[\p{L}\p{N}]+')`
)

// FillWords is the statement that fills the word table (contract.CopyTables)
// from the loaded tables, on every load. An item is a rule, and its text is its
// name, what it says and the terms that find its tags. It runs before the
// checks, so a tag of a rule that is not there gives no word: the check of the
// key is what refuses it, by its name.
func FillWords() string {
	return `INSERT INTO words (item_id, word, occurrences)
SELECT rule_id, word, count(*) FROM (SELECT rule_id, unnest(` + foldOpen + `text` + foldClose + `) AS word FROM (
  SELECT rule_id, rule_id AS text FROM rules
  UNION ALL SELECT rule_id, statement FROM rules
  UNION ALL SELECT rule_id, tt.term FROM rule_tags JOIN rules USING (rule_id) JOIN tag_terms tt USING (tag_id)))
GROUP BY rule_id, word`
}

// searchWords answers one row for each item that holds a word of the text
// bound to it, with the words it holds, and the count and length of all items.
// One row an item, not a word, keeps a search of many common words under the
// store's limit of rows. The words come in any order: heldWords sorts them,
// which costs less than an ORDER BY in 20,000 groups.
const searchWords = `SELECT item_id, CAST(sum(occurrences) AS BIGINT) AS length,
  string_agg(word || ' ' || occurrences, ' ') FILTER (WHERE list_contains(` + foldOpen + `?` + foldClose + `, word)) AS held,
  count(*) OVER () AS items, CAST(sum(sum(occurrences)) OVER () AS BIGINT) AS total
FROM words GROUP BY item_id QUALIFY held IS NOT NULL`

// SearchWords asks rb for the five items that match text best (RankWords).
// The text is a bound value and never text of the query.
func SearchWords(ctx context.Context, rb port.Rulebook, text string) ([]Match, error) {
	got, err := rb.Select(ctx, searchWords, text)
	if err != nil {
		return nil, fmt.Errorf("link: search the words: %w", err)
	}
	rows := make([]WordRow, 0, len(got.Rows))
	var items, total int64
	for _, cells := range got.Rows {
		row, ok := WordRow{}, len(cells) == 5
		var length int64
		var held string
		if ok {
			var is [5]bool
			row.Item, is[0] = cells[0].(string)
			length, is[1] = cells[1].(int64)
			held, is[2] = cells[2].(string)
			items, is[3] = cells[3].(int64)
			total, is[4] = cells[4].(int64)
			ok = is == [5]bool{true, true, true, true, true}
		}
		if !ok {
			return nil, fmt.Errorf("link: search the words: the store answered the row %v", cells)
		}
		row.Length = int(length)
		if row.Held, err = heldWords(held); err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return RankWords(rows, int(items), int(total)), nil
}

// heldWords reads the words searchWords writes in one cell, each before its
// count, and puts them in the one order RankWords sums by. A word is letters
// and digits, so a space ends it.
func heldWords(cell string) ([]WordCount, error) {
	fields := strings.Fields(cell)
	if len(fields)%2 != 0 {
		return nil, fmt.Errorf("link: search the words: %q is not words and their counts", cell)
	}
	out := make([]WordCount, 0, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		n, err := strconv.Atoi(fields[i+1])
		if err != nil {
			return nil, fmt.Errorf("link: search the words: the count of %q: %w", fields[i], err)
		}
		out = append(out, WordCount{Word: fields[i], Occurrences: n})
	}
	slices.SortFunc(out, func(a, b WordCount) int { return cmp.Compare(a.Word, b.Word) })
	return out, nil
}
