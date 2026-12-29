package link

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// standingColumns are what StandingQuery selects of rule_standing, in the order
// HeldRows reads them.
const standingColumns = "rule_id, standing, is_trial, is_blocked, is_unproven, is_warns"

// StandingQuery is one SELECT of rule_standing over rules, grid and chain, with
// its bound values. It gives the view the rows as WITH tables of the names it
// reads, so it answers the same on any loaded rulebook, and a book kept in no
// tables has a standing too. A rule is named by its place in rules, so two of
// one id stay two.
//
// An active must is not held by a warning: a proven binding of it at severity
// warning or info is not effective for it. A trial, a should and a may hold at
// any severity but off, and so does a binding at rung 6.
//
// A rule whose status and strength cannot be held is refused as invalid input,
// from those two alone: it has no row, and the error names each. The rows are
// then for the rest.
func StandingQuery(rules []model.Rule, grid model.Grid, chain model.Chain) (query string, params []any, err error) {
	var ruleRows, bindingRows, pairRows, provenRows, blockedRows [][]any
	var refused []error
	for i, r := range rules {
		if err := canStand(r); err != nil {
			refused = append(refused, err)
			continue
		}
		id := strconv.Itoa(i)
		ruleRows = append(ruleRows, []any{id, string(r.Status), string(r.Strength)})
		for j, b := range r.Bindings {
			bindingRows = append(bindingRows, []any{id, cmp.Or(b.Place, j+1), string(b.Severity), int(b.Rung), b.Pair})
		}
		for _, p := range r.Pairs {
			if p.Number != 0 {
				pairRows = append(pairRows, []any{id, p.Number})
			}
		}
		proven, blocked := StandingFacts(rules[i:i+1], grid, chain)
		for _, at := range proven {
			provenRows = append(provenRows, []any{id, at.N})
		}
		for _, at := range blocked {
			blockedRows = append(blockedRows, []any{id, at.N})
		}
	}
	var with []string
	text, number := "VARCHAR", "INTEGER"
	for _, t := range []boundTable{
		{"rules", "rule_id, status, strength", []string{text, text, text}, ruleRows},
		{"bindings", "rule_id, n, severity, rung, pair", []string{text, number, text, number, number}, bindingRows},
		{"example_pairs", "rule_id, number", []string{text, number}, pairRows},
		{"binding_proofs", "rule_id, n", []string{text, number}, provenRows},
		{"blocked_bindings", "rule_id, n", []string{text, number}, blockedRows},
	} {
		with = append(with, t.with())
		for _, row := range t.rows {
			params = append(params, row...)
		}
	}
	view := StandingDefinitions()[0].Query
	query = "WITH " + strings.Join(with, ", ") + " SELECT " + standingColumns + " FROM (" + view + ") AS s"
	return query, params, errors.Join(refused...)
}

// boundTable is one WITH table of the standing query, its values bound.
type boundTable struct {
	name, columns string
	types         []string
	rows          [][]any
}

// with is the table as the query says it, each value a CAST of a bound one.
func (t boundTable) with() string {
	lines := make([]string, len(t.rows))
	for i, row := range t.rows {
		cells := make([]string, len(row))
		for j := range row {
			cells[j] = "CAST(? AS " + t.types[j] + ")"
		}
		lines[i] = "(" + strings.Join(cells, ", ") + ")"
	}
	body := "VALUES " + strings.Join(lines, ", ")
	if len(t.rows) == 0 {
		none := make([]string, len(t.types))
		for i, of := range t.types {
			none[i] = "CAST(NULL AS " + of + ")"
		}
		body = "SELECT " + strings.Join(none, ", ") + " WHERE false"
	}
	return t.name + "(" + t.columns + ") AS (" + body + ")"
}

