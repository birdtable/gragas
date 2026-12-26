package explain

import (
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheLeadIsATableWithTheEntryColumn: a tool, a
// target and a key share the entry cell, as the first column of the table.
// Term escapes every field alike, so the column carries no flag.
func TestTheLeadIsATableWithTheEntryColumn(t *testing.T) {
	t.Parallel()
	e := model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.1", Bindings: []model.ExplainedBinding{{Tool: "fake-tool", Key: "errcheck"}}}}}
	for _, b := range lead(e) {
		if tbl, ok := b.(model.Table); ok {
			if tbl.Columns[0].Title != "entry" {
				t.Errorf("first column %+v is not the entry column", tbl.Columns[0])
			}
			return
		}
	}
	t.Fatal("no table")
}

// TestTheLeadSaysWhyADemotedRuleIsProposed: a reason in Demoted is one note
// below the rule's heading; a rule never demoted has no such note.
func TestTheLeadSaysWhyADemotedRuleIsProposed(t *testing.T) {
	t.Parallel()
	notes := func(r model.ExplainedRule) []string {
		var out []string
		for _, b := range lead(model.Explained{Rules: []model.ExplainedRule{r}}) {
			if n, ok := b.(model.Note); ok {
				out = append(out, n.Text)
			}
		}
		return out
	}
	if got := notes(model.ExplainedRule{Rule: "go.errors.2", Status: model.Proposed, Demoted: "its only source is private"}); len(got) == 0 || got[0] != "demoted to proposed: its only source is private" {
		t.Errorf("notes = %q, want the reason first", got)
	}
	if got := notes(model.ExplainedRule{Rule: "go.errors.2", Status: model.Proposed}); len(got) != 1 || got[0] != "bound to no tool entry" {
		t.Errorf("notes of a rule never demoted = %q", got)
	}
}

// TestTheLeadShowsTheCellsBehindTheProof: a binding the grid holds cells of
// gets a second table, one row a cell, with the reason of a not run, and one
// row for each tested version it has no cell for, which reads not run. A rule
// whose bindings the grid holds nothing of has only the bindings' table.
func TestTheLeadShowsTheCellsBehindTheProof(t *testing.T) {
	t.Parallel()
	tables := func(bs ...model.ExplainedBinding) []model.Table {
		var out []model.Table
		for _, b := range lead(model.Explained{Rules: []model.ExplainedRule{{Rule: "go.errors.1", Bindings: bs}}}) {
			if tbl, ok := b.(model.Table); ok {
				out = append(out, tbl)
			}
		}
		return out
	}
	if got := tables(model.ExplainedBinding{Tool: "lint-a", Key: "wrap", Proof: model.TruthNotRun}); len(got) != 1 {
		t.Errorf("a binding with no cells: %d tables, want the bindings' one", len(got))
	}
	held := model.ExplainedBinding{Tool: "lint-a", Target: model.TargetSource, Key: "wrap", Proof: model.TruthNotRun,
		Cells: []model.ExplainedCell{
			{ToolVersion: "1.4.0", Result: model.TruthPass, Rung: 3, Level: model.RunPair},
			{ToolVersion: "1.5.0", Result: model.TruthNotRun, Rung: 3, Level: model.RunPair, Reason: model.ReasonToolMissing},
		},
		Untested: []string{"2.0.0"}}
	got := tables(held)
	if len(got) != 2 {
		t.Fatalf("%d tables, want the bindings' and the cells'", len(got))
	}
	want := [][]string{
		{"lint-a source: wrap", "1.4.0", "pass", "pair", "3", "-"},
		{"lint-a source: wrap", "1.5.0", "not run", "pair", "3", "tool missing"},
		{"lint-a source: wrap", "2.0.0", "not run", "-", "-", "not in the grid"},
	}
	if len(got[1].Rows) != len(want) {
		t.Fatalf("rows %q, want %q", got[1].Rows, want)
	}
	for i, row := range got[1].Rows {
		if strings.Join(row, "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d = %q, want %q", i, row, want[i])
		}
	}
	outside := model.ExplainedBinding{Tool: "lint-a", Target: model.TargetSource, Key: "wrap", Proof: model.TruthNotRun,
		Cells:         []model.ExplainedCell{{ToolVersion: "1.4.0", Result: model.TruthPass, Rung: 3, Level: model.RunPair}},
		OutsideTested: true}
	got = tables(outside)
	if len(got) != 2 || len(got[1].Rows) != 2 ||
		strings.Join(got[1].Rows[1], "|") != "lint-a source: wrap|-|not run|-|-|tool not in the tested set" {
		t.Errorf("a tool outside the tested set: %v, want its pass and a not-run row with the reason", got)
	}
}

