package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// judgedBound is a rule of the small books: its status, the lines it adds
// below its origin, and its bindings on lint-a, each written in full.
func judgedBound(id model.RuleID, status model.Status, more func(*model.Rule), bindings ...model.Binding) model.Rule {
	r := model.Rule{
		ID: id, Statement: "State " + string(id) + ".", Strength: model.Should, Status: status, Origin: model.Authored,
		Sources: []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}, Bindings: bindings,
	}
	if more != nil {
		more(&r)
	}
	return r
}

// judgedKey is a binding of the key wrap on lint-a.
func judgedKey(target model.TargetType, severity model.Severity, edit ...func(*model.Binding)) model.Binding {
	b := model.Binding{Tool: "lint-a", Target: target, Key: "wrap", Severity: severity, Rung: 1, RunPoint: model.RunPush}
	for _, e := range edit {
		e(&b)
	}
	return b
}

// judgedRules are the rules of a small book.
func judgedRules(rules ...model.Rule) []model.Rule { return rules }

// given is edit as a list of edits, none where edit is nil.
func given(edit func(*model.Book)) []func(*model.Book) {
	if edit == nil {
		return nil
	}
	return []func(*model.Book){edit}
}

// judgedWorld is the book of rules and more with a plugin of lint-a that
// serves targets and writes its entries one a line, and the entries it was last
// given.
func judgedWorld(t *testing.T, rules []model.Rule, edit func(*model.Book), targets ...plugin.Target) (*porttest.World, model.Root, *[]plugin.BuildEntry) {
	t.Helper()
	return judgedWorldOf(t, "lint-a", rules, edit, targets...)
}

// judgedWorldOf is judgedWorld with the plugin of lint-a under the name name.
func judgedWorldOf(t *testing.T, name string, rules []model.Rule, edit func(*model.Book), targets ...plugin.Target) (*porttest.World, model.Root, *[]plugin.BuildEntry) {
	t.Helper()
	w, root := presetWorldNoPlugin(t, rules, nil, given(edit)...)
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends, p.Facts.Targets = "lint-a", true, targets
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Mark: true}
	var got []plugin.BuildEntry
	p.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
		got = entriesOf(r)
		text := ""
		for _, e := range entriesOf(r) {
			text += strings.Join(e.Rules, ",") + " " + string(e.Target) + " " + e.Key + " " + string(*e.Severity) + "\n"
		}
		return plugin.BuildResponse{Files: []plugin.BuiltFile{{Path: "standin.conf", Text: text, Role: plugin.RoleBuilt}}}, nil
	}
	w.PluginsOf().Install(string(root), model.PluginRef{Name: name, Version: "1.0.0"}, p)
	return w, root, &got
}

// judgedShipped writes the presets of the judged world, commits it all, and
// checks it: the entries the plugin was given for the committed preset, and
// what check answered.
func judgedShipped(t *testing.T, rules []model.Rule, edit func(*model.Book), targets ...plugin.Target) ([]plugin.BuildEntry, model.RulebookCheck) {
	t.Helper()
	w, root, got := judgedWorld(t, rules, edit, targets...)
	applyPresets(t, w, root)
	files := presetBookFiles(rules, given(edit)...)
	w.SeedRepo(root, checkRepo(files, nil))
	written := *got
	out, refused := check(t, w, root, "origin/main")
	if refused != nil || len(out.Validation.Findings) != 0 {
		t.Fatalf("the book does not read clean: %+v, refused %v", out.Validation.Findings, refused)
	}
	return written, out
}

// judgedEntries are es as "<rules> <target> <severity>" lines, a trial's marked.
func judgedEntries(es []plugin.BuildEntry) []string {
	var out []string
	for _, e := range es {
		s := strings.Join(e.Rules, ",") + " " + string(e.Target) + " " + string(*e.Severity)
		if e.Trial {
			s += " trial"
		}
		out = append(out, s)
	}
	return out
}

// relatedTo1 and relatedTo2 say a rule conflicts with go.errors.1 or .2.
func relatedTo1(r *model.Rule) {
	r.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.1"}}
}

