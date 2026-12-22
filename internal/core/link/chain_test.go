package link_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// chAt is a binding of lint's entry k at the target, of the severity.
func chAt(target model.TargetType, sev model.Severity) model.Binding {
	b := cfEntry("k", true, sev)
	b.Target = target
	return b
}

// chOn is the rule with the status.
func chOn(st model.Status, r model.Rule) model.Rule {
	r.Status = st
	return r
}

// chTightens is the binding, tightening the rule parent's.
func chTightens(parent model.RuleID, b model.Binding) model.Binding {
	b.Tightens = parent
	return b
}

// chNames is the book with a conflicts relation between its first two rules
// and a decision that cites the winner's binding of k.
func chNames(winner model.RuleID, rules ...model.Rule) model.Book {
	rules[0].Relations = &model.Relations{Conflicts: []model.RuleID{rules[1].ID}}
	return model.Book{Rules: rules, Decisions: []model.Decision{{Slug: "d", Cites: &model.Cites{Bindings: []string{string(winner) + " lint k"}}}}}
}

// TestTheChainSaysWhichBindingsThePresetsHold: of every way two rules can
// state one entry, how many conflicts the chain has, who won, and which
// bindings no preset holds, as "<rule> <target>". Risk: a binding the presets
// drop with no conflict to say so, or one they hold that lost.
func TestTheChainSaysWhichBindingsThePresetsHold(t *testing.T) {
	t.Parallel()
	const src, conf = model.TargetSource, model.TargetConfig
	const errs, warns = model.SeverityError, model.SeverityWarning
	hand := func(b model.Book) model.Book { b.Identity.HandWrittenPresets = []string{"lint"}; return b }
	for _, c := range []struct {
		name     string
		book     model.Book
		open     []bool
		winner   model.RuleID
		withheld []string
	}{
		{"stated alike", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, errs))}}, nil, "", nil},
		{"stated alike at two targets", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, errs))}}, nil, "", nil},
		{"two active rules", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, warns))}},
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 source"}},
		{"two active rules at two targets", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, warns))}},
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 config"}},
		{"two targets of a hand-written tool", hand(model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, warns))}}), nil, "", nil},
		{"one target of a hand-written tool", hand(model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, warns))}}),
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 source"}},
		{"a trial rule against an active one", model.Book{Rules: []model.Rule{chOn(model.Trial, cfRule("a.b.1", chAt(src, warns))), cfRule("a.b.2", chAt(src, errs))}},
			[]bool{true}, "", []string{"a.b.1 source"}},
		{"a trial rule against two active ones that agree", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), chOn(model.Trial, cfRule("a.b.2", chAt(src, warns))), cfRule("a.b.3", chAt(src, errs))}},
			[]bool{true}, "", []string{"a.b.2 source"}},
		{"two trial rules", model.Book{Rules: []model.Rule{chOn(model.Trial, cfRule("a.b.1", chAt(src, warns))), chOn(model.Trial, cfRule("a.b.2", chAt(src, errs)))}},
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 source"}},
		{"a decision names the second", chNames("a.b.2", cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, warns))),
			[]bool{false}, "a.b.2", []string{"a.b.1 source"}},
		{"a decision names one a third states alike", chNames("a.b.2", cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, warns)), cfRule("a.b.3", chAt(src, warns))),
			[]bool{false}, "a.b.2", []string{"a.b.1 source"}},
		{"a decision names one at another target", chNames("a.b.2", cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, warns))),
			[]bool{false}, "a.b.2", []string{"a.b.1 source"}},
		{"a decision names one that states the entry two ways", chNames("a.b.2", cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, errs), chAt(conf, warns))),
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 source", "a.b.2 config"}},
		{"a decision names a trial over an active rule", chNames("a.b.2", cfRule("a.b.1", chAt(src, errs)), chOn(model.Trial, cfRule("a.b.2", chAt(src, warns)))),
			[]bool{true}, "", []string{"a.b.2 source"}},
		{"a decision names a trial over an active and a trial", chNames("a.b.1", chOn(model.Trial, cfRule("a.b.1", chAt(src, warns))), chOn(model.Trial, cfRule("a.b.2", chAt(src, errs))), cfRule("a.b.3", chAt(src, errs))),
			[]bool{true}, "", []string{"a.b.1 source"}},
		{"a decision names an active rule over a trial", chNames("a.b.1", cfRule("a.b.1", chAt(src, errs)), chOn(model.Trial, cfRule("a.b.2", chAt(src, warns)))),
			[]bool{false}, "a.b.1", []string{"a.b.2 source"}},
		{"a decision names one of two trials", chNames("a.b.2", chOn(model.Trial, cfRule("a.b.1", chAt(src, errs))), chOn(model.Trial, cfRule("a.b.2", chAt(src, warns)))),
			[]bool{false}, "a.b.2", []string{"a.b.1 source"}},
		{"a child that tightens", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, warns)), cfRule("a.b.2", chTightens("a.b.1", chAt(src, errs)))}},
			nil, "", []string{"a.b.1 source"}},
		{"a child that tightens at another target", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, warns)), cfRule("a.b.2", chTightens("a.b.1", chAt(conf, errs)))}},
			[]bool{true}, "", []string{"a.b.1 source", "a.b.2 config"}},
		{"a trial child of an active rule", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, warns)), chOn(model.Trial, cfRule("a.b.2", chTightens("a.b.1", chAt(src, errs))))}},
			[]bool{true}, "", []string{"a.b.2 source"}},
		{"a trial child of a trial rule", model.Book{Rules: []model.Rule{chOn(model.Trial, cfRule("a.b.1", chAt(src, warns))), chOn(model.Trial, cfRule("a.b.2", chTightens("a.b.1", chAt(src, errs))))}},
			nil, "", []string{"a.b.1 source"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			chain := link.ChainOf(c.book, nil)
			var open []bool
			var winner model.RuleID
			for _, k := range chain.Conflicts {
				open, winner = append(open, k.Open()), k.Winner
			}
			if !slices.Equal(open, c.open) || winner != c.winner {
				t.Errorf("the conflicts are open %v with the winner %q, want %v and %q: %+v", open, winner, c.open, c.winner, chain.Conflicts)
			}
			var withheld []string
			for _, r := range c.book.Rules {
				for _, b := range r.Bindings {
					if chain.Withholds(b.Ref(r.ID)) {
						withheld = append(withheld, string(r.ID)+" "+string(b.Target))
					}
				}
			}
			if !slices.Equal(withheld, c.withheld) {
				t.Errorf("no preset holds %q, want %q", withheld, c.withheld)
			}
		})
	}
}