// canStand refuses a status and strength that no rule can have together.
func canStand(r model.Rule) error {
	switch r.Status {
	case model.Retired, model.Proposed:
		return nil
	case model.Active, model.Trial:
	default:
		return fmt.Errorf("rule %s: status %q is not one of proposed, trial, active, retired", r.ID, r.Status)
	}
	switch r.Strength {
	case model.Must, model.Should:
	case model.May:
		if r.Status == model.Trial {
			return fmt.Errorf("rule %s: a trial on a may is refused: a may goes to active at once", r.ID)
		}
	default:
		return fmt.Errorf("rule %s: strength %q is not one of must, should, may", r.ID, r.Strength)
	}
	return nil
}

// standingBatchRows is the most rows of rules, bindings and pairs one standing
// query binds. A store ends a query that needs more memory than it may take,
// and a rule's standing reads its own rows alone, so a large rulebook is asked
// in batches.
const standingBatchRows = 2000

// StandingAsk is one batch of the standing question: rules, and the query and
// bound values StandingQuery gives for them.
type StandingAsk struct {
	rules  []model.Rule
	query  string
	params []any
}

// StandingAsks is StandingQuery over rules in batches, in their order, at least
// one. A rule of more rows than a batch holds is a batch of its own. Every rule
// that cannot stand is named in the one error.
func StandingAsks(rules []model.Rule, grid model.Grid, chain model.Chain) ([]StandingAsk, error) {
	var asks []StandingAsk
	var refused []error
	for from := 0; from < len(rules) || len(asks) == 0; {
		to, rows := from, 0
		for to < len(rules) {
			rows += 1 + len(rules[to].Bindings) + len(rules[to].Pairs)
			if rows > standingBatchRows && to > from {
				break
			}
			to++
		}
		query, params, err := StandingQuery(rules[from:to], grid, chain)
		refused = append(refused, err)
		asks = append(asks, StandingAsk{rules[from:to], query, params})
		from = to
	}
	return asks, errors.Join(refused...)
}

// HeldStanding asks rb each of asks and gives the standing and the marks of
// their rules, in order.
func HeldStanding(ctx context.Context, rb port.Rulebook, asks []StandingAsk) ([]model.Held, error) {
	var held []model.Held
	for _, a := range asks {
		got, err := rb.Select(ctx, a.query, a.params...)
		if err != nil {
			return nil, fmt.Errorf("read rule_standing: %w", err)
		}
		of, err := HeldRows(a.rules, got)
		if err != nil {
			return nil, err
		}
		held = append(held, of...)
	}
	return held, nil
}

// HeldRows reads the answer of StandingQuery as the standing and the marks of
// every rule, in the order of rules. An answer that leaves out a rule that can
// stand, gives one rule two rows or marks with no bool is an error.
func HeldRows(rules []model.Rule, got model.StoreRows) ([]model.Held, error) {
	at := make([]*model.Held, len(rules))
	for _, row := range got.Rows {
		if len(row) != 6 {
			return nil, fmt.Errorf("rule_standing: a row of %d cells", len(row))
		}
		i, err := strconv.Atoi(fmt.Sprint(row[0]))
		if err != nil || i < 0 || i >= len(rules) {
			return nil, fmt.Errorf("rule_standing: a row of no rule: %v", row[0])
		}
		if at[i] != nil {
			return nil, fmt.Errorf("rule_standing: two rows of rule %s", rules[i].ID)
		}
		h := &model.Held{Rule: rules[i].ID, Standing: model.Standing(fmt.Sprint(row[1]))}
		for j, m := range []model.Mark{model.MarkTrial, model.MarkBlocked, model.MarkUnproven, model.MarkWarns} {
			on, ok := row[2+j].(bool)
			if !ok {
				return nil, fmt.Errorf("rule_standing: rule %s: the mark %s is no bool: %v", rules[i].ID, m, row[2+j])
			}
			if on {
				h.Marks = append(h.Marks, m)
			}
		}
		at[i] = h
	}
	held := make([]model.Held, 0, len(got.Rows))
	for i, h := range at {
		switch {
		case h != nil:
			held = append(held, *h)
		case canStand(rules[i]) == nil:
			return nil, fmt.Errorf("rule_standing: no row of rule %s", rules[i].ID)
		}
	}
	return held, nil
}
