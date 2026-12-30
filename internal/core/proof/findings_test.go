package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// paired is book() with the rung-3 binding's pair path declared, so a binding
// with a pass is clean.
func paired() model.Book {
	b := book()
	b.Rules[0].Bindings[0].PairPath = "src/x.go"
	return b
}

// kinds is the kinds of found, in order.
func kinds(found []model.GateFinding) []model.GateKind {
	out := make([]model.GateKind, 0, len(found))
	for _, f := range found {
		out = append(out, f.Kind)
	}
	return out
}

// reachedAt is c with the reached level l.
func reachedAt(c model.Cell, l model.ProofLevel) model.Cell {
	c.Reached = l
	return c
}

// TestClassifyNamesEachKindAndPassesAClean: each kind has its plant and the
// clean control beside it (gates.plants.1). A pass on a paired binding is no
// finding; a fail, a not run, a missing pair and a rung that is not the
// binding's are each named once, by kind; a rung-6 binding asks for no pair.
func TestClassifyNamesEachKindAndPassesAClean(t *testing.T) {
	t.Parallel()
	b := paired()
	noPair := cellFor(b, 0, "1", model.TruthNotRun)
	noPair.Reason = model.ReasonNoPair
	otherRung := cellFor(b, 0, "1", model.TruthPass)
	otherRung.Rung = 2
	for name, tc := range map[string]struct {
		cells []model.Cell
		want  []model.GateKind
	}{
		"clean: a pass":              {[]model.Cell{cellFor(b, 0, "1", model.TruthPass), cellFor(b, 1, "1", model.TruthReviewed)}, nil},
		"clean: no cell and no set":  {nil, nil},
		"a fail":                     {[]model.Cell{cellFor(b, 0, "1", model.TruthPass), cellFor(b, 0, "2", model.TruthFail)}, []model.GateKind{model.GateProofFailing}},
		"a not run":                  {[]model.Cell{cellFor(b, 0, "1", model.TruthNotRun)}, []model.GateKind{model.GateProofNotRun}},
		"a cell not run for no pair": {[]model.Cell{noPair}, []model.GateKind{model.GateProofNoPair}},
		"a cell of another rung":     {[]model.Cell{otherRung}, []model.GateKind{model.GateProofNotRun}},
		"kinds in order": {[]model.Cell{noPair, cellFor(b, 0, "2", model.TruthNotRun), cellFor(b, 0, "3", model.TruthFail)},
			[]model.GateKind{model.GateProofFailing, model.GateProofNotRun, model.GateProofNoPair}},
	} {
		if got := kinds(proof.Classify(nil, b, tc.cells)); !slices.Equal(got, tc.want) {
			t.Errorf("%s: Classify kinds = %q, want %q", name, got, tc.want)
		}
	}
}

// TestClassifyNamesABindingWithNoPairFromTheBook: a binding below rung 6 that
// names no pair or no pair path has none, whatever its cells, and is named
// once; a review has no pair to name.
func TestClassifyNamesABindingWithNoPairFromTheBook(t *testing.T) {
	t.Parallel()
	for name, mend := range map[string]func(*model.Binding){
		"no pair path": func(b *model.Binding) { b.PairPath = "" },
		"no pair":      func(b *model.Binding) { b.Pair = 0 },
	} {
		b := paired()
		mend(&b.Rules[0].Bindings[0])
		b.Rules[0].Bindings[1].Pair = 0
		got := proof.Classify(nil, b, []model.Cell{cellFor(b, 0, "1", model.TruthPass)})
		if !slices.Equal(kinds(got), []model.GateKind{model.GateProofNoPair}) {
			t.Errorf("%s: Classify kinds = %q, want one no pair", name, kinds(got))
		}
	}
}

