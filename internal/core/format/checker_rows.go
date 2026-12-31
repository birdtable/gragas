package format

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// checkersQuery answers the rows of the table of checker code.
const checkersQuery = `SELECT name, tool, publisher, "from" AS from_rulebook, licence, digest FROM checkers ORDER BY name`

// readCheckers is each row of the table of checker code, as it is written.
func readCheckers(ctx context.Context, rb port.Rulebook) ([]model.CheckerRecord, error) {
	rows, err := ask(ctx, rb, "checkers", checkersQuery, "name", "tool", "publisher", "from_rulebook", "licence", "digest")
	if err != nil {
		return nil, err
	}
	var out []model.CheckerRecord
	for _, r := range rows {
		out = append(out, model.CheckerRecord{Name: r[0], Tool: r[1], Publisher: r[2], From: r[3], Licence: r[4], Digest: r[5]})
	}
	return out, nil
}

// markTaken marks each binding of a rulebook on a base whose check is one
// taken from a base: a row that says from. A rulebook writes no such row of
// its own on a base.
func markTaken(book model.Book, checkers []model.CheckerRecord) {
	if len(book.Identity.Bases) == 0 {
		return
	}
	taken := map[string]bool{}
	for _, c := range checkers {
		if c.From != "" {
			taken[c.Name] = true
		}
	}
	for _, r := range book.Rules {
		for i := range r.Bindings {
			r.Bindings[i].Taken = taken[r.Bindings[i].Checker]
		}
	}
}
