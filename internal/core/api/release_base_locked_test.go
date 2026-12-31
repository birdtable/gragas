package coreapi_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoDecisionOfARulebookOpensALockedRuleOfItsBase: an own rule that wins a
// locked rule's entry, by conflicts and a decision, is a finding of check and
// refuses the release unless the plugin calls its value the same or stricter.
//
// Risk: the locked rule stays in the release and in its lock, and its check is
// gone.
func TestNoDecisionOfARulebookOpensALockedRuleOfItsBase(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		value       any
		below, open bool
		by          string
		target      model.TargetType
		owner       *model.BindingOwner
	}{
		"a looser winner":                  {value: int64(20), by: "company"},
		"a stricter one":                   {value: int64(5)},
		"the same":                         {value: int64(10)},
		"a value nobody can rank":          {value: "many", by: "company"},
		"a lock of a layer below":          {value: int64(20), below: true, by: "group"},
		"an entry no locked rule has":      {value: int64(20), open: true},
		"a looser one at another target":   {value: int64(20), target: model.TargetConfig, by: "company"},
		"a stricter one at another target": {value: int64(5), target: model.TargetConfig},
		"a stricter one with an owner":     {value: int64(5), owner: &model.BindingOwner{What: "the wiring file"}, by: "company"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			company := proveBookValue(testedAs(), boundAs(func(b *model.Binding) { b.Value = int64(10) }), func(b *model.Book) {
				if c.below {
					// as the release of a second layer holds it
					b.Identity.Bases = []model.Base{{Name: "group", Version: "0.1.0", Source: fixtureParent,
						Fingerprint: model.Digest("t2:" + strings.Repeat("0", 64)), Lock: []string{"go.errors.1"}}}
					b.Identity.Base = &model.Base{Name: "group", Version: "0.1.0", Source: fixtureParent, Fingerprint: b.Identity.Bases[0].Fingerprint}
				}
			})
			company.Identity.Name, company.Identity.Version = "company", "0.9.0"
			base := porttest.BookFiles(company)
			// the fixture writes no lock of a book's own
			if !c.below && !c.open {
				base["rulebook.json"] = strings.Replace(base["rulebook.json"], "{", `{"lock":["go.errors.1"],`, 1)
			}
			base["pairs/go.errors.1/1/good.go"], base["pairs/go.errors.1/1/bad.go"] = "package x\n", "package x // bad\n"

			own := proveBookValue().Rules[0]
			own.ID, own.Pairs = "go.errors.3", nil
			own.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.1"}}
			own.Bindings[0].Value, own.Bindings[0].Pair, own.Bindings[0].PairPath = c.value, 0, ""
			own.Bindings[0].Owner = c.owner
			if c.target != "" {
				own.Bindings[0].Target = c.target
			}
			pw, releases := overTheBase(t, base, func(b *model.Book) {
				b.Rules = []model.Rule{own}
				b.Decisions = []model.Decision{{Slug: "ours-wins", Title: "Ours", Text: "Ours wins.", Who: "Ada", Date: "2026-11-29",
					Cites: &model.Cites{Bindings: []string{"go.errors.3 lint-a wrap-errors"}}}}
			})

			want := ""
			if c.by != "" {
				want = "go.errors.1 is locked by the rulebook " + c.by + ", and the rule go.errors.3 wins lint-a wrap-errors over it by the decision ours-wins"
			}
			judge := func(where string, said []string) {
				t.Helper()
				all := strings.Join(said, "\n")
				if want == "" && strings.Contains(all, "is locked by") || !strings.Contains(all, want) {
					t.Errorf("%s: %q, want %q", where, all, want)
				}
			}
			plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
			if err != nil {
				t.Fatalf("PlanRelease: %v", err)
			}
			var refused []string
			for _, r := range plan.Refused {
				refused = append(refused, r.Why)
			}
			judge("release", refused)

			out, _, err := coreapi.CheckRulebook(t.Context(), pw.ports, coreapi.CheckAsk{Root: pw.root, Cache: releases.Cache, Contracts: releases.Contracts})
			if err != nil {
				t.Fatalf("CheckRulebook: %v", err)
			}
			var found []string
			for _, f := range out.Validation.Findings {
				found = append(found, f.Msg)
			}
			judge("check", found)
		})
	}
}

