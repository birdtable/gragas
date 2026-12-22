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
	second := strings.Replace(heldRule, "go.errors.1", "go.errors.2", 1)
	related := `{"rule_id":"go.errors.1","related_rule_id":"go.errors.2","relation":"relates"}`
	replaced := strings.Replace(heldRule, `}`, `,"replaced_by_rule_id":"go.errors.2"}`, 1)
	return []brokenRows{
		{
			check:  "a rule relates only to rules that exist",
			held:   storeRows{"rules": {heldRule, second}, "rule_relations": {related}},
			broken: storeRows{"rules": {heldRule}, "rule_relations": {related}},
		},
		{
			check:  "a rule is replaced only by a rule that exists",
			held:   storeRows{"rules": {replaced, second}},
			broken: storeRows{"rules": {replaced}},
		},
		{
			check:  "a rule cites only sources that exist",
			held:   storeRows{"sources": {heldSource}, "rule_sources": {heldCite}},
			broken: storeRows{"rule_sources": {heldCite}},
		},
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

// loadRows loads rows into the store with one check over them.
func loadRows(t *testing.T, c port.TableCheck, rows storeRows) error {
	t.Helper()
	names := contract.TableFiles()
	var files []model.StoreFile
	for table, lines := range rows {
		files = append(files, model.StoreFile{Name: names[table], Data: []byte(strings.Join(lines, "\n") + "\n")})
	}
	rb, err := store.New(names).Load(t.Context(), contract.Tables(), []port.TableCheck{c}, nil, files)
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
	cases := slices.Concat(bindingCases(), referenceCases())
	checks := contract.LoaderChecks()
	if len(cases) != len(checks) {
		t.Errorf("%d checks have %d cases", len(checks), len(cases))
	}
	for _, c := range checks {
		i := slices.IndexFunc(cases, func(b brokenRows) bool { return b.check == c.Name })
		if i < 0 {
			t.Errorf("the check %q has no broken row", c.Name)
			continue
		}
		t.Run(c.Name, func(t *testing.T) {
			t.Parallel()
			if err := loadRows(t, c, cases[i].held); err != nil {
				t.Fatalf("the sound rows: %v", err)
			}
			err := loadRows(t, c, cases[i].broken)
			if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), c.Name) {
				t.Fatalf("the broken rows: %v, want a refusal naming the check", err)
			}
		})
	}
}
