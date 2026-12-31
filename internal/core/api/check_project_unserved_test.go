package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// boundToEval is a must rule bound to ast-grep's no-eval at each of targets.
func boundToEval(of model.Rule, id model.RuleID, status model.Status, targets ...model.TargetType) model.Rule {
	b := of.Bindings[0]
	b.Tool, b.Key, b.Rung, b.Severity = "ast-grep", "no-eval", 0, model.SeverityError
	b.Value, b.Options = map[string]any{"pattern": "eval($A)"}, map[string]any{"language": "JavaScript"}
	of.ID, of.Status, of.Strength, of.Scope, of.Exemptions, of.Bindings = id, status, model.Must, nil, nil, nil
	for _, target := range targets {
		b.Target = target
		of.Bindings = append(of.Bindings, b)
	}
	return of
}

// TestAMustRuleBoundWhereItsToolServesNothingIsNotJudged: ast-grep's plugin
// serves source alone, so a release ships no entry for a binding at config, and
// no project is held to it: the rule is said as not judged.
//
// Risk: beside a trial entry of the key the rule counts as held, though nothing
// judges it, and with no entry the check is not ready for a reason that no
// project can mend.
func TestAMustRuleBoundWhereItsToolServesNothingIsNotJudged(t *testing.T) {
	t.Parallel()
	const notJudged = "1 must rule is not judged: go.errors.2: is bound only where no plugin of its tool serves it: ast-grep at config"
	atError := strings.Replace(asSet, "warning", "error", 1)
	other := strings.Replace(asSet, "no-eval", "other", 1)
	for name, c := range map[string]struct {
		trial   bool // go.errors.1 is on trial at source, by the same key
		targets []model.TargetType
		preset  string
		file    string
		config  []string
		want    []string
	}{
		"beside a trial entry":        {trial: true, targets: []model.TargetType{"config"}, preset: asSet, file: asSet, want: []string{notJudged}},
		"with no entry":               {targets: []model.TargetType{"config"}, file: other, want: []string{notJudged}},
		"a config that holds it":      {targets: []model.TargetType{"config"}, file: atError, want: []string{notJudged}},
		"at a served target too":      {targets: []model.TargetType{"config", "source"}, preset: atError, file: atError},
		"weaker at the served target": {targets: []model.TargetType{"config", "source"}, preset: atError, file: asSet, config: []string{"rules/a.yml: go.errors.2 (ast-grep no-eval): no-eval is weaker than the rulebook's rule"}},
	} {
		var asked []plugin.Target
		reading := func(p *porttest.StandinPlugin) {
			p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				asked = append(asked, in.Target)
				return ruleEntries(in)
			}
		}
		got := astGrepCheckPinned(t, reading, func(w projWorld, l *project.Loaded, a *coreapi.ProjectAsk) {
			doc := releasedBook(t)
			parentless(&doc)
			at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
			if at < 0 || len(doc.Rules[at].Bindings) == 0 {
				t.Fatal("the fixture book binds nothing of go.errors.1")
			}
			of := doc.Rules[at]
			doc.Rules = nil
			if c.trial {
				doc.Rules = append(doc.Rules, boundToEval(of, "go.errors.1", model.Trial, "source"))
			}
			doc.Rules = append(doc.Rules, boundToEval(of, "go.errors.2", model.Active, c.targets...))
			pinAstGrepBook(t, w, l, a, doc, c.preset)
		}, goRules(evalRule()), map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": c.file})
		var said []string
		for _, f := range ofKind(got, model.GateNotJudged) {
			said = append(said, f.Msg)
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: not judged %q, want %q", name, said, c.want)
		}
		if slices.Contains(asked, plugin.TargetConfig) {
			t.Errorf("%s: the plugin was asked for %q, and serves source alone", name, asked)
		}
		config, rows := astGrepSays(got)
		if len(rows) > 0 {
			t.Errorf("%s: rows %q, want none", name, rows)
		}
		open := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == "go.errors.2" })
		if want := len(c.want)+len(c.config) > 0; open != want {
			t.Errorf("%s: go.errors.2 said as not held is %v, want %v: %+v", name, open, want, got.Holds)
		}
		if want := model.Findings; len(c.want) > 0 && got.Word() != want {
			t.Errorf("%s: the check ends %q, want %q", name, got.Word(), want)
		}
		if len(config) != len(c.config) || len(config) == 1 && !strings.HasPrefix(config[0], c.config[0]) {
			t.Errorf("%s: findings %q, want %q", name, config, c.config)
		}
	}
}