// TestClassifyLeavesAnUnprovenBookSilent: a book with no tested set and no
// cell has no proof findings, no pair included; once the book has a grid or a
// tested set, the binding with no pair is named, cell or none of its own.
func TestClassifyLeavesAnUnprovenBookSilent(t *testing.T) {
	t.Parallel()
	b := book()
	b.Rules[0].Bindings[0].Pair = 0
	if got := proof.Classify(nil, b, nil); len(got) > 0 {
		t.Errorf("no pair, no cell, no set: Classify = %+v, want none", got)
	}
	noPairOnly := []model.GateKind{model.GateProofNoPair}
	if got := kinds(proof.Classify(nil, b, []model.Cell{cellFor(b, 0, "1", model.TruthPass)})); !slices.Equal(got, noPairOnly) {
		t.Errorf("no pair, a cell: Classify kinds = %q, want one no pair", got)
	}
	if got := proof.Classify(nil, b, []model.Cell{cellFor(b, 1, "1", model.TruthReviewed)}); len(got) > 0 {
		t.Errorf("no pair, a grid with no cell of the tool: Classify = %+v, want none", got)
	}
	b.Identity.Tested = &model.Tested{Tools: []model.Version{{Name: "lint", Version: "1"}}}
	got := kinds(proof.Classify(nil, b, nil))
	if !slices.Contains(got, model.GateProofNoPair) {
		t.Errorf("no pair, a tested set: Classify kinds = %q, want a no pair among them", got)
	}
}

// TestClassifyAsksForAPairOnlyOfAProvenTool: two bindings of one tool name no
// pair. A grid of another tool's cells leaves both silent, and the first cell
// of their own tool makes both findings, the one with no cell included.
// Risk: a book is red for a tool nobody has proven yet.
func TestClassifyAsksForAPairOnlyOfAProvenTool(t *testing.T) {
	t.Parallel()
	b := book()
	b.Rules[0].Bindings[0].Pair = 0
	second := b.Rules[0]
	second.ID += "9"
	second.Bindings = []model.Binding{b.Rules[0].Bindings[0]}
	b.Rules = append(b.Rules, second)
	if got := proof.Classify(nil, b, []model.Cell{cellFor(b, 1, "1", model.TruthReviewed)}); len(got) > 0 {
		t.Errorf("another tool's cells: Classify = %+v, want none", got)
	}
	want := []model.GateKind{model.GateProofNoPair, model.GateProofNoPair}
	if got := kinds(proof.Classify(nil, b, []model.Cell{cellFor(b, 0, "1", model.TruthPass)})); !slices.Equal(got, want) {
		t.Errorf("the tool's first cell: Classify kinds = %q, want a no pair for each of its bindings", got)
	}
}

// TestClassifyAsksNothingOfASetThatNamesNoTool: min_engine says which gragas
// reads the release and nothing about tools, so a tested set of it alone is as
// no tested set.
// Risk: a book is red for proof that nothing asked it for.
func TestClassifyAsksNothingOfASetThatNamesNoTool(t *testing.T) {
	t.Parallel()
	b := book()
	b.Rules[0].Bindings[0].Pair = 0
	b.Identity.Tested = &model.Tested{MinEngine: "0.2.0"}
	if got := proof.Classify(nil, b, nil); len(got) > 0 {
		t.Errorf("no cell and no tool named: Classify = %+v, want none", got)
	}
	b = paired()
	b.Identity.Tested = &model.Tested{MinEngine: "0.2.0"}
	if got := proof.Classify(nil, b, []model.Cell{cellFor(b, 0, "1", model.TruthPass)}); len(got) > 0 {
		t.Errorf("a passing cell and no tool named: Classify = %+v, want none", got)
	}
}

// TestClassifyHoldsTheTestedSet: a version of the set with no cell, and a set
// that leaves the binding's tool out, are not runs, each named; a set the
// cells cover is clean.
func TestClassifyHoldsTheTestedSet(t *testing.T) {
	t.Parallel()
	pass := func(b model.Book) []model.Cell { return []model.Cell{cellFor(b, 0, "1", model.TruthPass)} }
	for name, tc := range map[string]struct {
		tested []model.Version
		want   []model.GateKind
		says   string
	}{
		"covered":           {[]model.Version{{Name: "lint", Version: "1"}}, nil, ""},
		"a version short":   {[]model.Version{{Name: "lint", Version: "1"}, {Name: "lint", Version: "2"}}, []model.GateKind{model.GateProofNotRun}, "no cell under lint 2"},
		"the tool left out": {[]model.Version{{Name: "other", Version: "9"}}, []model.GateKind{model.GateProofNotRun}, "names no version of lint"},
	} {
		b := paired()
		b.Identity.Tested = &model.Tested{Tools: tc.tested}
		got := proof.Classify(nil, b, pass(b))
		if !slices.Equal(kinds(got), tc.want) || len(got) > 0 && !strings.Contains(got[0].Msg, tc.says) {
			t.Errorf("%s: Classify = %+v, want %q saying %q", name, got, tc.want, tc.says)
		}
	}
}

