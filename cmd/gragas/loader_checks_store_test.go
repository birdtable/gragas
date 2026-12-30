package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// storeRows are a table's rows, one JSON object each, by the table's name.
type storeRows map[string][]string

// brokenRows are one check's rows broken by hand: held are rows the check
// lets load, broken are the same with the rule broken.
type brokenRows struct {
	check        string
	held, broken storeRows
}

const (
	heldRule    = `{"rule_id":"go.errors.1","statement":"x","strength":"must","status":"active","origin":"authored"}`
	heldBinding = `{"rule_id":"go.errors.1","n":1,"tool_id":"t","target":"source","entry":"e","rung":1,"run_point":"push",`
)

func bindingRows(tail string) storeRows {
	return storeRows{"bindings": {heldBinding + tail + `}`}}
}

func bindingCases() []brokenRows {
	return []brokenRows{
		{
			check:  "a rule's id does not start with " + model.EnginePart,
			held:   storeRows{"rules": {heldRule}},
			broken: storeRows{"rules": {strings.Replace(heldRule, "go.errors.1", model.EnginePart+".errors.1", 1)}},
		},
		{
			check:  "a binding that is off gives a reason",
			held:   bindingRows(`"severity":"off","reason":"slow"`),
			broken: bindingRows(`"severity":"off","reason":"  "`),
		},
		{
			check:  "a binding's reason is one line of text",
			held:   bindingRows(`"severity":"off","reason":"slow"`),
			broken: bindingRows(`"severity":"off","reason":"slow\nand old"`),
		},
	}
}

const (
	heldDecision = `{"decision_id":"d1","title":"t","text":"x","rejected":[],"cited_sources":[],"cited_rules":["go.errors.1"],"cited_bindings":[],"who":"w","decided_on":"2026-01-02"}`
	heldReason   = `{"rule_id":"go.errors.1","definition":"x","pros":[],"cons":[],"decision":"d1"}`
	heldSource   = `{"source_id":"s1","kind":"own-decision","title":"t","locator":"decision:d1"}`
	heldCite     = `{"rule_id":"go.errors.1","n":1,"source_id":"s1","backs":"statement"}`
	heldPart     = `{"tag_id":"go","dimension_id":"part","description":"x"}`
	heldTerm     = `{"term_id":"a-term","definition":"x"}`
)

func referenceCases() []brokenRows {
	return []brokenRows{
		{
			check:  "a decision cites only rules that exist",
			held:   storeRows{"rules": {heldRule}, "decisions": {heldDecision}},
			broken: storeRows{"rules": {heldRule}, "decisions": {strings.Replace(heldDecision, `["go.errors.1"]`, `["go.errors.9"]`, 1)}},
		},
		{
			check:  "a rule's reasoning names a decision that exists",
			held:   storeRows{"decisions": {heldDecision}, "rule_reasoning": {heldReason}},
			broken: storeRows{"decisions": {heldDecision}, "rule_reasoning": {strings.Replace(heldReason, `"d1"`, `"d9"`, 1)}},
		},
		{
			check:  "an own decision a rule cites names a decision that exists",
			held:   storeRows{"decisions": {heldDecision}, "sources": {heldSource}, "rule_sources": {heldCite}},
			broken: storeRows{"decisions": {heldDecision}, "sources": {strings.Replace(heldSource, ":d1", ":d9", 1)}, "rule_sources": {heldCite}},
		},
	}
}

// loaderChecks is the list, or a failed test.
func loaderChecks(t *testing.T) []port.TableCheck {
	t.Helper()
	checks, err := contract.LoaderChecks()
	if err != nil {
		t.Fatal(err)
	}
	return checks
}

// loadRows loads rows into the store with one check over them.
func loadRows(t *testing.T, c port.TableCheck, rows storeRows) error {
	t.Helper()
	names := contract.TableFiles()
	var files []model.StoreFile
	for table, lines := range rows {
		files = append(files, model.StoreFile{Name: names[table], Data: []byte(strings.Join(lines, "\n") + "\n")})
	}
	rb, err := store.New(names, nil).Load(t.Context(), contract.Tables(), []port.TableCheck{c}, nil, files)
	if err == nil {
		t.Cleanup(func() { _ = rb.Close() })
	}
	return err
}