func relatedTo2(r *model.Rule) {
	r.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.2"}}
}

// judgedDecision adds a decision that names rule's binding of wrap.
func judgedDecision(rule string) func(*model.Book) {
	return func(b *model.Book) {
		b.Decisions = append(b.Decisions, model.Decision{
			Slug: "wrap-once", Title: "Wrap once", Text: "One of the two is enough.",
			Cites: &model.Cites{Bindings: []string{rule + " lint-a wrap"}}, Who: "team-a", Date: "2026-10-30",
		})
	}
}

// TestThePresetHoldsTheWinnerADecisionNames: of two active rules that state one
// entry differently, the preset holds the statement of the one a decision
// names, whichever is first, and check is green on it. Risk: a green check
// over a preset that holds the statement the decision turned down.
func TestThePresetHoldsTheWinnerADecisionNames(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("source", "error")),
		judgedBound("go.errors.2", "active", relatedTo1, judgedKey("source", "warning")))
	for winner, want := range map[string]string{"go.errors.1": "go.errors.1 source error", "go.errors.2": "go.errors.2 source warning"} {
		t.Run(winner, func(t *testing.T) {
			t.Parallel()
			got, out := judgedShipped(t, rules, judgedDecision(winner), plugin.TargetSource)
			if len(out.Gate) != 0 || out.Word() != model.Done {
				t.Errorf("check ended %q: %+v, want done: a decision settles the conflict", out.Word(), out.Gate)
			}
			if es := judgedEntries(got); !slices.Equal(es, []string{want}) {
				t.Errorf("the preset holds %q, want %q alone", es, want)
			}
		})
	}
}

// TestADecisionLetsNoTrialRuleTakeAnActiveChecksPlace: of an active rule and a
// trial one that state one entry differently, a decision that names the trial
// settles nothing: the preset holds the active statement and check is red,
// saying what to do. One that names the active rule settles it, and so does the
// first decision once its rule is promoted. Risk: a level that falls while check
// stays green.
func TestADecisionLetsNoTrialRuleTakeAnActiveChecksPlace(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name               string
		second             model.Status
		names, holds, says string
	}{
		{"names the trial", "trial", "go.errors.2", "go.errors.1 source error", "promote go.errors.2, give the rules the same severity, or retire the active binding"},
		{"names the active", "trial", "go.errors.1", "go.errors.1 source error", ""},
		{"names one promoted since", "active", "go.errors.2", "go.errors.2 source warning", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("source", "error")),
				judgedBound("go.errors.2", c.second, relatedTo1, judgedKey("source", "warning")))
			got, out := judgedShipped(t, rules, judgedDecision(c.names), plugin.TargetSource)
			if es := judgedEntries(got); !slices.Equal(es, []string{c.holds}) {
				t.Errorf("the preset holds %q, want %q alone", es, c.holds)
			}
			if c.says == "" {
				if len(out.Gate) != 0 || out.Word() != model.Done {
					t.Errorf("check ended %q: %+v, want done", out.Word(), out.Gate)
				}
				return
			}
			if len(out.Gate) != 1 || out.Gate[0].Kind != model.GateConflict || !strings.Contains(out.Gate[0].Msg, c.says) || out.Word() != model.Findings {
				t.Errorf("check ended %q: %+v, want findings, the one conflict saying %q", out.Word(), out.Gate, c.says)
			}
		})
	}
}

