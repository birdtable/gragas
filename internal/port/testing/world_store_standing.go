package porttest

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// standingHead starts the one query the fake answers unseeded: the standing of
// the rules bound to it as WITH tables (link.StandingQuery). The fake runs no
// SQL, so it answers from the bound rows, as the view would. That the view and
// these words agree is held over a real store by cmd/gragas
// (TestTheFakeStoreAnswersTheStandingQueryAsTheViewDoes).
const standingHead = "WITH rules(rule_id, status, strength) AS ("

// standingRows answers the standing query, or says it is another one.
func standingRows(query string, params []any) (model.StoreRows, bool) {
	if !strings.HasPrefix(query, standingHead) {
		return model.StoreRows{}, false
	}
	tables := boundTables(query, params)
	out := model.StoreRows{}
	for _, r := range tables[0] {
		out.Rows = append(out.Rows, standingRow(tables, r[0], fmt.Sprint(r[1]), fmt.Sprint(r[2])))
	}
	return out, true
}

// boundTables is the bound rows of the query's five tables, which stand in this
// order, each row opening one parenthesis before its first bound value, and
// each of its width.
func boundTables(query string, params []any) [][][]any {
	names := []string{"rules", "bindings", "example_pairs", "binding_proofs", "blocked_bindings"}
	widths := []int{3, 5, 2, 2, 2}
	tables := make([][][]any, len(names))
	rest := query
	for i := range names {
		end := " SELECT rule_id, standing,"
		if i+1 < len(names) {
			end = ", " + names[i+1] + "("
		}
		body, after, _ := strings.Cut(rest, end)
		rest = after
		for range strings.Count(body, "(CAST(? ") {
			tables[i] = append(tables[i], params[:widths[i]])
			params = params[widths[i]:]
		}
	}
	return tables
}

// standingRow is the view's row of one rule.
func standingRow(tables [][][]any, id any, status, strength string) []any {
	if status == "proposed" || status == "retired" {
		return []any{id, status, false, false, false, false}
	}
	has := func(table int, n any) bool {
		return slices.ContainsFunc(tables[table], func(row []any) bool { return row[0] == id && row[1] == n })
	}
	var strong, weak, reviewed, blocked, unproven bool
	for _, b := range tables[1] {
		n, severity, rung, pair := b[1], fmt.Sprint(b[2]), fmt.Sprint(b[3]), b[4]
		switch {
		case b[0] != id || severity == "off":
		case rung == "6" && has(2, pair):
			reviewed = true
		case rung == "6":
			unproven = true
		case has(4, n):
			blocked = true
		case !has(3, n):
			unproven = true
		case (severity == "warning" || severity == "info") && status == "active" && strength == "must":
			weak = true
		default:
			strong = true
		}
	}
	standing := "planned"
	switch {
	case strong:
		standing = "enforced"
	case reviewed:
		standing = "reviewed"
	case strength == "may":
		standing = "advisory"
	}
	return []any{id, standing, status == "trial", blocked, unproven, weak && !strong}
}