// TestClassifyHoldsCheckerCodeToTheGovernance: a cell that ran, of a binding
// that names checker code, below the checker_proof the governance requires is
// named; an empty reached level is below any requirement (fail closed). A cell
// at or above it, a binding of the tool's own entry, no requirement, and a
// cell that did not run are not.
func TestClassifyHoldsCheckerCodeToTheGovernance(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		checker string
		need    model.ProofLevel
		cell    func(model.Book) model.Cell
		want    []model.GateKind
	}{
		"isolated under sandboxed": {"mine", model.ProofSandboxed, func(b model.Book) model.Cell {
			return reachedAt(cellFor(b, 0, "1", model.TruthPass), model.ProofIsolated)
		}, []model.GateKind{model.GateProofBelow}},
		"no level under isolated": {"mine", model.ProofIsolated, func(b model.Book) model.Cell {
			return cellFor(b, 0, "1", model.TruthPass)
		}, []model.GateKind{model.GateProofBelow}},
		"a fail below it": {"mine", model.ProofSandboxed, func(b model.Book) model.Cell {
			return reachedAt(cellFor(b, 0, "1", model.TruthFail), model.ProofIsolated)
		}, []model.GateKind{model.GateProofFailing, model.GateProofBelow}},
		"clean: sandboxed under sandboxed": {"mine", model.ProofSandboxed, func(b model.Book) model.Cell {
			return reachedAt(cellFor(b, 0, "1", model.TruthPass), model.ProofSandboxed)
		}, nil},
		"clean: sandboxed under isolated": {"mine", model.ProofIsolated, func(b model.Book) model.Cell {
			return reachedAt(cellFor(b, 0, "1", model.TruthPass), model.ProofSandboxed)
		}, nil},
		"clean: the tool's own entry": {"", model.ProofSandboxed, func(b model.Book) model.Cell {
			return cellFor(b, 0, "1", model.TruthPass)
		}, nil},
		"clean: no requirement": {"mine", "", func(b model.Book) model.Cell {
			return cellFor(b, 0, "1", model.TruthPass)
		}, nil},
		"a not run is not judged for its level": {"mine", model.ProofSandboxed, func(b model.Book) model.Cell {
			return cellFor(b, 0, "1", model.TruthNotRun)
		}, []model.GateKind{model.GateProofNotRun}},
	} {
		b := paired()
		b.Rules[0].Bindings[0].Checker = tc.checker
		b.Identity.Governance.CheckerProof = tc.need
		got := proof.Classify(nil, b, []model.Cell{tc.cell(b)})
		if !slices.Equal(kinds(got), tc.want) {
			t.Errorf("%s: Classify kinds = %q, want %q", name, kinds(got), tc.want)
		}
	}
}

// TestMeetsFailsClosed: an empty or unknown level reached meets no
// requirement, and an unknown requirement is met by none.
func TestMeetsFailsClosed(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		got, need model.ProofLevel
		want      bool
	}{
		{got: "", need: "", want: true},
		{got: model.ProofIsolated, need: "", want: true},
		{got: model.ProofIsolated, need: model.ProofIsolated, want: true},
		{got: model.ProofSandboxed, need: model.ProofIsolated, want: true},
		{got: model.ProofIsolated, need: model.ProofSandboxed, want: false},
		{got: "", need: model.ProofIsolated, want: false},
		{got: "jailed", need: model.ProofIsolated, want: false},
		{got: model.ProofSandboxed, need: "jailed", want: false},
	} {
		if got := proof.Meets(tc.got, tc.need); got != tc.want {
			t.Errorf("Meets(%q, %q) = %v, want %v", tc.got, tc.need, got, tc.want)
		}
	}
}

