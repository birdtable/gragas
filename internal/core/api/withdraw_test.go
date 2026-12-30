package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// withdrawWorld is ruleWorld's rulebook with the tag v1.0.0, and list at its
// root as withdrawn.json when list is not "".
func withdrawWorld(t *testing.T, list string) (*porttest.World, model.Root) {
	t.Helper()
	w, root := ruleWorld(t)
	w.SeedRepo(root, porttest.Repo{
		Who:  &model.Identity{Name: "Ada", Email: "ada@example.org"},
		Tags: map[string]porttest.Rev{"v1.0.0": {Commit: strings.Repeat("a", 40)}},
	})
	if list != "" {
		if err := w.Ports().Writer.Replace(root, "withdrawn.json", []byte(list)); err != nil {
			t.Fatal(err)
		}
	}
	return w, root
}

func withdrawReq(v string) model.WithdrawRelease {
	return model.WithdrawRelease{Release: v, Reason: "a rule that refuses good code"}
}

func withdraw(t *testing.T, w *porttest.World, a model.ChangeAsk, req model.WithdrawRelease) (*coreapi.Change, *model.Refusal) {
	t.Helper()
	c, ref, err := coreapi.Withdraw(t.Context(), w.Ports(), a, req)
	if err != nil {
		t.Fatalf("Withdraw = %v", err)
	}
	return c, ref
}

// TestWithdrawWritesTheListAndOneHistoryLineAndASecondRunHasNothingToDo: a
// dry run plans the entry and writes nothing; an apply that does not name the
// release is refused and writes nothing; one that does writes withdrawn.json,
// from none, and one history line; a second run is done with nothing to do.
// Planted failure: the spec's Name dropped, or the listed release planned
// again.
func TestWithdrawWritesTheListAndOneHistoryLineAndASecondRunHasNothingToDo(t *testing.T) {
	t.Parallel()
	w, root := withdrawWorld(t, "")
	a := changeAsk(root, "gragas withdraw")
	c, ref := withdraw(t, w, a, withdrawReq("1.0.0"))
	if ref != nil {
		t.Fatalf("Withdraw refused: %v", ref.Observed())
	}
	shown, ok := c.Preview(t.Context())
	if !ok || len(shown.Plan.Sections) != 3 || !strings.Contains(shown.Plan.Sections[0].Lines[0], "withdrawn on 2026-11-08") {
		t.Fatalf("preview ok=%v plan=%+v", ok, shown.Plan)
	}
	if out := c.Apply(t.Context(), ""); out.Word != model.Refused {
		t.Fatalf("an apply with no --confirm ended %q; want refused", out.Word)
	}
	if got := read(t, w, root, "withdrawn.json"); got != "" {
		t.Fatalf("a run that was not confirmed wrote %q", got)
	}
	c.Confirm("1.0.0")
	if out := c.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	list := read(t, w, root, "withdrawn.json")
	if !strings.HasPrefix(list, "{\n  \"format\": 1,\n") || !strings.Contains(list, `"release": "1.0.0"`) || !strings.Contains(list, "a rule that refuses good code") || !strings.Contains(list, "2026-11-08") {
		t.Errorf("withdrawn.json:\n%s", list)
	}
	hist := read(t, w, root, "book/history.jsonl")
	if strings.Count(hist, "\n") != 1 || !strings.Contains(hist, `"kind":"withdraw"`) || !strings.Contains(hist, `"entity":"release:1.0.0"`) {
		t.Errorf("history:\n%s", hist)
	}
	again, ref := withdraw(t, w, runTwo(a), withdrawReq("1.0.0"))
	if ref != nil {
		t.Fatalf("a second withdraw refused: %v", ref.Observed())
	}
	again.Confirm("1.0.0")
	if out := again.Apply(t.Context(), ""); out.Word != model.Done || !out.Nothing {
		t.Errorf("a second withdraw ended %q nothing=%v (%v); want done, nothing to do", out.Word, out.Nothing, out.Cause)
	}
	if read(t, w, root, "withdrawn.json") != list || read(t, w, root, "book/history.jsonl") != hist {
		t.Error("the second run wrote")
	}
}