// TestALineOfChangeOnABasesWinnerIsHeldToTheLock: the base lets a rule of its
// own win over its locked one; a line of change may not leave that winner
// looser than the base had it, unless it is as strict as the locked rule.
func TestALineOfChangeOnABasesWinnerIsHeldToTheLock(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		had, now int64
		refused  bool
	}{
		"loosened past the lock":            {had: 5, now: 20, refused: true},
		"changed and still as strict":       {had: 5, now: 8},
		"not changed":                       {had: 5},
		"not changed, the base's is looser": {had: 20},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := lockedBase(c.had, func(b *model.Book) {
				b.Decisions = []model.Decision{oursWins("go.errors.4")}
			})
			line := ""
			if c.now != 0 {
				line = fmt.Sprintf(`"change":[{"rule":"go.errors.4","tool":"lint-a","key":"wrap-errors","value":%d,"reason":"ours"}],`, c.now)
			}
			pw, releases := overTheBaseWith(t, base, func(b *model.Book) { b.Rules = nil }, line)
			want := ""
			if c.refused {
				want = "go.errors.1 is locked by the rulebook company, and the line of change gives lint-a wrap-errors a looser value"
			}
			judgeBoth(t, pw, releases, want)
		})
	}
}

// TestCheckSaysTheWordsOfALineOfChangeOnABaseDoNothing: a release over a base
// keeps the base's sentence and examples, so a line that gives others is a
// finding.
// Risk: a rulebook's writer believes the rule is worded anew.
func TestCheckSaysTheWordsOfALineOfChangeOnABaseDoNothing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ field, given, out string }{
		"sentence":       {"sentence", `"sentence":"Wrap every error."`, "the line"},
		"examples":       {"examples", `"examples":{"good":"good.go","bad":"bad.go"}`, "the line"},
		"reason_text":    {"reason_text", `"reason_text":"Ours to say."`, "the line"},
		"by":             {"by", `"by":{"tool":"othertool","rule":"wrap-errors"}`, "the line"},
		"beside a value": {"sentence", `"value":5,"sentence":"Wrap every error."`, "sentence"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line := `"change":[{"rule":"go.errors.1",` + c.given + `,"reason":"ours"}],`
			pw, releases := overTheBaseWith(t, lockedBase(10, func(b *model.Book) { b.Identity.Lock = nil }), func(b *model.Book) { b.Rules = nil }, line)
			// the release fetches the base, which check doesn't
			plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
			if err != nil || len(plan.Refused) > 0 {
				t.Fatalf("PlanRelease: %+v, %v", plan.Refused, err)
			}
			// the line's member changes nothing: beside the lines themselves, the
			// release holds what it holds without it
			bare := ""
			if strings.Contains(c.given, `"value"`) {
				bare = `"change":[{"rule":"go.errors.1","value":5,"reason":"ours"}],`
			}
			without, others := overTheBaseWith(t, lockedBase(10, func(b *model.Book) { b.Identity.Lock = nil }), func(b *model.Book) { b.Rules = nil }, bare)
			same, err := coreapi.PlanRelease(t.Context(), without.ports, planAsk(t, without.root, others))
			if err != nil || len(same.Refused) > 0 {
				t.Fatalf("PlanRelease without the line: %+v, %v", same.Refused, err)
			}
			if got, want := ruleFiles(plan), ruleFiles(same); got != want {
				t.Errorf("the line changes the release:\n%s\nwithout it:\n%s", got, want)
			}
			want := "the line of change of go.errors.1 holds " + c.field + ", which does nothing in a rulebook over a base: take " + c.out + " out"
			if said := checkSays(t, pw, releases); !strings.Contains(said, want) {
				t.Errorf("check: %q, want %q", said, want)
			}
		})
	}
}

// ruleFiles are the rules of a planned release, as its files hold them.
func ruleFiles(plan coreapi.ReleasePlan) string {
	var held strings.Builder
	for _, f := range plan.Files {
		if strings.HasSuffix(f.Path, ".jsonl") {
			held.WriteString(f.Path + "\n" + string(f.Data))
		}
	}
	return held.String()
}