// TestClassifySaysAHostileCellShort: a finding names the rule, the binding,
// the version and the reason, and a long value from the grid is clipped, so a
// hostile grid cannot make a listing long; each finding is of the rule.
func TestClassifySaysAHostileCellShort(t *testing.T) {
	t.Parallel()
	b := paired()
	c := cellFor(b, 0, strings.Repeat("9", 5000), model.TruthNotRun)
	got := proof.Classify(nil, b, []model.Cell{c})
	if len(got) != 1 || len(got[0].Msg) > 300 || got[0].Entity != "rule:a.b.1" ||
		!strings.Contains(got[0].Msg, "a.b.1") || !strings.Contains(got[0].Msg, string(model.ReasonToolMissing)) || got[0].Fix == "" {
		t.Errorf("Classify = %+v, want one short finding of rule:a.b.1 with its reason and a fix", got)
	}
}

// TestEveryProofKindHasItsOwnCheck: SARIF names each kind by an id of its own.
func TestEveryProofKindHasItsOwnCheck(t *testing.T) {
	t.Parallel()
	seen := map[string]bool{}
	for _, k := range model.ProofKinds() {
		id := model.ProofCheck(k)
		if id == "" || seen[id] {
			t.Errorf("ProofCheck(%q) = %q, want an id no other kind has", k, id)
		}
		seen[id] = true
	}
	if model.ProofCheck(model.GateTrial) != "" {
		t.Errorf("ProofCheck of a gate kind = %q, want none", model.ProofCheck(model.GateTrial))
	}
}

// TestClassifyCallsAFailOfAnUnheldRuleNotRun: a failed cell of a proposed or a
// retired rule is one not run, each with its own fix, as no tool config holds
// the rule. Where an active or a trial rule binds the same tool and key the
// config does hold it, and the fail stands. An active rule's fail stands.
//
// Risk: a rule nobody switched on reads as a broken proof, or a held rule's
// failure is hidden. Planted: the status not read, and read with no look at the
// other rules.
func TestClassifyCallsAFailOfAnUnheldRuleNotRun(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status model.Status
		beside model.Status
		bare   bool // the tool's plugin writes no preset
		want   model.GateKind
		says   string
		fix    string
	}{
		"active":                    {status: model.Active, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
		"trial":                     {status: model.Trial, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
		"proposed":                  {status: model.Proposed, want: model.GateProofNotRun, says: "not proven: the rule is proposed, so no tool config holds it", fix: "make the rule trial or active, then gragas prove --apply"},
		"retired":                   {status: model.Retired, want: model.GateProofNotRun, says: "not proven: the rule is retired, so no tool config holds it", fix: "take the binding out of the rule"},
		"proposed beside an active": {status: model.Proposed, beside: model.Active, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
		"retired beside a trial":    {status: model.Retired, beside: model.Trial, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
		"proposed beside retired":   {status: model.Proposed, beside: model.Retired, want: model.GateProofNotRun, says: "the rule is proposed", fix: "make the rule trial"},
		"proposed, no preset":       {status: model.Proposed, bare: true, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
		"retired, no preset":        {status: model.Retired, bare: true, want: model.GateProofFailing, says: "it failed under", fix: "mend the binding"},
	} {
		b := paired()
		b.Rules = b.Rules[:1]
		b.Rules[0].Bindings = b.Rules[0].Bindings[:1]
		b.Rules[0].Status = tc.status
		cells := []model.Cell{cellFor(b, 0, "1", model.TruthFail)}
		if tc.beside != "" {
			other := b.Rules[0]
			other.ID, other.Status = other.ID+"-beside", tc.beside
			b.Rules = append(b.Rules, other)
		}
		var got []model.GateFinding
		noPreset := map[string]bool{b.Rules[0].Bindings[0].Tool: tc.bare}
		for _, f := range proof.ClassifyAged(nil, b, cells, nil, nil, noPreset) {
			if f.Entity == "rule:"+string(b.Rules[0].ID) {
				got = append(got, f)
			}
		}
		if len(got) != 1 || got[0].Kind != tc.want || !strings.Contains(got[0].Msg, tc.says) || !strings.HasPrefix(got[0].Fix, tc.fix) {
			t.Errorf("%s: %+v, want one %q saying %q with the fix %q", name, got, tc.want, tc.says, tc.fix)
		}
	}
}
