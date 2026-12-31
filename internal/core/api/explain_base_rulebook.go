package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// basedRulebook is what explain reads of the rulebook at root: the listing over
// its base where it names one, with the rows a release of it would hold.
type basedRulebook struct {
	listing
	// based is whether the rulebook names a base, changed anywhere or not.
	based bool
	rows  []differenceRow
	say   func(string) string
}

// basedHere is rulebookHere over the base of the rulebook at root.
func basedHere(ctx context.Context, p port.Ports, root model.Root, ask ExplainAsk) (basedRulebook, error) {
	none := basedRulebook{say: ask.Say}
	based, taken, err := onBase(ctx, p, ask.Releases, root)
	if err != nil {
		return none, err
	}
	l, err := rulebookHere(ctx, based, root, true, ask.Contracts, ask.Say)
	if err != nil {
		return none, err
	}
	out := basedRulebook{listing: l, based: taken.own != "", rows: taken.differ, say: ask.Say}
	if !out.based {
		return out, nil
	}
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return none, err
	}
	out.say = baseSay(names)
	if len(out.rows) == 0 {
		return out, nil
	}
	aged, err := agedCells(ctx, based, root, l.rep, l.cells)
	if err != nil {
		return none, err
	}
	for i, r := range out.rows {
		if r.Rulebook == taken.own && r.Kind == project.DiffValue {
			out.rows[i].ProvenAt = aged.atBase[baseSetting{model.RuleID(r.Rule), r.Tool, r.Key}]
		}
	}
	return out, nil
}

// withBase gives each rule of e its lines on the base.
func (b basedRulebook) withBase(e model.Explained) (model.Explained, error) {
	if !b.based {
		return e, nil
	}
	for i, er := range e.Rules {
		var lines []string
		for _, rule := range b.book.Rules {
			if rule.ID == er.Rule {
				lines = comesFrom(rule.From, b.say)
			}
		}
		changed, err := changedByBase(b.rows, er.Rule, b.say)
		if err != nil {
			return model.Explained{}, err
		}
		e.Rules[i].Base = append(lines, changed...)
	}
	return e, nil
}

// leftOut is the answer for asked, a rule no rulebook here holds, where a
// rulebook on the way left it out; "" for none.
func (b basedRulebook) leftOut(asked string) string {
	if len(b.rows) == 0 {
		return ""
	}
	line := leftOutByBase(b.rows, model.RuleID(asked), b.say)
	if line == "" {
		return ""
	}
	return sayNoLogin(asked) + " was " + line
}
