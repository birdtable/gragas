package release_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// severityRank is the order the tests' comparison holds severities in.
func severityRank(s model.Severity) int {
	return slices.Index([]model.Severity{"off", "info", "warning", "error"}, s)
}

// bySeverity is a CompareBinding that ranks the severity and calls any other
// difference one it cannot rank. It is the inverse of itself: what it calls
// tighter one way it calls looser the other.
func bySeverity(was, now model.Binding) release.Order {
	switch {
	case severityRank(now.Severity) > severityRank(was.Severity):
		return release.OrderTighter
	case severityRank(now.Severity) < severityRank(was.Severity):
		return release.OrderLooser
	}
	return release.OrderUnknown
}

func bind(tool, key string, sev model.Severity, value any, rung model.Rung) model.Binding {
	return model.Binding{Tool: tool, Target: "file", Key: key, Value: value, Severity: sev, Rung: rung}
}

func rule(id string, status model.Status, bs ...model.Binding) model.Rule {
	return model.Rule{ID: model.RuleID(id), Status: status, Strength: "must", Statement: "says " + id, Bindings: bs}
}

func bundle(version string, rules ...model.Rule) model.Bundle {
	return model.Bundle{
		Release: model.BundleRelease{Version: version},
		Book:    model.Book{Rules: rules},
	}
}

// ruleOf is the diff of the rule id, which the test requires.
func ruleOf(t *testing.T, d release.Delta, id string) release.RuleDiff {
	t.Helper()
	for _, r := range d.Rules {
		if string(r.ID) == id {
			return r
		}
	}
	t.Fatalf("the diff names no rule %s: %+v", id, d.Rules)
	return release.RuleDiff{}
}

func bindingChanges(r release.RuleDiff) []release.BindingChange {
	var out []release.BindingChange
	for _, b := range r.Bindings {
		out = append(out, b.Change)
	}
	return out
}

// releases are three releases that, taken in pairs, show every change the diff
// lists at least once, after the fixture base's three (1.0.0 to 1.2.0).
func releases() (v100, v110, v120 model.Bundle) {
	v100 = bundle("1.0.0",
		withBinding(rule("go.errors.1", model.Trial, bind("golangci", "errcheck", "warning", true, 2)), func(b *model.Binding) { b.Remedy = "fix-a" }),
		withScope(rule("go.layout.1", model.Active, bind("golangci", "globals", "error", true, 2)), []string{"a/"}),
		rule("base.naming.2", model.Active, bind("lint", "naming", "error", true, 2)),
		rule("base.old.1", model.Active, bind("lint", "old", "error", true, 2)),
		rule("go.mod.1", model.Active, bind("go", "mod-a", "error", 1, 3)),
		rule("web.cmp.1", model.Active, bind("web", "x", "error", true, 2)),
		rule("web.cmp.2", model.Active, bind("web", "y", "error", 1, 2)),
		rule("web.rev.1", model.Active, bind("web", "z", "error", true, 6), bind("web", "w", "error", true, 6)),
	)
	errors1 := withBinding(rule("go.errors.1", model.Active,
		bind("golangci", "errcheck", "error", true, 2), bind("golangci", "errorlint", "error", true, 2)), func(b *model.Binding) {
		if b.Key == "errcheck" {
			b.Remedy = "fix-b"
		}
	})
	errors1.Strength = "should"
	errors1.Statement = "says go.errors.1 otherwise"
	errors1.Reasoning = &model.Reasoning{Definition: "because"}
	naming2 := rule("base.naming.2", model.Retired, bind("lint", "naming", "error", true, 2))
	naming2.ReplacedBy = "base.naming.1"
	v110 = bundle("1.1.0",
		errors1,
		withScope(rule("go.layout.1", model.Active, bind("golangci", "globals", "error", true, 2)), []string{"a/", "b/"}),
		naming2,
		rule("base.naming.1", model.Active, bind("lint", "naming1", "error", true, 2)),
		rule("go.mod.1", model.Active, bind("go", "mod-b", "error", 1, 3)),
		rule("web.cmp.1", model.Active, bind("web", "x", "info", true, 2)),
		rule("web.cmp.2", model.Active, bind("web", "y", "error", 2, 2)),
		rule("web.rev.1", model.Active, bind("web", "z", "error", true, 6)),
	)
	naming2again := rule("base.naming.2", model.Active, bind("lint", "naming", "error", true, 2))
	layout2 := withScope(rule("go.layout.2", model.Active, bind("golangci", "globals", "error", true, 2)), []string{"a/", "b/"})
	layout2.Aliases = []model.RuleID{"go.layout.1"}
	layout2.Statement = "says go.layout.1"
	v120 = bundle("1.2.0",
		errors1,
		layout2,
		naming2again,
		rule("base.naming.1", model.Active, bind("lint", "naming1", "error", true, 2)),
		rule("go.mod.1", model.Active, bind("go", "mod-b", "error", 1, 3)),
		rule("web.cmp.1", model.Active, bind("web", "x", "error", true, 2)),
		rule("web.cmp.2", model.Active, bind("web", "y", "error", 2, 2)),
		rule("web.rev.1", model.Active, bind("web", "z", "error", true, 6)),
		rule("web.forms.1", model.Trial, bind("web", "forms", "warning", true, 3)),
	)
	return v100, v110, v120
}