// TestTheCellsSayWhatGragasComputes: a binding gragas computes has one row that is not run, with the reason, and a
// binding with nothing behind its proof has none. Risk: a rule reads as one whose proof was forgotten.
func TestTheCellsSayWhatGragasComputes(t *testing.T) {
	t.Parallel()
	got, some := cells([]model.ExplainedBinding{
		{Tool: "lint-a", Target: model.TargetSource, Key: "wrap", Proof: model.TruthNotRun},
		{Tool: "gragas", Target: model.TargetSource, Key: "count", Proof: model.TruthNotRun, Computed: true},
	})
	if !some || len(got.Rows) != 1 || strings.Join(got.Rows[0], "|") != "gragas source: count|-|not run|-|-|computed by gragas, no pair is run" {
		t.Errorf("rows %q, want the one of what gragas computes", got.Rows)
	}
}

// TestAPathsJSONAndScreenSayTheSameRules: each rule of the document under
// --json has one row on the screen, with the same status and holders.
// Risk: a rule or a holder that one of the two drops.
func TestAPathsJSONAndScreenSayTheSameRules(t *testing.T) {
	t.Parallel()
	e := model.ProjectExplained{Asked: "a/x.go", Subject: model.SubjectPath, Release: "1.0.0", Rules: []model.PathRule{
		{Rule: "a.1", Statement: "Held.", Status: "active", HeldBy: []model.HeldBy{{Tool: "lint", Keys: []string{"k1", "k2"}}}},
		{Rule: "a.2", Statement: "Not held.", Status: "proposed", HeldBy: []model.HeldBy{}},
	}}
	doc := coreapi.ProjectExplainDocument(e)
	var tbl model.Table
	for _, b := range projectLead(e) {
		if x, ok := b.(model.Table); ok {
			tbl = x
		}
	}
	if len(tbl.Rows) != len(doc.Rules) {
		t.Fatalf("screen has %d rows, JSON %d rules", len(tbl.Rows), len(doc.Rules))
	}
	for i, r := range doc.Rules {
		row := tbl.Rows[i]
		if row[0] != string(r.Rule) || row[1] != r.Status || row[2] != heldBy(r.HeldBy) {
			t.Errorf("row %v does not say rule %+v", row, r)
		}
	}
	if tbl.Rows[0][2] != "tool lint k1, k2" || tbl.Rows[1][2] != "no tool" {
		t.Errorf("held by cells = %q, %q", tbl.Rows[0][2], tbl.Rows[1][2])
	}
}

