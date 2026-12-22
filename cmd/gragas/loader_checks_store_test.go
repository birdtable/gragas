package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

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