// servedAtSource is releaseWorldOn over a book of rules, with files beside the
// a.json that a row of the readers table reads for lint-a. The tool's plugin
// serves source alone, and answers with entries.
func servedAtSource(t *testing.T, rules []model.Rule, entries []plugin.Entry, files map[string]string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	held := map[string]string{"a.json": "{}\n"}
	maps.Copy(held, files)
	book := projBook(rules, func(b *model.Book) { b.Identity = testedIdentity("0.1.0") })
	w, l, a := releaseWorldOn(t, book, "2.5.0", "v1.0.0", held)
	p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
	p.Facts.Targets, p.Facts.ToolVersions = []plugin.Target{plugin.TargetSource}, ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: entries}, nil
	}
	return w, l, a
}

// TestAToolReadByARowIsHeldToNoBindingItsPluginDoesNotServe: a tool that a row
// of the readers table reads is judged by the bindings a release ships, too. The
// plugin serves source alone; rule() binds at config.
//
// Risk: a project is told it weakened a rule, beside a trial entry of the same
// key, or that it lacks one, which no release ever gave it. A rule bound at
// source too is held to the severity it has there.
func TestAToolReadByARowIsHeldToNoBindingItsPluginDoesNotServe(t *testing.T) {
	t.Parallel()
	notJudged := func(id string) []string {
		return []string{"1 must rule is not judged: " + id + ": is bound only where no plugin of its tool serves it: lint-a at config"}
	}
	at := func(s plugin.Severity) []plugin.Entry { return []plugin.Entry{{Key: "k", On: true, Severity: &s}} }
	atSource := func(r *model.Rule) { r.Bindings[0].Target = model.TargetSource }
	atBoth := func(r *model.Rule) {
		r.Bindings = append(r.Bindings, r.Bindings[0])
		r.Bindings[1].Target, r.Bindings[1].Severity = model.TargetSource, model.SeverityWarning
	}
	inForce := func(id string) model.Rule { return rule(id, "active", "lint-a", "k") }
	none := []plugin.Entry{}
	for name, c := range map[string]struct {
		rules   []model.Rule
		entries []plugin.Entry
		skips   []model.Skip
		want    []string
		weaker  int
	}{
		"beside a trial entry": {
			rules:   []model.Rule{inForce("go.errors.2"), changed(rule("go.errors.1", "trial", "lint-a", "k"), atSource)},
			entries: at(plugin.SeverityWarning), want: notJudged("go.errors.2"),
		},
		"with no entry":           {rules: []model.Rule{inForce("go.errors.2")}, entries: none, want: notJudged("go.errors.2")},
		"skipped for the project": {rules: []model.Rule{inForce("go.errors.2")}, entries: none, skips: []model.Skip{{Rule: "go.errors.2"}}},
		"at source too":           {rules: []model.Rule{changed(inForce("go.errors.2"), atBoth)}, entries: at(plugin.SeverityWarning)},
		"weaker than at source":   {rules: []model.Rule{changed(inForce("go.errors.2"), atBoth)}, entries: at(plugin.SeverityInfo), weaker: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, a := servedAtSource(t, goRules(c.rules...), c.entries, nil)
			l.Pin.Skips = c.skips
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, f := range ofKind(got, model.GateNotJudged) {
				said = append(said, f.Msg)
			}
			if !slices.Equal(said, c.want) {
				t.Errorf("not judged %q, want %q", said, c.want)
			}
			if config := ofKind(got, model.GateToolConfig); len(config) != c.weaker {
				t.Errorf("findings of the config %+v, want %d", config, c.weaker)
			}
			if i := slices.IndexFunc(got.NotChecked, func(n model.NotChecked) bool { return n.Tool == "lint-a" }); i >= 0 {
				t.Errorf("not checked %+v, want no row of lint-a", got.NotChecked[i])
			}
		})
	}
}
