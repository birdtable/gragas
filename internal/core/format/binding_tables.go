package format

import (
	"context"
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The queries that answer what holds a rule. A number or a JSON value is asked
// as its text, so each cell is text or NULL whatever the store's own type.
const (
	pairsQuery    = `SELECT rule_id, CAST(number AS VARCHAR) AS number, target FROM example_pairs ORDER BY rule_id, example_pairs.number`
	bindingsQuery = `SELECT rule_id, tool_id, target, entry, CAST(entry_value AS VARCHAR) AS entry_value, CAST(options AS VARCHAR) AS options, severity, reason, misses, no_tool, CAST(fills AS VARCHAR) AS fills, CAST(shown_by AS VARCHAR) AS shown_by, CAST(rung AS VARCHAR) AS rung, run_point, remedy, CAST(pair AS VARCHAR) AS pair, pair_path, tightens, checker, CAST(owner AS VARCHAR) AS owner, CAST(n AS VARCHAR) AS n FROM bindings ORDER BY rule_id, bindings.n`
)

// bindingColumns are the columns of bindingsQuery, in its order.
func bindingColumns() []string {
	return []string{"rule_id", "tool_id", "target", "entry", "entry_value", "options", "severity", "reason", "misses", "no_tool", "fills", "shown_by", "rung", "run_point", "remedy", "pair", "pair_path", "tightens", "checker", "owner", "n"}
}

func readPairs(ctx context.Context, rb port.Rulebook, x *ruleIndex) error {
	rows, err := ask(ctx, rb, "example_pairs", pairsQuery, "rule_id", "number", "target")
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "example_pairs")
		if err != nil {
			return err
		}
		n, err := number("example_pairs", "number", r[1])
		if err != nil {
			return err
		}
		rule.Pairs = append(rule.Pairs, model.Pair{Number: n, Target: model.TargetType(r[2])})
	}
	return nil
}

func readBindings(ctx context.Context, rb port.Rulebook, x *ruleIndex, decode JSONDecoder) error {
	rows, err := ask(ctx, rb, "bindings", bindingsQuery, bindingColumns()...)
	if err != nil {
		return err
	}
	for _, r := range rows {
		rule, err := x.rule(r[0], "bindings")
		if err != nil {
			return err
		}
		b, err := bindingRow(r, decode)
		if err != nil {
			return err
		}
		n, err := number("bindings", "n", r[len(r)-1])
		if err != nil {
			return err
		}
		// A table may leave a gap in n, which the rows of the standing tables
		// refer to.
		if n != len(rule.Bindings)+1 {
			b.Place = n
		}
		rule.Bindings = append(rule.Bindings, b)
	}
	return nil
}

// bindingRow is one row of bindingsQuery as a binding. Its value and options
// are kept as written and not interpreted, since link owns what they mean.
func bindingRow(r []string, decode JSONDecoder) (model.Binding, error) {
	cell := map[string]string{}
	for i, name := range bindingColumns() {
		cell[name] = r[i]
	}
	b := model.Binding{
		Tool: cell["tool_id"], Target: model.TargetType(cell["target"]), Key: cell["entry"],
		Severity: model.Severity(cell["severity"]), Reason: cell["reason"], Misses: cell["misses"], NoTool: cell["no_tool"], RunPoint: model.RunPoint(cell["run_point"]),
		Remedy: cell["remedy"], PairPath: cell["pair_path"], Tightens: model.RuleID(cell["tightens"]), Checker: cell["checker"],
	}
	rung, err := number("bindings", "rung", cell["rung"])
	if err != nil {
		return b, err
	}
	b.Rung = model.Rung(rung)
	if cell["pair"] != "" {
		if b.Pair, err = number("bindings", "pair", cell["pair"]); err != nil {
			return b, err
		}
	}
	if b.Value, err = jsonValue(decode, "entry_value", cell["entry_value"]); err != nil {
		return b, err
	}
	if b.Fills, err = jsonValue(decode, "fills", cell["fills"]); err != nil {
		return b, err
	}
	if b.ShownBy, err = markCell(decode, cell["shown_by"]); err != nil {
		return b, err
	}
	options, err := jsonValue(decode, "options", cell["options"])
	if err != nil {
		return b, err
	}
	if options != nil {
		o, ok := options.(map[string]any)
		if !ok {
			return b, fmt.Errorf("%w: bindings has options that are no mapping: %s", ErrBadTables, cell["options"])
		}
		b.Options = o
	}
	b.Owner, err = ownerCell(decode, cell["owner"])
	return b, err
}

// markCell is a binding's shown_by cell, nil for NULL. Each mark is a path
// pattern or a dependency's name, one of the two.
func markCell(decode JSONDecoder, text string) ([]model.ShownMark, error) {
	v, err := jsonValue(decode, "shown_by", text)
	if err != nil || v == nil {
		return nil, err
	}
	bad := fmt.Errorf("%w: bindings has a shown_by that is no list of path or dependency marks: %s", ErrBadTables, text)
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, bad
	}
	out := make([]model.ShownMark, len(list))
	for i, e := range list {
		m, ok := e.(map[string]any)
		if !ok || len(m) != 1 {
			return nil, bad
		}
		if path, is := m["path"].(string); is {
			out[i].Path = path
		}
		if name, is := m["dependency"].(string); is {
			out[i].Dependency = name
		}
		if out[i] == (model.ShownMark{}) {
			return nil, bad
		}
	}
	return out, nil
}

// ownerCell is a binding's owner cell, nil for NULL.
func ownerCell(decode JSONDecoder, text string) (*model.BindingOwner, error) {
	v, err := jsonValue(decode, "owner", text)
	if err != nil || v == nil {
		return nil, err
	}
	o, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%w: bindings has an owner that is no mapping: %s", ErrBadTables, text)
	}
	said := func(k string) string {
		if s, ok := o[k].(string); ok {
			return s
		}
		return ""
	}
	return &model.BindingOwner{What: said("what"), Place: said("place"), Per: said("per")}, nil
}

func number(table, column, text string) (int, error) {
	n, err := strconv.Atoi(text)
	if err != nil {
		return 0, fmt.Errorf("%w: %s has %q in %s, want a number", ErrBadTables, table, text, column)
	}
	return n, nil
}

// jsonValue is the value of a JSON cell of bindings, nil for NULL.
func jsonValue(decode JSONDecoder, column, text string) (any, error) {
	if text == "" {
		return nil, nil
	}
	v, err := decode(text)
	if err != nil {
		return nil, fmt.Errorf("%w: bindings has %q in %s, which is not JSON: %w", ErrBadTables, text, column, err)
	}
	return v, nil
}
