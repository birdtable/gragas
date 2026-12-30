package scaletest

import (
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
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