func withBinding(r model.Rule, edit func(*model.Binding)) model.Rule {
	bs := slices.Clone(r.Bindings)
	for i := range bs {
		edit(&bs[i])
	}
	r.Bindings = bs
	return r
}

func withScope(r model.Rule, paths []string) model.Rule {
	r.Scope = &model.RuleScope{Paths: paths}
	return r
}

// TestDiffNamesEveryKindOfChangeOverTheThreeReleases: each change a rule, a
// binding, and a preset entry can show is listed at least once
// by the three releases, and a rule's changes are those it should have.
// Risk: a kind the diff cannot tell is a bump and a changelog that miss it.
func TestDiffNamesEveryKindOfChangeOverTheThreeReleases(t *testing.T) {
	t.Parallel()
	v100, v110, v120 := releases()
	d1 := release.Diff(v100, v110, bySeverity)
	d2 := release.Diff(v110, v120, bySeverity)
	d3 := release.Diff(v100, v120, bySeverity)
	checkRules(t, d1, d2, d3)
	checkBindings(t, d1)
	checkKindsSeen(t, d1, d2, d3)
}

func checkRules(t *testing.T, d1, d2, d3 release.Delta) {
	t.Helper()
	errs := ruleOf(t, d1, "go.errors.1")
	for _, c := range []release.RuleChange{release.RuleStrength, release.RuleStatement, release.RuleExplanation, release.RuleRemedy} {
		if !errs.Has(c) {
			t.Errorf("go.errors.1 1.0.0 to 1.1.0 lacks %q: %v", c, errs.Changes)
		}
	}
	if got := bindingChanges(errs); !slices.Equal(got, []release.BindingChange{release.BindingTightened, release.BindingRemedy, release.BindingAdded}) {
		t.Errorf("go.errors.1 bindings = %v", got)
	}
	if r := ruleOf(t, d1, "go.layout.1"); !slices.Equal(r.Changes, []release.RuleChange{release.RuleScope}) {
		t.Errorf("go.layout.1 = %v, want only a scope change", r.Changes)
	}
	if r := ruleOf(t, d1, "base.naming.2"); !slices.Equal(r.Changes, []release.RuleChange{release.RuleRetired, release.RuleReplaced}) {
		t.Errorf("base.naming.2 = %v", r.Changes)
	}
	if r := ruleOf(t, d1, "base.naming.1"); !slices.Equal(r.Changes, []release.RuleChange{release.RuleAdded}) {
		t.Errorf("base.naming.1 = %v", r.Changes)
	}
	if r := ruleOf(t, d1, "base.old.1"); !slices.Equal(r.Changes, []release.RuleChange{release.RuleRemoved}) {
		t.Errorf("base.old.1 = %v", r.Changes)
	}
	if r := ruleOf(t, d2, "base.naming.2"); !r.Has(release.RuleRestored) || !r.Has(release.RuleReplaced) {
		t.Errorf("base.naming.2 1.1.0 to 1.2.0 = %v", r.Changes)
	}
	if r := ruleOf(t, d2, "go.layout.2"); r.Was != "go.layout.1" || !slices.Equal(r.Changes, []release.RuleChange{release.RuleRenumbered}) {
		t.Errorf("go.layout.2 = %+v, want one rename of go.layout.1", r)
	}
	for _, r := range d2.Rules {
		if r.ID == "go.layout.1" {
			t.Errorf("a renumbered rule is also listed under its old id: %+v", r)
		}
	}
	if r := ruleOf(t, d2, "web.forms.1"); !slices.Equal(r.Changes, []release.RuleChange{release.RuleAdded}) {
		t.Errorf("web.forms.1 = %v", r.Changes)
	}
	if r := ruleOf(t, d3, "go.layout.2"); r.Was != "go.layout.1" || !r.Has(release.RuleScope) {
		t.Errorf("go.layout.2 over both = %+v, want a rename with the scope change", r)
	}
}