// TestCheckHidesAListedNameInWhatItFindsOfALineOnTheBase: the id is as typed,
// and the findings of a member that does nothing and of a missing field come
// after the load hid the names of its own.
// Risk: check says a name of the list on the terminal or in its SARIF.
func TestCheckHidesAListedNameInWhatItFindsOfALineOnTheBase(t *testing.T) {
	t.Parallel()
	id := func(n string) string { return "go." + madeUpName + "." + n }
	lines := `"change":[{"rule":"` + id("1") + `","sentence":"Wrap every error.","reason":"ours"},` +
		`{"rule":"` + id("2") + `","reason_text":"Ours to say.","reason":"ours"},` +
		`{"rule":"` + id("3") + `","examples":{"good":"good.go","bad":"bad.go"},"reason":"ours"},` +
		`{"rule":"` + id("4") + `","by":{"tool":"othertool","rule":"wrap-errors"},"reason":"ours"}],` +
		`"skip":[{"rule":"` + id("5") + `","reason":"ours"}],` +
		`"level":[{"for":"rule:` + id("6") + `","is":"error","reason":"ours"}],`
	base := lockedBase(10, func(b *model.Book) {
		b.Identity.Lock, b.Identity.Require = nil, []string{"owner"}
		// each line names a rule the base holds
		for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
			r := b.Rules[0]
			r.ID, r.Bindings, r.Pairs = model.RuleID(id(n)), nil, nil
			b.Rules = append(b.Rules, r)
		}
	})
	pw, releases := overTheBaseWith(t, base, func(b *model.Book) { b.Rules = nil }, lines)
	// the release fetches the base, and refuses the lines that hold no owner
	if _, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases)); err == nil || !strings.Contains(err.Error(), "holds no owner") {
		t.Fatalf("PlanRelease: %v", err)
	}
	pw.w.SeedOutside(saidNames, madeUpName+"\n")
	out, _, err := coreapi.CheckRulebook(t.Context(), pw.ports, coreapi.CheckAsk{Root: pw.root, Cache: releases.Cache, Contracts: releases.Contracts, NamesFile: saidNames})
	if err != nil {
		t.Fatalf("CheckRulebook: %v", err)
	}
	words, asked := 0, 0
	for _, f := range out.Validation.Findings {
		if strings.Contains(f.Msg, "does nothing in a rulebook over a base") {
			words++
		}
		if strings.Contains(f.Msg, "holds no owner") {
			asked++
		}
		if strings.Contains(f.Entity+f.Msg, madeUpName) {
			t.Errorf("the finding says a listed name: %q, %q", f.Entity, f.Msg)
		}
	}
	if words != 4 || asked == 0 {
		t.Errorf("%d findings of members that do nothing and %d of a missing owner, want 4 and some: %+v", words, asked, out.Validation.Findings)
	}
	sarif, err := coreapi.CheckSARIF(out, "v1.0.0")
	if err != nil {
		t.Fatalf("CheckSARIF: %v", err)
	}
	if strings.Contains(string(sarif), madeUpName) {
		t.Errorf("the SARIF says a listed name:\n%s", sarif)
	}
}

// TestARefusedLoadOverTheBaseIsSaidByCheck: a load over the base that is
// refused holds no rule to judge, so check says why and does not pass. The
// store here refuses one decision stated twice, which the test store lets by.
func TestARefusedLoadOverTheBaseIsSaidByCheck(t *testing.T) {
	t.Parallel()
	base := lockedBase(5, func(b *model.Book) { b.Decisions = []model.Decision{oursWins("go.errors.4")} })
	pw, releases := overTheBase(t, base, func(b *model.Book) {
		own := proveBookValue().Rules[0]
		own.ID, own.Pairs = "go.errors.3", nil
		own.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.1"}}
		own.Bindings[0].Pair, own.Bindings[0].PairPath = 0, ""
		b.Rules = []model.Rule{own}
		b.Decisions = []model.Decision{oursWins("go.errors.3")}
	})
	// the release fetches the base, which check doesn't
	if _, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases)); err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	pw.ports.Store = refusesTwice{pw.ports.Store}
	if said := checkSays(t, pw, releases); !strings.Contains(said, "a decision stands twice") {
		t.Errorf("check: %q, want why the load over the base is refused", said)
	}
}