// TestASideOfAConflictNamesItsOwnTargetWhereItIsNotTheEntrys: the entry has
// the first binding's target, and only a side at another says its own. Risk: a
// conflict of two targets listed as one of the first.
func TestASideOfAConflictNamesItsOwnTargetWhereItIsNotTheEntrys(t *testing.T) {
	t.Parallel()
	got := link.Conflicts(model.Book{Rules: []model.Rule{
		cfRule("a.b.1", chAt(model.TargetSource, model.SeverityError)),
		cfRule("a.b.2", chAt(model.TargetSource, model.SeverityWarning), chAt(model.TargetConfig, model.SeverityWarning)),
	}}, nil)
	if len(got) != 1 || len(got[0].Sides) != 3 {
		t.Fatalf("conflicts %+v, want one of three sides", got)
	}
	targets := []model.TargetType{got[0].Entry.Target, got[0].Sides[0].Target, got[0].Sides[1].Target, got[0].Sides[2].Target}
	if want := []model.TargetType{model.TargetSource, "", "", model.TargetConfig}; !slices.Equal(targets, want) {
		t.Errorf("the entry's target and each side's are %q, want %q", targets, want)
	}
}

// TestUnservedTargetsAreEachOnceAndOfTheRulesThatHold: a target the tool's
// plugin does not serve, once a rule however many keys it binds there; none for
// a proposed rule, a binding at the last rung, or a tool no plugin holds, which
// Unserved names. Risk: a binding that reaches no preset and is not named.
func TestUnservedTargetsAreEachOnceAndOfTheRulesThatHold(t *testing.T) {
	t.Parallel()
	const conf = model.TargetConfig
	other, last, none := chAt(conf, model.SeverityError), chAt(conf, model.SeverityError), chAt(conf, model.SeverityError)
	other.Key, last.Rung, none.Tool = "other", model.MaxRung, "nobody"
	book := model.Book{Rules: []model.Rule{
		cfRule("a.b.1", chAt(model.TargetSource, model.SeverityError), chAt(conf, model.SeverityError), other),
		chOn(model.Trial, cfRule("a.b.2", chAt(conf, model.SeverityError))),
		chOn(model.Proposed, cfRule("a.b.3", chAt(conf, model.SeverityError))),
		cfRule("a.b.4", last, none),
	}}
	got := link.UnservedTargets(book, func(tool string) ([]model.TargetType, bool) {
		return []model.TargetType{model.TargetSource}, tool == "lint"
	})
	want := []link.UnservedTarget{{Rule: "a.b.1", Tool: "lint", Target: conf}, {Rule: "a.b.2", Tool: "lint", Target: conf}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the unserved targets are %+v, want %+v", got, want)
	}
}

// TestAnOpenConflictSaysWhatShipsOfIt: neither binding, or the active rules'
// one statement, each rule named once; and what the owner can do where a
// decision names a trial rule. Risk: a finding that says neither ships where one
// does, or that leaves the owner of such a decision with no way on.
func TestAnOpenConflictSaysWhatShipsOfIt(t *testing.T) {
	t.Parallel()
	const src, conf = model.TargetSource, model.TargetConfig
	const errs, warns = model.SeverityError, model.SeverityWarning
	trial := chOn(model.Trial, cfRule("a.b.3", chAt(src, warns)))
	for _, c := range []struct {
		name string
		book model.Book
		want string
	}{
		{"a decision that names the trial rule", chNames("a.b.3", cfRule("a.b.1", chAt(src, errs)), trial),
			"lint source: k is set differently by a.b.1 and a.b.3 (severity), so only the statement of a.b.1 ships; a decision names a.b.3, but a trial rule wins over no active rule: promote a.b.3, give the rules the same severity, or retire the active binding"},
		{"two active rules", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(conf, warns))}},
			"lint: k is set differently by a.b.1 at source and a.b.2 at config (severity), so neither binding ships"},
		{"a trial rule and an active one", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), trial}},
			"lint source: k is set differently by a.b.1 and a.b.3 (severity), so only the statement of a.b.1 ships"},
		{"a trial rule and two active ones", model.Book{Rules: []model.Rule{cfRule("a.b.1", chAt(src, errs)), cfRule("a.b.2", chAt(src, errs)), trial}},
			"lint source: k is set differently by a.b.1 and a.b.2 and a.b.3 (severity), so only the statement of a.b.1 and a.b.2 ships"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := link.Findings(link.Facts{Conflicts: link.Conflicts(c.book, nil)})
			if len(got) != 1 || got[0].Msg != c.want {
				t.Errorf("the findings are %+v, want one: %s", got, c.want)
			}
		})
	}
}
