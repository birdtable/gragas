package lifecycle_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
)

// twiceBase is a merge base whose last entry made go.errors.2, proposed: each
// side of the merge then appends number 3 after it.
func twiceBase(t *testing.T) ([]entry, []model.Digest) {
	t.Helper()
	es := []entry{
		{kind: "init", entity: "rulebook:mine"},
		{kind: "new", entity: "rule:go.errors.2", status: model.Proposed},
	}
	_, ds := historyOf(t, es...)
	return es, ds
}

// twiceGate is the gate of twiceBase merged with sides, each entry of which
// names what it does and the entry before it.
func twiceGate(t *testing.T, sides ...entry) lifecycle.GateIn {
	t.Helper()
	es, _ := twiceBase(t)
	base, _ := historyOf(t, es...)
	now, _ := historyOf(t, append(es, sides...)...)
	return lifecycle.GateIn{Book: gateBook(), History: now, HistoryFile: "history.jsonl", Base: gateBook(), BaseHistory: base}
}

func twiceFindings(fs []model.GateFinding) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range fs {
		if f.Kind == model.GateTwice {
			out = append(out, f)
		}
	}
	return out
}

// TestOneChangeMadeOnTwoBranchesIsListed (A38, M2-17): one rule
// promoted on each side of a merge, the two lines kept, is one finding that
// names the rule, both entries by number and line, and the change; the
// shared number itself is not a finding.
// Planted failure: a gate that reads only the chain's links, as before,
// passes it.
func TestOneChangeMadeOnTwoBranchesIsListed(t *testing.T) {
	t.Parallel()
	_, ds := twiceBase(t)
	parent := string(ds[1])
	in := twiceGate(t,
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent})
	got := lifecycle.Gate(in)
	if len(got) != 1 || got[0].Kind != model.GateTwice {
		t.Fatalf("one promote on each side: %+v, want one %q", got, model.GateTwice)
	}
	f := got[0]
	for _, want := range []string{"rule:go.errors.2", "promote", "entry 3 (line 3)", "entry 3 (line 4)", "status proposed to active"} {
		if !strings.Contains(f.Msg, want) {
			t.Errorf("the finding does not say %q: %s", want, f.Msg)
		}
	}
	if f.Entity != "rule:go.errors.2" || f.File != "history.jsonl" || f.Line != 4 || f.Fix == "" {
		t.Errorf("the finding is not placed at the second entry with its fix: %+v", f)
	}
}

// TestOneMoveTwoCommandsMakeOnTwoBranchesIsListed (A38, M2-17): a rule the
// base demoted, promoted on one side and its demote undone on the other, is
// moved from proposed to active twice. The command is no part of the change,
// so that is one finding, and it names each entry's command.
// Planted failure: a key that holds the command, as this change first had
// it, finds nothing here.
func TestOneMoveTwoCommandsMakeOnTwoBranchesIsListed(t *testing.T) {
	t.Parallel()
	es := []entry{
		{kind: "init", entity: "rulebook:mine"},
		{kind: "new", entity: "rule:go.errors.2", status: model.Active},
		{kind: "demote", entity: "rule:go.errors.2", before: model.Active, status: model.Proposed},
	}
	base, ds := historyOf(t, es...)
	parent := string(ds[2])
	now, _ := historyOf(t, append(es,
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 4, previous: parent},
		entry{kind: "undo", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 4, previous: parent})...)
	got := twiceFindings(lifecycle.Gate(lifecycle.GateIn{Book: gateBook(), History: now, HistoryFile: "history.jsonl", Base: gateBook(), BaseHistory: base}))
	if len(got) != 1 {
		t.Fatalf("a promote on one side and an undo of the same move on the other: %+v, want one %q", got, model.GateTwice)
	}
	for _, want := range []string{"rule:go.errors.2", "the promote entry 4 (line 4)", "the undo entry 4 (line 5)", "status proposed to active"} {
		if !strings.Contains(got[0].Msg, want) {
			t.Errorf("the finding does not say %q: %s", want, got[0].Msg)
		}
	}
}