// TestTheLeadOfARuleNoToolEnforcesSaysItWhole: the screen of a rule with no
// tool holds its statement, its reasoning, the word that no tool enforces it and
// both files of its pair, a line of code to an item with no control character,
// and names the installed build they were read from; a rule with no pair says why.
// Risk: "0 entries" alone, which reads as nothing to follow.
func TestTheLeadOfARuleNoToolEnforcesSaysItWhole(t *testing.T) {
	t.Parallel()
	says := model.RuleText{Rule: "go.errors.3", Statement: "Check the error first.", Status: "active", HeldBy: []model.HeldBy{},
		Reasoning: &model.Reasoning{Definition: "A lost error is found late.", Pros: []string{"The cause is kept."}, Cons: []string{"A line more."}, Decision: "d1"},
		Pair:      &model.RulePair{Number: 1, Installed: "node_modules/@example/rulebook", Good: model.PairText{File: "g.go", Text: "if err != nil {\r\n\treturn err\n}\n"}, Bad: model.PairText{File: "b.go", Text: "_ = err\n"}}}
	e := model.ProjectExplained{Asked: "go.errors.3", Subject: model.SubjectRule, Release: "1.0.0", Says: &says}
	screen := func(e model.ProjectExplained) string {
		var out []string
		for _, b := range projectLead(e) {
			switch b := b.(type) {
			case model.Heading:
				out = append(out, b.Text)
			case model.Note:
				out = append(out, b.Text)
			case model.List:
				out = append(out, b.Items...)
			}
		}
		return strings.Join(out, "|")
	}
	want := "go.errors.3 (active)|Check the error first.|reasoning|A lost error is found late.|for: The cause is kept.|against: A line more.|decision: d1|" +
		"no tool enforces this rule: it is read and followed|good, g.go of the installed build node_modules/@example/rulebook|if err != nil {|    return err|}|" +
		"bad, b.go of the installed build node_modules/@example/rulebook|_ = err|against release 1.0.0, which the lock names"
	if got := screen(e); got != want {
		t.Errorf("screen = %q\nwant     %q", got, want)
	}
	if got := projectSaid(e); got != "go.errors.3: no tool enforces it, against release 1.0.0" {
		t.Errorf("said = %q", got)
	}
	says.Pair, says.NoPair = nil, "the release holds no example pair for the rule"
	if got := screen(e); !strings.Contains(got, "no example: the release holds no example pair for the rule") {
		t.Errorf("screen = %q, want why there is no example", got)
	}
}

// TestAHeldByCellNamesAFewKeysAndCountsTheRest: a rule held by many keys of a
// tool takes a short cell, so the other rows are not padded out to it.
// Risk: a table of megabytes of spaces.
func TestAHeldByCellNamesAFewKeysAndCountsTheRest(t *testing.T) {
	t.Parallel()
	got := heldBy([]model.HeldBy{{Tool: "lint", Keys: []string{"a", "b", "c", "d", "e", "f", "g"}}, {Tool: "vet", Keys: []string{"a", "b", "c", "d", "e"}}})
	if want := "tool lint a, b, c, d, e and 2 more; tool vet a, b, c, d, e"; got != want {
		t.Errorf("held by %q, want %q", got, want)
	}
}

// TestAPathsUndecidedRulesAreSaid: a path under a package that names no kind
// lists the rules not decided there, and does not read as covered by no part.
// Planted failure: they are left out, or the path is said to have no part.
func TestAPathsUndecidedRulesAreSaid(t *testing.T) {
	t.Parallel()
	e := model.ProjectExplained{Asked: "svc", Subject: model.SubjectPath, Release: "1.0.0", Undecided: []model.RuleID{"go.errors.4", "go.errors.5"}}
	var notes []string
	for _, b := range projectLead(e) {
		if n, ok := b.(model.Note); ok {
			notes = append(notes, n.Text)
		}
	}
	const want = "no kind is named for svc, so these rules are undecided: go.errors.4, go.errors.5"
	if !slices.Contains(notes, want) {
		t.Errorf("notes = %q, want one %q", notes, want)
	}
	if slices.ContainsFunc(notes, func(n string) bool { return strings.HasPrefix(n, "no part of") }) {
		t.Errorf("notes = %q: the path reads as covered by no part", notes)
	}
	if got := projectSaid(e); got != "svc: 0 rules apply, against release 1.0.0" {
		t.Errorf("said = %q", got)
	}
}
