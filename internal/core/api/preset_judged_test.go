package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// judgedBound is a rule of the small books: its status, the lines it adds
// below its origin, and its bindings on lint-a, each written in full.
func judgedBound(id, status, more string, bindings ...string) string {
	r := "  - id: " + id + "\n    statement: State " + id + ".\n    strength: should\n    status: " + status + "\n" + more
	if !strings.Contains(more, "origin:") {
		r += "    origin: authored\n    sources:\n      - ref: effective-go\n        backs: rule\n"
	}
	return r + "    bindings:\n      - " + strings.Join(bindings, "\n      - ") + "\n"
}

// judgedKey is a binding of the key wrap on lint-a.
func judgedKey(target, severity, more string) string {
	return "{tool: lint-a, target: " + target + ", key: wrap, severity: " + severity + ", rung: 1, run_point: push" + more + "}"
}

// judgedRules is the rules file of rules.
func judgedRules(rules ...string) string {
	return "format: 3\npart: go\nconcern: errors\nrules:\n" + strings.Join(rules, "")
}

// judgedWorld is the book of rules and more with a plugin of lint-a that
// serves targets and writes its entries one a line, and the entries it was last
// given.
func judgedWorld(t *testing.T, rules string, more map[string]string, targets ...plugin.Target) (*porttest.World, model.Root, *[]plugin.BuildEntry) {
	t.Helper()
	return judgedWorldOf(t, "lint-a", rules, more, targets...)
}

// judgedWorldOf is judgedWorld with the plugin of lint-a under the name name.
func judgedWorldOf(t *testing.T, name, rules string, more map[string]string, targets ...plugin.Target) (*porttest.World, model.Root, *[]plugin.BuildEntry) {
	t.Helper()
	files := map[string]string{"book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n"}
	maps.Copy(files, more)
	w, root := presetWorldNoPlugin(t, rules, files)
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
func judgedShipped(t *testing.T, rules string, more map[string]string, targets ...plugin.Target) ([]plugin.BuildEntry, model.RulebookCheck) {
	t.Helper()
	w, root, got := judgedWorld(t, rules, more, targets...)
	applyPresets(t, w, root)
	files := map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": promoteSources,
		"book/language/go/rules/errors.yaml": rules, "book/language/go/rules/layout.yaml": "format: 3\npart: go\nconcern: layout\nrules: []\n",
	}
	maps.Copy(files, more)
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

const (
	relatedTo1 = "    relations:\n      conflicts: [go.errors.1]\n"
	relatedTo2 = "    relations:\n      conflicts: [go.errors.2]\n"
)

// judgedDecision is a decisions file that names rule's binding of wrap.
func judgedDecision(rule string) map[string]string {
	return map[string]string{"book/decisions.yaml": "format: 3\ndecisions:\n  - slug: wrap-once\n    title: Wrap once\n    text: One of the two is enough.\n" +
		"    cites:\n      bindings: [\"" + rule + " lint-a wrap\"]\n    who: team-a\n    date: \"2026-10-30\"\n"}
}

// TestThePresetHoldsTheWinnerADecisionNames: of two active rules that state one
// entry differently, the preset holds the statement of the one a decision
// names, whichever is first, and check is green on it. Risk: a green check
// over a preset that holds the statement the decision turned down.
func TestThePresetHoldsTheWinnerADecisionNames(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("source", "error", "")),
		judgedBound("go.errors.2", "active", relatedTo1, judgedKey("source", "warning", "")))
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
		name, second, names, holds, says string
	}{
		{"names the trial", "trial", "go.errors.2", "go.errors.1 source error", "promote go.errors.2, give the rules the same severity, or retire the active binding"},
		{"names the active", "trial", "go.errors.1", "go.errors.1 source error", ""},
		{"names one promoted since", "active", "go.errors.2", "go.errors.2 source warning", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := judgedRules(judgedBound("go.errors.1", "active", relatedTo2, judgedKey("source", "error", "")),
				judgedBound("go.errors.2", c.second, relatedTo1, judgedKey("source", "warning", "")))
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

// TestThePresetHoldsTheTighterBindingOfTheImporter: a binding of the book's
// own that tightens an imported rule's is the one the preset holds, and check
// is green on it. Risk: a green check over a preset that still holds the
// looser statement the importer tightened.
func TestThePresetHoldsTheTighterBindingOfTheImporter(t *testing.T) {
	t.Parallel()
	rules := judgedRules(judgedBound("go.errors.1", "active", "    origin: imported\n    sources:\n      - ref: effective-go\n        backs: rule\n", judgedKey("source", "warning", "")),
		judgedBound("go.errors.2", "active", "", judgedKey("source", "error", ", tightens: go.errors.1")))
	got, out := judgedShipped(t, rules, map[string]string{"book/rulebook.yaml": bookIdentity + "imports:\n  - rulebook: shared-go\n    version: 2.0.0\n    parts: [go]\n"}, plugin.TargetSource)
	if len(out.Gate) != 0 {
		t.Errorf("check found %+v, want none: the tighter binding wins", out.Gate)
	}
	if es := judgedEntries(got); !slices.Equal(es, []string{"go.errors.2 source error"}) {
		t.Errorf("the preset holds %q, want the importer's tighter statement alone", es)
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
		name, first, second, severity string
		want                          []string
		red                           bool
	}{
		{"two active rules", "active", "active", "warning", nil, true},
		{"the first on trial", "trial", "active", "warning", []string{"go.errors.2 config warning"}, true},
		{"the second on trial", "active", "trial", "warning", []string{"go.errors.1 source error"}, true},
		{"stated alike", "active", "active", "error", []string{"go.errors.1 source error", "go.errors.2 config error"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			rules := judgedRules(judgedBound("go.errors.1", c.first, "", judgedKey("source", "error", "")),
				judgedBound("go.errors.2", c.second, "", judgedKey("config", c.severity, "")))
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
	rules := judgedRules(judgedBound("go.errors.1", "active", "", judgedKey("source", "error", "")),
		judgedBound("go.errors.2", "active", "", strings.Replace(judgedKey("config", "error", ""), "key: wrap", "key: cause", 1)))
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