func checkBindings(t *testing.T, d1 release.Delta) {
	t.Helper()
	if r := ruleOf(t, d1, "go.mod.1"); len(r.Bindings) != 1 || r.Bindings[0].Change != release.BindingMoved || r.Bindings[0].Was == nil || r.Bindings[0].Was.Key != "mod-a" || r.Bindings[0].Entry.Key != "mod-b" {
		t.Errorf("go.mod.1 = %+v, want one binding moved from mod-a to mod-b", r.Bindings)
	}
	if got := bindingChanges(ruleOf(t, d1, "web.cmp.1")); !slices.Equal(got, []release.BindingChange{release.BindingLoosened}) {
		t.Errorf("web.cmp.1 = %v", got)
	}
	cmp := bindingChanges(ruleOf(t, d1, "web.cmp.2"))
	if !slices.Equal(cmp, []release.BindingChange{release.BindingCannotCompare}) || !cmp[0].Loosened() {
		t.Errorf("web.cmp.2 = %v, want one that cannot be compared, which counts as loosened", cmp)
	}
}

func checkKindsSeen(t *testing.T, d1, d2, d3 release.Delta) {
	t.Helper()
	rules, bindings, presets := map[release.RuleChange]bool{}, map[release.BindingChange]bool{}, map[release.PresetChange]bool{}
	for _, d := range []release.Delta{d1, d2, d3} {
		for _, r := range d.Rules {
			for _, c := range r.Changes {
				rules[c] = true
			}
			for _, b := range r.Bindings {
				bindings[b.Change] = true
			}
		}
		for _, p := range d.Presets {
			presets[p.Change] = true
		}
	}
	for _, c := range []release.RuleChange{release.RuleAdded, release.RuleRemoved, release.RuleRenumbered, release.RuleRetired, release.RuleRestored, release.RuleReplaced,
		release.RuleStatus, release.RuleStrength, release.RuleScope, release.RuleStatement, release.RuleExplanation, release.RuleRemedy} {
		if !rules[c] {
			t.Errorf("no release pair shows the rule change %q", c)
		}
	}
	for _, c := range []release.BindingChange{release.BindingAdded, release.BindingRemoved, release.BindingTightened, release.BindingLoosened, release.BindingCannotCompare, release.BindingMoved, release.BindingRemedy} {
		if !bindings[c] {
			t.Errorf("no release pair shows the binding change %q", c)
		}
	}
	for _, c := range []release.PresetChange{release.PresetAdded, release.PresetRemoved} {
		if !presets[c] {
			t.Errorf("no release pair shows the preset change %q", c)
		}
	}
}

