package link_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestShippableGivesEachKeyAtATargetOnce: one key bound by a trial rule and an
// active rule, at one target, is one entry when the two state it alike (both
// rules, in canon order, the entry of the active one) and the active rule's
// alone when they state it otherwise, the trial rule's named in the notes as
// the open conflict it is in; a key at two targets is an entry at each; entries
// are in canon order of key. Risk: a plugin given one key twice, free to write
// the looser statement.
func TestShippableGivesEachKeyAtATargetOnce(t *testing.T) {
	t.Parallel()
	at := func(key string, target model.TargetType, sev model.Severity) model.Binding {
		return model.Binding{Tool: "lint-a", Target: target, Key: key, Severity: sev, Rung: 1}
	}
	book := model.Book{Rules: []model.Rule{
		{ID: "go.b.2", Status: model.Trial, Bindings: []model.Binding{at("alike", model.TargetSource, model.SeverityError), at("differs", model.TargetSource, model.SeverityWarning), at("zed", model.TargetSource, model.SeverityError)}},
		{ID: "go.b.1", Status: model.Active, Bindings: []model.Binding{at("differs", model.TargetSource, model.SeverityError), at("alike", model.TargetSource, model.SeverityError), at("alike", model.TargetConfig, model.SeverityError)}},
	}}
	got, notes := link.Shippable(book, link.ChainOf(book, nil),
		func(tool string) bool { return tool == "lint-a" },
		func(string) ([]model.TargetType, bool) {
			return []model.TargetType{model.TargetSource, model.TargetConfig}, true
		})
	type row struct {
		key    string
		target model.TargetType
		rules  []model.RuleID
		trial  bool
	}
	var rows []row
	for _, e := range got["lint-a"] {
		rows = append(rows, row{e.Binding.Key, e.Binding.Target, e.Rules, e.Trial})
	}
	want := []row{
		{"alike", model.TargetConfig, []model.RuleID{"go.b.1"}, false},
		{"alike", model.TargetSource, []model.RuleID{"go.b.1", "go.b.2"}, false},
		{"differs", model.TargetSource, []model.RuleID{"go.b.1"}, false},
		{"zed", model.TargetSource, []model.RuleID{"go.b.2"}, true},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("entries = %+v, want %+v", rows, want)
	}
	if want := []string{"go.b.2: lint-a source differs is not shipped: it is in an open entry conflict"}; !reflect.DeepEqual(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
}

// TestShippableIsTheBindingsGenerateShips: an
// active and a trial rule ship, a proposed rule, a binding at the last rung and
// a binding of a tool not asked for do not and are not named, and a binding at
// a target the tool does not serve, or that an open conflict blocks, is named
// in the notes and not shipped. Risk: a plugin's preset that ships what an
// adapter's would not, or the reverse.
func TestShippableIsTheBindingsGenerateShips(t *testing.T) {
	t.Parallel()
	at := func(key string, target model.TargetType, rung model.Rung) model.Binding {
		return model.Binding{Tool: "lint-a", Target: target, Key: key, Severity: model.SeverityError, Rung: rung}
	}
	blocked := at("blocked", model.TargetSource, 1)
	book := model.Book{Rules: []model.Rule{
		{ID: "go.a.1", Status: model.Active, Bindings: []model.Binding{at("on", model.TargetSource, 1), at("elsewhere", model.TargetConfig, 1), at("last", model.TargetSource, model.MaxRung)}},
		{ID: "go.a.2", Status: model.Trial, Bindings: []model.Binding{at("tried", model.TargetSource, 2), {Tool: "lint-b", Target: model.TargetSource, Key: "unasked", Rung: 1}}},
		{ID: "go.a.3", Status: model.Proposed, Bindings: []model.Binding{at("proposed", model.TargetSource, 1)}},
		{ID: "go.a.4", Status: model.Active, Bindings: []model.Binding{blocked}},
	}}
	chain := model.Chain{Conflicts: []model.Conflict{{Sides: []model.ConflictSide{{Ref: blocked.Ref("go.a.4")}}}}}
	got, notes := link.Shippable(book, chain,
		func(tool string) bool { return tool == "lint-a" },
		func(string) ([]model.TargetType, bool) { return []model.TargetType{model.TargetSource}, true })
	var keys []string
	var trial []bool
	for _, e := range got["lint-a"] {
		keys, trial = append(keys, e.Binding.Key), append(trial, e.Trial)
	}
	if want := []string{"on", "tried"}; !reflect.DeepEqual(keys, want) || !reflect.DeepEqual(trial, []bool{false, true}) {
		t.Errorf("shipped %v (trial %v), want %v, the active one then the trial one", keys, trial, want)
	}
	if _, ok := got["lint-b"]; ok {
		t.Errorf("a tool not asked for shipped: %v", got["lint-b"])
	}
	want := []string{
		"go.a.1: lint-a config elsewhere is not shipped: the tool does not cover that target",
		"go.a.4: lint-a source blocked is not shipped: it is in an open entry conflict",
	}
	if !reflect.DeepEqual(notes, want) {
		t.Errorf("notes = %q, want %q", notes, want)
	}
}

// TestATrialRuleNeverLowersAnActiveCheck: an entry is a trial only if every
// rule that holds it is one, and of a trial and an active rule that state one
// key differently the active one's statement is the one written, whichever id
// is first. Risk: a trial rule that turns an active rule's error into a
// warning, or takes its place.
func TestATrialRuleNeverLowersAnActiveCheck(t *testing.T) {
	t.Parallel()
	at := func(target model.TargetType, sev model.Severity) model.Binding {
		return model.Binding{Tool: "lint-a", Target: target, Key: "k", Severity: sev, Rung: 1}
	}
	rule := func(id model.RuleID, s model.Status, b ...model.Binding) model.Rule {
		return model.Rule{ID: id, Status: s, Bindings: b}
	}
	onError, onWarning := at(model.TargetSource, model.SeverityError), at(model.TargetSource, model.SeverityWarning)
	for _, c := range []struct {
		name  string
		rules []model.Rule
		want  []link.Entry
		notes []string
	}{
		{"the trial rule is first and states it alike",
			[]model.Rule{rule("go.a.1", model.Trial, onError), rule("go.a.2", model.Active, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.1", "go.a.2"}, Binding: onError}}, nil},
		{"the trial rule is last and states it alike",
			[]model.Rule{rule("go.a.1", model.Active, onError), rule("go.a.2", model.Trial, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.1", "go.a.2"}, Binding: onError}}, nil},
		{"every rule is a trial",
			[]model.Rule{rule("go.a.1", model.Trial, onError), rule("go.a.2", model.Trial, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.1", "go.a.2"}, Trial: true, Binding: onError}}, nil},
		{"the trial rule is first and states it otherwise",
			[]model.Rule{rule("go.a.1", model.Trial, onWarning), rule("go.a.2", model.Active, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.2"}, Binding: onError}},
			[]string{"go.a.1: lint-a source k is not shipped: it is in an open entry conflict"}},
		{"the trial rule is first and states it otherwise at another target",
			[]model.Rule{rule("go.a.1", model.Trial, at(model.TargetConfig, model.SeverityWarning)), rule("go.a.2", model.Active, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.2"}, Binding: onError}},
			[]string{"go.a.1: lint-a config k is not shipped: it is in an open entry conflict"}},
		{"the trial rule alone holds a second target",
			[]model.Rule{rule("go.a.1", model.Trial, onError, at(model.TargetConfig, model.SeverityError)), rule("go.a.2", model.Active, onError)},
			[]link.Entry{{Rules: []model.RuleID{"go.a.1", "go.a.2"}, Binding: onError},
				{Rules: []model.RuleID{"go.a.1"}, Trial: true, Binding: at(model.TargetConfig, model.SeverityError)}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			book := model.Book{Rules: c.rules}
			got, notes := link.Shippable(book, link.ChainOf(book, nil),
				func(string) bool { return true },
				func(string) ([]model.TargetType, bool) {
					return []model.TargetType{model.TargetSource, model.TargetConfig}, true
				})
			for i := range got["lint-a"] {
				got["lint-a"][i].Bound = nil // TestExplainOfAJoinedEntry holds these
			}
			if !reflect.DeepEqual(got["lint-a"], c.want) {
				t.Errorf("entries = %+v, want %+v", got["lint-a"], c.want)
			}
			if !reflect.DeepEqual(notes, c.notes) {
				t.Errorf("notes = %q, want %q", notes, c.notes)
			}
		})
	}
}
