package scaletest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// bindingKinds is each way a binding counts toward its rule's standing: its
// severity, its rung, whether it has a pair, and what the grid and the chain
// say of it.
func bindingKinds() []bindingKind {
	return []bindingKind{
		{off: true},
		{off: true, proven: true, blocked: true},
		{proven: true},
		{warn: true, proven: true},
		{warn: true},
		{info: true, proven: true},
		{},
		{blocked: true},
		{proven: true, blocked: true},
		{blocked: true, proven: true, resolved: true},
		{review: true, paired: true},
		{review: true},
		{review: true, paired: true, blocked: true},
	}
}

type bindingKind struct {
	off, warn, info, review, paired, proven, blocked, resolved bool
}

// StandingRules are a rule for each status and strength a rulebook holds with
// none, one and two of each kind of binding, and the grid and chain of them.
func StandingRules() ([]model.Rule, model.Grid, model.Chain) {
	grid, chain := model.Grid{}, model.Chain{}
	var rules []model.Rule
	lists := bindingLists()
	for _, status := range []model.Status{model.Active, model.Trial, model.Proposed, model.Retired} {
		for _, strength := range []model.Strength{model.Must, model.Should, model.May} {
			if status == model.Trial && strength == model.May {
				continue
			}
			for _, list := range lists {
				r := model.Rule{ID: model.RuleID(fmt.Sprintf("go.standing.%d", len(rules)+1)), Status: status, Strength: strength}
				for n, kind := range list {
					bind(&r, n, kind, grid, &chain)
				}
				rules = append(rules, r)
			}
		}
	}
	return rules, grid, chain
}

// bindingLists is none, one and every two of the kinds of binding.
func bindingLists() [][]bindingKind {
	kinds := bindingKinds()
	lists := [][]bindingKind{nil}
	for i := range kinds {
		lists = append(lists, []bindingKind{kinds[i]})
		for j := i; j < len(kinds); j++ {
			lists = append(lists, []bindingKind{kinds[i], kinds[j]})
		}
	}
	return lists
}

// bind gives r its binding of kind k at place n, and says of it in the grid and
// the chain what the kind says.
func bind(r *model.Rule, n int, k bindingKind, grid model.Grid, chain *model.Chain) {
	b := model.Binding{Tool: "tool", Target: "go", Key: strconv.Itoa(n + 1), Severity: model.SeverityError, RunPoint: "commit"}
	if k.warn {
		b.Severity = model.SeverityWarning
	}
	if k.info {
		b.Severity = model.SeverityInfo
	}
	if k.off {
		b.Severity, b.Reason = model.SeverityOff, "not here"
	}
	if k.review {
		b.Rung = model.MaxRung
	}
	if k.paired {
		b.Pair = 1
		r.Pairs = []model.Pair{{Number: 1, Target: "go"}}
	}
	r.Bindings = append(r.Bindings, b)
	if k.proven {
		grid[b.Ref(r.ID)] = model.TruthPass
	}
	if k.blocked {
		c := model.Conflict{Sides: []model.ConflictSide{{Ref: b.Ref(r.ID)}}}
		if k.resolved {
			c.Winner = r.ID
		}
		chain.Conflicts = append(chain.Conflicts, c)
	}
}

// Standings loads rules into s and answers what rule_standing says of each and
// what link.Derive says of it, a line a rule by rule id: the standing, then
// whether it is on trial, blocked, unproven and warning.
func Standings(ctx context.Context, s port.Store, rules []model.Rule, grid model.Grid, chain model.Chain) (view, derived []string, err error) {
	files, err := standingFiles(rules, grid, chain)
	if err != nil {
		return nil, nil, fmt.Errorf("scaletest: %w", err)
	}
	tables := append(contract.Tables(), contract.StandingTables()...)
	rb, err := s.Load(ctx, append(tables, contract.ProjectTables()...), contract.TableChecks(), link.StandingDefinitions(), files)
	if err != nil {
		return nil, nil, fmt.Errorf("scaletest: load the standing rules: %w", err)
	}
	defer func() { err = errors.Join(err, rb.Close()) }()
	got, err := rb.Select(ctx, "SELECT rule_id, standing, is_trial, is_blocked, is_unproven, is_warns FROM rule_standing ORDER BY rule_id")
	if err != nil {
		return nil, nil, fmt.Errorf("scaletest: the standings: %w", err)
	}
	for _, r := range got.Rows {
		view = append(view, fmt.Sprintln(r...))
	}
	held, err := link.Derive(model.Book{Rules: rules}, grid, chain)
	if err != nil {
		return nil, nil, fmt.Errorf("scaletest: derive: %w", err)
	}
	for _, h := range held {
		marked := func(m model.Mark) bool { return strings.Contains(fmt.Sprint(h.Marks), string(m)) }
		derived = append(derived, fmt.Sprintln(h.Rule, h.Standing, marked(model.MarkTrial), marked(model.MarkBlocked), marked(model.MarkUnproven), marked(model.MarkWarns)))
	}
	return view, derived, nil
}

// standingFiles is rules, their bindings and pairs and the standing facts of
// them, as the files of the tables.
func standingFiles(rules []model.Rule, grid model.Grid, chain model.Chain) ([]model.StoreFile, error) {
	names := TableFiles()
	rows := map[string][]byte{}
	var failed error
	add := func(table string, row any) {
		data, err := json.Marshal(row)
		failed = errors.Join(failed, err)
		rows[table] = append(append(rows[table], data...), '\n')
	}
	add("tools", map[string]any{"tool_id": "tool", "description": "A tool.", "hand_written_presets": false})
	for _, r := range rules {
		add("rules", map[string]any{"rule_id": r.ID, "statement": "A rule.", "strength": r.Strength, "status": r.Status, "origin": "authored"})
		for _, p := range r.Pairs {
			add("example_pairs", map[string]any{"rule_id": r.ID, "number": p.Number, "target": p.Target})
		}
		for i, b := range r.Bindings {
			row := map[string]any{"rule_id": r.ID, "n": i + 1, "tool_id": b.Tool, "target": b.Target, "entry": b.Key, "severity": b.Severity, "rung": b.Rung, "run_point": b.RunPoint}
			if b.Pair != 0 {
				row["pair"] = b.Pair
			}
			if b.Reason != "" {
				row["reason"] = b.Reason
			}
			add("bindings", row)
		}
	}
	proven, blocked := link.StandingFacts(rules, grid, chain)
	for _, at := range proven {
		add("binding_proofs", at)
	}
	for _, at := range blocked {
		add("blocked_bindings", at)
	}
	var files []model.StoreFile
	for table, data := range rows {
		files = append(files, model.StoreFile{Name: names[table], Data: data})
	}
	return files, failed
}