// TestDiffOfTheThreeReleasesIsTheGolden: the diffs of the three releases, in
// pairs, as the golden keeps them. The gate compares the golden and never
// writes it (tests.generated.5).
func TestDiffOfTheThreeReleasesIsTheGolden(t *testing.T) {
	t.Parallel()
	v100, v110, v120 := releases()
	var b strings.Builder
	for _, p := range []struct {
		name     string
		old, now model.Bundle
	}{{"1.0.0 to 1.1.0", v100, v110}, {"1.1.0 to 1.2.0", v110, v120}, {"1.0.0 to 1.2.0", v100, v120}} {
		out, err := json.MarshalIndent(release.Diff(p.old, p.now, bySeverity), "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "# %s\n%s\n", p.name, out)
	}
	configtest.Golden(t, "diff-releases.golden", []byte(b.String()))
}

// TestExplanationAloneIsAnExplanationChange: a change of the reasoning's prose
// and nothing else lists that and no binding. Risk: a patch release read as a
// minor one.
func TestExplanationAloneIsAnExplanationChange(t *testing.T) {
	t.Parallel()
	was := rule("a.b.1", model.Active, bind("t", "k", "error", true, 2))
	now := was
	now.Reasoning = &model.Reasoning{Pros: []string{"it is clearer"}}
	then := was
	then.Bindings = []model.Binding{was.Bindings[0]}
	then.Bindings[0].Reason = "now said otherwise"
	d := release.Diff(bundle("1", was), bundle("2", now), bySeverity)
	if len(d.Rules) != 1 || !slices.Equal(d.Rules[0].Changes, []release.RuleChange{release.RuleExplanation}) || len(d.Rules[0].Bindings) != 0 {
		t.Errorf("diff = %+v, want one explanation change", d.Rules)
	}
	if got := release.Diff(bundle("1", was), bundle("2", then), bySeverity); !got.Empty() {
		t.Errorf("a binding's reason is prose and no change: %+v", got)
	}
}

// TestANilComparisonCannotCompare: with no comparison given, a binding that
// differs is one that cannot be compared, which counts as loosened.
func TestANilComparisonCannotCompare(t *testing.T) {
	t.Parallel()
	was := rule("a.b.1", model.Active, bind("t", "k", "error", true, 2))
	now := rule("a.b.1", model.Active, bind("t", "k", "off", true, 2))
	d := release.Diff(bundle("1", was), bundle("2", now), nil)
	if got := bindingChanges(d.Rules[0]); !slices.Equal(got, []release.BindingChange{release.BindingCannotCompare}) {
		t.Errorf("bindings = %v", got)
	}
}

// TestSeveralBindingsLeftAreNotMoved: a move is the one binding of a tool and
// target that left and the one that came; two of each are removed and added.
func TestSeveralBindingsLeftAreNotMoved(t *testing.T) {
	t.Parallel()
	was := rule("a.b.1", model.Active, bind("t", "a", "error", true, 2), bind("t", "b", "error", true, 2))
	now := rule("a.b.1", model.Active, bind("t", "c", "error", true, 2), bind("t", "d", "error", true, 2))
	d := release.Diff(bundle("1", was), bundle("2", now), bySeverity)
	want := []release.BindingChange{release.BindingRemoved, release.BindingRemoved, release.BindingAdded, release.BindingAdded}
	if got := bindingChanges(d.Rules[0]); !slices.Equal(got, want) {
		t.Errorf("bindings = %v, want %v", got, want)
	}
}

// generated is a bundle made from the seed: a few rules out of a small pool, of
// each status, with a few bindings each.
// gen is a seeded source of small numbers, the same from run to run.
type gen struct{ state uint64 }

// Intn is a number from 0 up to n.
func (g *gen) Intn(n int) int {
	g.state = g.state*6364136223846793005 + 1442695040888963407
	return int(g.state>>33) % n
}

func generated(r *gen, version string) model.Bundle {
	var rules []model.Rule
	sevs := []model.Severity{"off", "info", "warning", "error"}
	for i := range 5 {
		if r.Intn(4) == 0 {
			continue
		}
		id := fmt.Sprintf("p.q.%d", i)
		if r.Intn(5) == 0 {
			id += "x"
		}
		status := []model.Status{model.Active, model.Trial, model.Retired}[r.Intn(3)]
		var bs []model.Binding
		for _, key := range []string{"k0", "k1", "k2", "k3"} {
			if r.Intn(2) == 0 {
				continue
			}
			b := bind([]string{"ta", "tb"}[r.Intn(2)], key+fmt.Sprint(r.Intn(2)), sevs[r.Intn(4)], r.Intn(3), model.Rung(2+r.Intn(5)))
			b.Remedy = []string{"", "r1", "r2"}[r.Intn(3)]
			if !slices.ContainsFunc(bs, func(o model.Binding) bool { return o.Tool == b.Tool && o.Key == b.Key }) {
				bs = append(bs, b)
			}
		}
		x := rule(id, status, bs...)
		x.Strength = []model.Strength{"must", "should"}[r.Intn(2)]
		x.Statement = fmt.Sprint("s", r.Intn(2))
		if r.Intn(2) == 0 {
			x.Reasoning = &model.Reasoning{Definition: fmt.Sprint("d", r.Intn(2))}
		}
		if r.Intn(3) == 0 {
			x.Scope = &model.RuleScope{Paths: []string{fmt.Sprint("dir", r.Intn(2))}}
		}
		if base, ok := strings.CutSuffix(id, "x"); ok {
			x.Aliases = []model.RuleID{model.RuleID(base)}
		}
		rules = append(rules, x)
	}
	return bundle(version, rules...)
}

// invert is the diff of the reverse pair as the diff of the pair says it:
// each kind its inverse, a rename and a move the other way round.
func invert(d release.Delta) release.Delta {
	var out release.Delta
	for _, r := range d.Rules {
		n := release.RuleDiff{ID: r.ID, Was: r.Was, WasStrength: r.Strength, Strength: r.WasStrength, WasStatus: r.Status, Status: r.WasStatus}
		if r.Was != "" {
			n.ID, n.Was = r.Was, r.ID
		}
		for _, c := range r.Changes {
			n.Changes = append(n.Changes, c.Inverse())
		}
		for _, b := range r.Bindings {
			nb := release.BindingDiff{Entry: b.Entry, Was: b.Was, Change: b.Change.Inverse()}
			if b.Was != nil {
				e := *b.Was
				nb.Entry, nb.Was = e, &release.BoundEntry{Tool: b.Entry.Tool, Target: b.Entry.Target, Key: b.Entry.Key}
			}
			n.Bindings = append(n.Bindings, nb)
		}
		out.Rules = append(out.Rules, n)
	}
	for _, p := range d.Presets {
		out.Presets = append(out.Presets, release.PresetDiff{Entry: p.Entry, Change: p.Change.Inverse()})
	}
	return settled(out)
}

// settled is d with each list in one order, so two diffs of one difference are
// equal whatever order they were made in.
func settled(d release.Delta) release.Delta {
	for i := range d.Rules {
		d.Rules[i].ReplacedBy = "" // the new release's fact only: no inverse
	}
	slices.SortFunc(d.Rules, func(a, b release.RuleDiff) int { return strings.Compare(string(a.ID), string(b.ID)) })
	for i := range d.Rules {
		slices.Sort(d.Rules[i].Changes)
		slices.SortFunc(d.Rules[i].Bindings, func(a, b release.BindingDiff) int {
			return strings.Compare(fmt.Sprintf("%v %v %v", a.Entry, a.Was, a.Change), fmt.Sprintf("%v %v %v", b.Entry, b.Was, b.Change))
		})
	}
	slices.SortFunc(d.Presets, func(a, b release.PresetDiff) int {
		return strings.Compare(fmt.Sprintf("%v %v", a.Entry, a.Change), fmt.Sprintf("%v %v", b.Entry, b.Change))
	})
	return d
}

// dump is d as text, which says what differs when two diffs are not equal.
func dump(d release.Delta) string {
	b, err := json.Marshal(d)
	if err != nil {
		return err.Error()
	}
	for _, r := range d.Rules {
		for _, x := range r.Bindings {
			if x.Was != nil {
				b = fmt.Appendf(b, " [%s was %v]", r.ID, *x.Was)
			}
		}
	}
	return string(b)
}

// TestDiffOfABundleWithItselfIsEmptyAndTheReverseIsTheInverse (property): over
// generated bundles, diff(a, a) is empty and diff(b, a) is diff(a, b) with each
// kind its inverse, a rename and a move the other way. Risk: a diff that is not
// one fact in two directions, so a bump that differs by which release is read
// first.
func TestDiffOfABundleWithItselfIsEmptyAndTheReverseIsTheInverse(t *testing.T) {
	t.Parallel()
	for seed := range int64(400) {
		r := &gen{state: uint64(seed)}
		a, b := generated(r, "1"), generated(r, "2")
		if d := release.Diff(a, a, bySeverity); !d.Empty() {
			t.Fatalf("seed %d: diff(a, a) = %s", seed, dump(d))
		}
		if d := release.Diff(b, b, bySeverity); !d.Empty() {
			t.Fatalf("seed %d: diff(b, b) = %s", seed, dump(d))
		}
		ab, ba := settled(release.Diff(a, b, bySeverity)), settled(release.Diff(b, a, bySeverity))
		if got, want := dump(ba), dump(invert(ab)); got != want {
			t.Fatalf("seed %d: diff(b, a) is not the inverse of diff(a, b)\n got: %s\nwant: %s", seed, got, want)
		}
	}
}

// TestDiffNeverReadsADisplayOnlyField: arch.ports.19. A binding's reason and a
// message are prose, and no condition of the diff reads one. The prose the diff
// does compare, a statement, an explanation, is a
// fact it lists, and the trust-line test finds no decision in it. Planted: a read of
// a reason is found; the control, one of the severity, is not.
func TestDiffNeverReadsADisplayOnlyField(t *testing.T) {
	t.Parallel()
	if got := mapReads(t, "planted.go", "package p\nfunc f(b B) bool { if b.Reason != \"\" { return true }; return false }"); len(got) == 0 {
		t.Fatal("a planted read of a reason was not found")
	}
	if got := mapReads(t, "control.go", "package p\nfunc f(b B) bool { if b.Severity != \"\" { return true }; return false }"); len(got) != 0 {
		t.Fatalf("control found %v", got)
	}
	src, err := os.ReadFile("diff.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := mapReads(t, "diff.go", string(src)); len(got) != 0 {
		t.Errorf("%v: the diff decides on a field that is display only", got)
	}
}

// TestAnExemptionRegroupedFromAndToOrIsAScopeChange: an exemption of a path and
// a kind together exempts where both hold, and a bundle lists each on its own,
// which reads back as either. A rule that holds one together is never the same
// scope as the flattened rule, so a release that widens it is seen; two lists
// written alike, and two of one path or one kind each, are the same scope.
func TestAnExemptionRegroupedFromAndToOrIsAScopeChange(t *testing.T) {
	t.Parallel()
	with := func(es ...model.Exemption) model.Bundle {
		r := rule("a.b.1", model.Active)
		r.Exemptions = es
		return bundle("1", r)
	}
	and := with(model.Exemption{Paths: []string{"gen/**"}, Kinds: []string{"test"}, Reason: "x"})
	or := with(model.Exemption{Paths: []string{"gen/**"}, Reason: "x"}, model.Exemption{Kinds: []string{"test"}, Reason: "x"})
	for name, c := range map[string]struct {
		was, now model.Bundle
		changed  bool
	}{
		"and to or":      {and, or, true},
		"or to and":      {or, and, true},
		"the same and":   {and, and, false},
		"the same or":    {or, or, false},
		"a reason alone": {with(model.Exemption{Paths: []string{"a"}, Reason: "x"}), with(model.Exemption{Paths: []string{"a"}, Reason: "y"}), false},
		// each kind of a folder has to be in one exemption, so how they are grouped is what it lifts
		"kinds grouped or split": {with(model.Exemption{Kinds: []string{"a", "b"}}), with(model.Exemption{Kinds: []string{"a"}}, model.Exemption{Kinds: []string{"b"}}), true},
		"paths grouped or split": {with(model.Exemption{Paths: []string{"a", "b"}}), with(model.Exemption{Paths: []string{"a"}}, model.Exemption{Paths: []string{"b"}}), false},
	} {
		d := release.Diff(c.was, c.now, bySeverity)
		got := len(d.Rules) == 1 && d.Rules[0].Has(release.RuleScope)
		if got != c.changed {
			t.Errorf("%s: scope changed = %v, want %v (%+v)", name, got, c.changed, d.Rules)
		}
	}
}

// TestAChangedPlaceOrMarkIsABindingChange: what a binding fills from a place,
// and what shows that a project has the place, decide what check says, so a
// release that changes either is not the same binding.
//
// Risk: a release moves a rule to another place, or drops a mark, unsaid.
func TestAChangedPlaceOrMarkIsABindingChange(t *testing.T) {
	t.Parallel()
	was := rule("a.b.1", model.Active, bind("t", "k", "error", true, 2))
	was.Bindings[0].Fills = map[string]any{"/deny/0": "views"}
	was.Bindings[0].ShownBy = []model.ShownMark{{Path: "**/*.tsx"}}
	for name, edit := range map[string]func(*model.Binding){
		"the place": func(b *model.Binding) { b.Fills = map[string]any{"/deny/0": "routes"} },
		"the mark":  func(b *model.Binding) { b.ShownBy = []model.ShownMark{{Dependency: "swr"}} },
		"no mark":   func(b *model.Binding) { b.ShownBy = nil },
	} {
		now := was
		now.Bindings = []model.Binding{was.Bindings[0]}
		edit(&now.Bindings[0])
		d := release.Diff(bundle("1", was), bundle("2", now), bySeverity)
		if len(d.Rules) != 1 || len(d.Rules[0].Bindings) != 1 {
			t.Errorf("%s: diff = %+v", name, d.Rules)
		}
	}
}

// TestChangedFilesOfARuleAreAScopeChange: the files a rule is about decide
// whether check asks a project for the place the rule waits for, so a release
// that changes them says so.
//
// Risk: a release turns check red with nothing in its changes that says why.
func TestChangedFilesOfARuleAreAScopeChange(t *testing.T) {
	t.Parallel()
	was := rule("a.b.1", model.Active)
	was.Files = []string{"**/*.tsx"}
	for name, c := range map[string]struct {
		files   []string
		changed bool
	}{
		"wider": {[]string{"**/*.tsx", "**/*.ts"}, true},
		"other": {[]string{"**/*.go"}, true},
		"none":  {nil, true},
		"same":  {[]string{"**/*.tsx"}, false},
	} {
		now := was
		now.Files = c.files
		d := release.Diff(bundle("1", was), bundle("2", now), bySeverity)
		got := len(d.Rules) == 1 && d.Rules[0].Has(release.RuleScope)
		if got != c.changed {
			t.Errorf("%s: scope changed = %v, want %v (%+v)", name, got, c.changed, d.Rules)
		}
	}
}