// refusesTwice is a store that refuses files with the decision ours-wins twice.
type refusesTwice struct{ port.Store }

func (s refusesTwice) Load(ctx context.Context, tables []contract.Table, checks []port.TableCheck, definitions []port.Definition, files []model.StoreFile) (port.Rulebook, error) {
	for _, f := range files {
		if strings.HasSuffix(f.Name, "decisions.jsonl") && bytes.Count(f.Data, []byte(`"ours-wins"`)) > 1 {
			return nil, fmt.Errorf("%w: a decision stands twice", port.ErrRulebookRefused)
		}
	}
	return s.Store.Load(ctx, tables, checks, definitions, files)
}

// lockedBase is the release of company: go.errors.1 at 10, locked, and
// go.errors.4, not locked, in a declared conflict with it at value.
func lockedBase(value int64, edit func(*model.Book)) map[string]string {
	company := proveBookValue(testedAs(), boundAs(func(b *model.Binding) { b.Value = int64(10) }), func(b *model.Book) {
		other := proveBookValue().Rules[0]
		other.ID, other.Pairs = "go.errors.4", nil
		other.Relations = &model.Relations{Conflicts: []model.RuleID{"go.errors.1"}}
		other.Bindings[0].Value, other.Bindings[0].Pair, other.Bindings[0].PairPath = value, 0, ""
		b.Rules = append(b.Rules, other)
	}, edit)
	company.Identity.Name, company.Identity.Version = "company", "0.9.0"
	base := porttest.BookFiles(company)
	base["rulebook.json"] = strings.Replace(base["rulebook.json"], "{", `{"lock":["go.errors.1"],`, 1)
	base["pairs/go.errors.1/1/good.go"], base["pairs/go.errors.1/1/bad.go"] = "package x\n", "package x // bad\n"
	return base
}

// oursWins is the decision that winner wins the entry.
func oursWins(winner string) model.Decision {
	return model.Decision{Slug: "ours-wins", Title: "Ours", Text: winner + " wins.", Who: "Ada", Date: "2026-11-29",
		Cites: &model.Cites{Bindings: []string{winner + " lint-a wrap-errors"}}}
}

func checkSays(t *testing.T, pw proveWorld, releases coreapi.Releases) string {
	t.Helper()
	out, _, err := coreapi.CheckRulebook(t.Context(), pw.ports, coreapi.CheckAsk{Root: pw.root, Cache: releases.Cache, Contracts: releases.Contracts})
	if err != nil {
		t.Fatalf("CheckRulebook: %v", err)
	}
	var found []string
	for _, f := range out.Validation.Findings {
		found = append(found, f.Msg)
	}
	return strings.Join(found, "\n")
}

// judgeBoth holds the release's refusals and check's findings to want, the
// start of a lock's line, "" for none.
func judgeBoth(t *testing.T, pw proveWorld, releases coreapi.Releases, want string) {
	t.Helper()
	plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
	var refused []string
	if err != nil {
		refused = append(refused, err.Error())
	}
	for _, r := range plan.Refused {
		refused = append(refused, r.Why)
	}
	for where, said := range map[string]string{"release": strings.Join(refused, "\n"), "check": checkSays(t, pw, releases)} {
		if want == "" && strings.Contains(said, "is locked by") || !strings.Contains(said, want) {
			t.Errorf("%s: %q, want %q", where, said, want)
		}
	}
}

// overTheBaseWith is overTheBase with members, ended by a comma, put into the
// rulebook's own rulebook.json.
func overTheBaseWith(t *testing.T, base map[string]string, edit func(*model.Book), members string) (proveWorld, coreapi.Releases) {
	t.Helper()
	pw, _ := overTheBase(t, base, edit)
	file := strings.Replace(read(t, pw.w, pw.root, "book/rulebook.json"), "{", "{"+members, 1)
	return overTheBase(t, base, edit, map[string]string{"book/rulebook.json": file})
}