// TestWithdrawRefusesWhatTheListCannotTake: a release this rulebook has no
// tag for is refused, naming the tags to list; a reason the list cannot hold
// is usage; a list that does not parse is refused, to be fixed by hand.
// Planted failure: the tag check, Reason, or the parse taken out of
// readWithdrawal.
func TestWithdrawRefusesWhatTheListCannotTake(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, list string
		req        model.WithdrawRelease
		word       model.Word
		hint       string
	}{
		{"not a release", "", withdrawReq("2.0.0"), model.Refused, "git tag --list 'v*'"},
		{"no reason", "", model.WithdrawRelease{Release: "1.0.0", Reason: " "}, model.Usage, `gragas withdraw 1.0.0 --reason "<one sentence>"`},
		{"broken list", `{"format":1,"withdrawn":{}}`, withdrawReq("1.0.0"), model.Refused, "fix withdrawn.json by hand, then withdraw again"},
	} {
		w, root := withdrawWorld(t, c.list)
		_, ref := withdraw(t, w, changeAsk(root, "gragas withdraw"), c.req)
		if ref == nil || ref.Word() != c.word || ref.Hint() != c.hint {
			t.Errorf("%s: Withdraw refusal = %+v; want %q with the hint %q", c.name, ref, c.word, c.hint)
		}
		if got := read(t, w, root, "withdrawn.json"); got != c.list {
			t.Errorf("%s: withdrawn.json = %q; want it left", c.name, got)
		}
	}
}

// TestWithdrawRefusesAListAtTheOldName: a rulebook that holds withdrawn.yaml
// and no withdrawn.json is refused by that name, with the file to write, and
// nothing is written; with both there, withdrawn.json is the list and the old
// file is left as it is.
// Risk: a first withdrawn.json of one entry drops every release withdrawn.yaml
// withdraws.
// Planted failure: holdsOldList not asked in readWithdrawal.
func TestWithdrawRefusesAListAtTheOldName(t *testing.T) {
	t.Parallel()
	const old = "format: 1\nwithdrawn: []\n"
	w, root := withdrawWorld(t, "")
	if err := w.Ports().Writer.Replace(root, "withdrawn.yaml", []byte(old)); err != nil {
		t.Fatal(err)
	}
	a := changeAsk(root, "gragas withdraw")
	_, ref := withdraw(t, w, a, withdrawReq("1.0.0"))
	if ref == nil || ref.Word() != model.Refused || !strings.HasPrefix(ref.Observed(), "withdrawn.yaml is not read") ||
		!strings.HasPrefix(ref.Hint(), "write the list as withdrawn.json") || !strings.HasSuffix(ref.Hint(), "and delete withdrawn.yaml, then withdraw again") {
		t.Fatalf("Withdraw over withdrawn.yaml alone = %+v; want it refused by name, with what to write", ref)
	}
	if got := read(t, w, root, "withdrawn.json"); got != "" {
		t.Errorf("the refused withdraw wrote %q", got)
	}
	if err := w.Ports().Writer.Replace(root, "withdrawn.json", []byte(`{"format":1,"withdrawn":[]}`)); err != nil {
		t.Fatal(err)
	}
	c, ref := withdraw(t, w, a, withdrawReq("1.0.0"))
	if ref != nil {
		t.Fatalf("Withdraw with both files refused: %v", ref.Observed())
	}
	c.Confirm("1.0.0")
	if out := c.Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
		t.Fatalf("apply ended %q nothing=%v (%v)", out.Word, out.Nothing, out.Cause)
	}
	if got := read(t, w, root, "withdrawn.yaml"); got != old {
		t.Errorf("withdrawn.yaml = %q; want it left", got)
	}
}