// TestEachLoaderCheckRefusesItsBrokenRow: every check of contract.LoaderChecks
// lets a sound row load and refuses the same row broken by hand, naming itself.
// Risk: a check's query returns no row for what it is there to refuse, and a
// rulebook the old reader refused loads.
func TestEachLoaderCheckRefusesItsBrokenRow(t *testing.T) {
	t.Parallel()
	cases := slices.Concat(bindingCases(), referenceCases(), shapeCases())
	// The keys' checks are broken a kind of target at a time, below.
	checks := slices.DeleteFunc(loaderChecks(t), isKeyCheck)
	for _, b := range cases {
		if !slices.ContainsFunc(checks, func(c port.TableCheck) bool { return c.Name == b.check }) {
			t.Errorf("a case is for %q, which is no check", b.check)
		}
	}
	for _, c := range checks {
		mine := slices.DeleteFunc(slices.Clone(cases), func(b brokenRows) bool { return b.check != c.Name })
		if len(mine) == 0 {
			t.Errorf("the check %q has no broken row", c.Name)
		}
		for _, broken := range mine {
			t.Run(c.Name, func(t *testing.T) {
				t.Parallel()
				if err := loadRows(t, c, broken.held); err != nil {
					t.Fatalf("the sound rows: %v", err)
				}
				err := loadRows(t, c, broken.broken)
				if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.Name) {
					t.Fatalf("the broken rows: %v, want a refusal naming the check", err)
				}
			})
		}
	}
}

// TestTwoRulesOnOneKeyOfGragasAreRefused: a key check computes is bound by one
// rule, and both are named. Risk: the later rule takes the key and the first is
// lost without a word.
func TestTwoRulesOnOneKeyOfGragasAreRefused(t *testing.T) {
	t.Parallel()
	two := func(status, first, second string) storeRows {
		return storeRows{
			"rules":    {ruleOfStatus("go.errors.1", "active"), ruleOfStatus("go.errors.2", status)},
			"bindings": {onKey("go.errors.1", first), onKey("go.errors.2", second)},
		}
	}
	for name, rows := range map[string]storeRows{"two keys": two("active", "debt", "fold"), "the layout": two("active", "layout", "layout"), "a proposed rule": two("proposed", "debt", "debt")} {
		if err := loadRows(t, coreapi.OneRuleAKey(), rows); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, status := range []string{"active", "trial"} {
		err := loadRows(t, coreapi.OneRuleAKey(), two(status, "debt", "debt"))
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "go.errors.1") || !strings.Contains(err.Error(), "go.errors.2") {
			t.Errorf("two rules, the second %s, on one key: %v", status, err)
		}
	}
}

// TestValidateSaysTwoRulesOnOneKeyAtEachRule: validate says the refusal of two
// rules on one key at the line of each. Risk: an author is told of one of the
// two, or of neither one's place.
func TestValidateSaysTwoRulesOnOneKeyAtEachRule(t *testing.T) {
	t.Parallel()
	_, dir, run, commit := tablesProject(t)
	rows := []string{ruleOfStatus("base.general.2", "active"), ruleOfStatus("base.general.3", "active")}
	writeIn(t, dir, "tools.jsonl", `{"tool_id":"gragas","description":"The checker.","hand_written_presets":false}`+"\n")
	writeIn(t, dir, "rules.jsonl", readIn(t, dir, "rules.jsonl")+strings.Join(rows, "\n")+"\n")
	writeIn(t, dir, "bindings.jsonl", onKey("base.general.2", "debt")+"\n"+onKey("base.general.3", "debt")+"\n")
	commit()
	code, said := run("validate")
	if code != 1 || !strings.Contains(said, "are not checked by one key") || !strings.Contains(said, ruleRows+":2") || !strings.Contains(said, ruleRows+":3") {
		t.Errorf("validate over two rules on one key: exit %d\n%s", code, said)
	}
}

// ruleOfStatus is a row of rules for id, of the status.
func ruleOfStatus(id, status string) string {
	return strings.Replace(strings.Replace(heldRule, "go.errors.1", id, 1), "active", status, 1)
}

// onKey is a row of bindings: the rule id is checked by the key of gragas.
func onKey(id, key string) string {
	return `{"rule_id":"` + id + `","n":1,"tool_id":"gragas","target":"source","entry":"` + key + `","severity":"error","rung":0,"run_point":"push"}`
}