// TestAChangeOnlyOneSideMakesOrMakesInTurnIsNotListed: the controls of the
// finding above. Two rules promoted one on each side; one rule retired,
// restored and retired again on one branch, each entry on the chain of the
// one after; and one id made new on both sides, an id clash validate lists and
// rule renumber settles: none is a change made twice.
func TestAChangeOnlyOneSideMakesOrMakesInTurnIsNotListed(t *testing.T) {
	t.Parallel()
	_, ds := twiceBase(t)
	parent := string(ds[1])
	for name, sides := range map[string][]entry{
		"two rules, one on each side": {
			{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
			{kind: "promote", entity: "rule:go.errors.3", before: model.Proposed, status: model.Active, number: 3, previous: parent},
		},
		"retire, restore, retire on one branch": {
			{kind: "retire", entity: "rule:go.errors.2", before: model.Proposed, status: model.Retired},
			{kind: "restore", entity: "rule:go.errors.2", before: model.Retired, status: model.Proposed},
			{kind: "retire", entity: "rule:go.errors.2", before: model.Proposed, status: model.Retired},
		},
		"one id made new on both sides": {
			{kind: "new", entity: "rule:go.errors.3", status: model.Proposed, number: 3, previous: parent},
			{kind: "new", entity: "rule:go.errors.3", status: model.Proposed, number: 3, previous: parent},
		},
	} {
		if got := twiceFindings(lifecycle.Gate(twiceGate(t, sides...))); len(got) != 0 {
			t.Errorf("%s: %+v, want no %q", name, got, model.GateTwice)
		}
	}
}

// TestTheFindingNamesEachLifecycleFieldAChangeMoves: for every field of
// model.Lifecycle, one change of that field alone made on two branches is
// listed naming the field by its name in history.jsonl. A field added to
// model.Lifecycle and not to the finding's words fails here. literal is left
// out: the history reader does not read it from a line yet (lifecycleField),
// so the gate never sees a change of it; that gap is the reader's, not the
// finding's.
func TestTheFindingNamesEachLifecycleFieldAChangeMoves(t *testing.T) {
	t.Parallel()
	es, ds := twiceBase(t)
	base, _ := historyOf(t, es...)
	typ := reflect.TypeFor[model.Lifecycle]()
	for i := range typ.NumField() {
		field := typ.Field(i)
		tag, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if tag == "literal" {
			continue
		}
		after := model.Lifecycle{}
		reflect.ValueOf(&after).Elem().Field(i).SetString("x")
		var lines []string
		for second := range 2 {
			b, err := json.Marshal(model.HistoryEntry{Format: 3, Number: 3, Previous: ds[1], Kind: "edit", Entity: "rule:go.errors.2",
				Before: &model.Lifecycle{}, After: after, Who: "ada", When: fmt.Sprintf("2026-01-02T00:00:%02dZ", second), Plan: model.Digest(plan(10 + second))})
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, string(b))
		}
		in := lifecycle.GateIn{Book: gateBook(), History: append(slices.Clone(base), []byte(strings.Join(lines, "\n")+"\n")...),
			HistoryFile: "history.jsonl", Base: gateBook(), BaseHistory: base}
		got := twiceFindings(lifecycle.Gate(in))
		if len(got) != 1 || !strings.Contains(got[0].Msg, tag+" none to x") {
			t.Errorf("%s changed on two branches: %+v, want one finding naming %q", field.Name, got, tag+" none to x")
		}
	}
}

// TestABindOnEachSideOfAMergeIsNotListedTwice: a bind of go.errors.2 on one
// side and a rebind of it on the other move no lifecycle field, each entry's
// before the same as its after, so neither is a change made twice: the
// bindings are held key by key where the merge is guarded. A promote on each
// side is still one finding. Risk: entries grouped by entity and lifecycle
// alone, which holds every two binds of one rule on two branches as one
// change recorded twice.
func TestABindOnEachSideOfAMergeIsNotListedTwice(t *testing.T) {
	t.Parallel()
	_, ds := twiceBase(t)
	parent := string(ds[1])
	got := twiceFindings(lifecycle.Gate(twiceGate(t,
		entry{kind: "bind", entity: "rule:go.errors.2", before: model.Proposed, status: model.Proposed, number: 3, previous: parent},
		entry{kind: "rebind", entity: "rule:go.errors.2", before: model.Proposed, status: model.Proposed, number: 3, previous: parent})))
	if len(got) != 0 {
		t.Errorf("a bind on one side and a rebind on the other: %+v, want no %q", got, model.GateTwice)
	}
	got = twiceFindings(lifecycle.Gate(twiceGate(t,
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent},
		entry{kind: "bind", entity: "rule:go.errors.2", before: model.Active, status: model.Active, number: 4},
		entry{kind: "promote", entity: "rule:go.errors.2", before: model.Proposed, status: model.Active, number: 3, previous: parent})))
	if len(got) != 1 {
		t.Errorf("a promote on each side, one followed by a bind: %+v, want one %q", got, model.GateTwice)
	}
}