// TestAnImportersTighteningIsRefused: a rulebook tightens no rule, whatever
// its origin, so no preset is written from one that does and check says why.
// Risk: a preset built of a rulebook's tightening, or one refused with nothing
// that names it. Which binding wins where a project's own rule tightens is
// held in core/link.
func TestAnImportersTighteningIsRefused(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", func(r *model.Rule) { r.Origin = model.Imported }, judgedKey("source", "warning")),
		judgedBound("go.errors.2", "active", nil, judgedKey("source", "error", func(b *model.Binding) { b.Tightens = "go.errors.1" })))
	w, root, got := judgedWorld(t, rules, func(*model.Book) {}, plugin.TargetSource)
	if _, refused, err := coreapi.Preset(t.Context(), w.Ports(), changeAsk(root, "gragas preset")); refused == nil && err == nil || len(*got) != 0 {
		t.Errorf("preset: refused %v, err %v, built %q; want it refused with nothing built", refused, err, judgedEntries(*got))
	}
	w.SeedRepo(root, checkRepo(presetBookFiles(rules, func(*model.Book) {}), nil))
	out, refused := check(t, w, root, "origin/main")
	if found := out.Validation.Findings; refused != nil || len(found) != 1 || !strings.Contains(found[0].Msg, "a rulebook tightens no rule") {
		t.Errorf("check found %+v, refused %v; want the one tightening refused", found, refused)
	}
}

// TestOneKeyStatedDifferentlyAtTwoTargetsIsAConflict: a preset holds one entry
// of a key, so two rules that state it differently at two targets are one
// conflict that names both, each at its target, and neither is in the preset;
// the active one stays against a trial rule; stated alike, each target has its
// entry and check is green. Risk: a check missing from the preset with
// everything green.
func TestOneKeyStatedDifferentlyAtTwoTargetsIsAConflict(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name          string
		first, second model.Status
		severity      model.Severity
		want          []string
		red           bool
	}{
		{"two active rules", "active", "active", "warning", nil, true},
		{"the first on trial", "trial", "active", "warning", []string{"go.errors.2 config warning"}, true},
		{"the second on trial", "active", "trial", "warning", []string{"go.errors.1 source error"}, true},
		{"stated alike", "active", "active", "error", []string{"go.errors.1 source error", "go.errors.2 config error"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := judgedRules(judgedBound("go.errors.1", c.first, nil, judgedKey("source", "error")),
				judgedBound("go.errors.2", c.second, nil, judgedKey("config", c.severity)))
			got, out := judgedShipped(t, rules, nil, plugin.TargetSource, plugin.TargetConfig)
			if es := judgedEntries(got); !slices.Equal(es, c.want) {
				t.Errorf("the preset holds %q, want %q", es, c.want)
			}
			if !c.red {
				if len(out.Gate) != 0 {
					t.Errorf("check found %+v, want none", out.Gate)
				}
				return
			}
			if kinds := linkKinds(out.Gate); !slices.Equal(kinds, []model.GateKind{model.GateConflict}) {
				t.Fatalf("the link's kinds %v, want one conflict: %+v", kinds, out.Gate)
			}
			if m := out.Gate[0].Msg; !strings.Contains(m, "wrap is set differently by go.errors.1 at source and go.errors.2 at config (severity)") {
				t.Errorf("the finding: %s", m)
			}
		})
	}
}

// TestABindingAtATargetItsPluginDoesNotServeIsAFinding: the plugin serves
// source alone, so the entry at config reaches no preset, and check names the
// rule and the target. Risk: a check missing from the preset with everything
// green.
func TestABindingAtATargetItsPluginDoesNotServeIsAFinding(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", nil, judgedKey("source", "error")),
		judgedBound("go.errors.2", "active", nil, judgedKey("config", "error", func(b *model.Binding) { b.Key = "cause" })))
	got, out := judgedShipped(t, rules, nil, plugin.TargetSource)
	if es := judgedEntries(got); !slices.Equal(es, []string{"go.errors.1 source error"}) {
		t.Errorf("the preset holds %q, want the source entry alone", es)
	}
	if kinds := linkKinds(out.Gate); !slices.Equal(kinds, []model.GateKind{model.GateNoAdapter}) {
		t.Fatalf("the link's kinds %v, want one with no adapter: %+v", kinds, out.Gate)
	}
	if g := out.Gate[0]; g.Rule != "go.errors.2" || !strings.Contains(g.Msg, "go.errors.2 binds lint-a at config") {
		t.Errorf("the finding: %+v", g)
	}
}
