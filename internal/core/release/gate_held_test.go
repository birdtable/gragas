package release_test

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// recorded is one history line of a rule command over the tables: the kind,
// the entity, the lifecycle before and after, and the words that moved.
type recorded struct {
	kind, entity  string
	before, after map[string]string
	words         map[string][2]string
}

// recordedHistory is es as history.jsonl, after one init entry.
func recordedHistory(t testing.TB, es ...recorded) []byte {
	t.Helper()
	object := func(m map[string]string) canon.Object {
		o := canon.Object{}
		for k, v := range m {
			o[k] = canon.String(v)
		}
		return o
	}
	var b bytes.Buffer
	prev := ""
	for i, e := range append([]recorded{{kind: "init", entity: "rulebook:mine", after: map[string]string{"status": "active"}}}, es...) {
		o := canon.Object{
			"format": canon.Int(3), "number": canon.Int(i + 1), "kind": canon.String(e.kind),
			"entity": canon.String(e.entity), "after": object(e.after),
			"who": canon.String("ada"), "when": canon.String(fmt.Sprintf("2026-01-01T00:00:%02dZ", i+1)),
			"plan": canon.String(plan(i + 1)),
		}
		if prev != "" {
			o["previous"] = canon.String(prev)
		}
		if e.before != nil {
			o["before"] = object(e.before)
		}
		var changed canon.Array
		for _, f := range []string{"statement", "strength"} {
			w, ok := e.words[f]
			if !ok {
				continue
			}
			c := canon.Object{"field": canon.String(f), "after": canon.String(digest.Prefixed([]byte(w[1])))}
			if w[0] != "" {
				c["before"] = canon.String(digest.Prefixed([]byte(w[0])))
			}
			changed = append(changed, c)
		}
		if changed != nil {
			o["changed"] = changed
		}
		line, err := canon.Encode(o, canon.Canonical)
		if err != nil {
			t.Fatal(err)
		}
		d, err := canon.DigestOf(o)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
		prev = d.String()
	}
	return b.Bytes()
}

// heldRule is the rule every case of the hold starts from.
func heldRule() model.Rule {
	return model.Rule{
		ID: "go.errors.1", Statement: "Wrap errors.", Strength: model.Should, Status: model.Active,
		ReviewBy: "2027-01-01", ZeroBy: "2027-02-01",
		Tags: []model.RuleTag{{Tag: "owner.core", Dimension: "owner"}},
	}
}

// holdOf is the hold's findings of a gate whose base holds was, whose book
// holds is and whose branch made es.
func holdOf(t testing.TB, was, is []model.Rule, es ...recorded) []model.GateFinding {
	t.Helper()
	in := release.GateIn{
		Book: gateBook(), Base: gateBook(), Tables: true, HistoryFile: "history.jsonl",
		History: recordedHistory(t, es...), BaseHistory: recordedHistory(t),
	}
	in.Base.Rules, in.Book.Rules = was, is
	return slices.DeleteFunc(release.Gate(in), func(f model.GateFinding) bool { return f.Kind != model.GateUnrecorded })
}

// TestAFieldOfARuleChangedByHandIsOneFindingOfTheHold: each held field edited
// with no entry is one finding that names the rule and the field, and the
// same edit with the entry that records it is none.
// Risk: a statement or a status edited by hand and committed passes check.
func TestAFieldOfARuleChangedByHandIsOneFindingOfTheHold(t *testing.T) {
	t.Parallel()
	edit := func(kind string, before, after map[string]string, words map[string][2]string) recorded {
		return recorded{kind: kind, entity: "rule:go.errors.1", before: before, after: after, words: words}
	}
	for _, c := range []struct {
		field string
		to    func(*model.Rule)
		entry recorded
		fix   string
	}{
		{"statement", func(r *model.Rule) { r.Statement = "Wrap every error." },
			edit("edit", map[string]string{"status": "active"}, map[string]string{"status": "active"}, map[string][2]string{"statement": {"Wrap errors.", "Wrap every error."}}),
			"gragas rule edit go.errors.1 --statement"},
		{"strength", func(r *model.Rule) { r.Strength = model.Must },
			edit("edit", map[string]string{"status": "active"}, map[string]string{"status": "active"}, map[string][2]string{"strength": {"should", "must"}}),
			"gragas rule edit go.errors.1 --strength must"},
		{"status", func(r *model.Rule) { r.Status = model.Retired },
			edit("retire", map[string]string{"status": "active"}, map[string]string{"status": "retired"}, nil),
			"gragas rule retire go.errors.1"},
		{"owner", func(r *model.Rule) { r.Tags = []model.RuleTag{{Tag: "owner.gate", Dimension: "owner"}} },
			edit("edit", map[string]string{"owner": "core"}, map[string]string{"owner": "gate"}, nil),
			"gragas rule edit go.errors.1 --rule-owner gate"},
		{"review_by", func(r *model.Rule) { r.ReviewBy = "2028-01-01" },
			edit("edit", map[string]string{"review_by": "2027-01-01"}, map[string]string{"review_by": "2028-01-01"}, nil),
			"gragas rule edit go.errors.1 --review-by 2028-01-01"},
		{"zero_by", func(r *model.Rule) { r.ZeroBy = "" },
			edit("edit", map[string]string{"zero_by": "2027-02-01"}, map[string]string{}, nil),
			`gragas rule edit go.errors.1 --zero-by ""`},
		{"replaced_by", func(r *model.Rule) { r.ReplacedBy = "go.errors.2" },
			edit("retire", map[string]string{}, map[string]string{"replaced_by": "go.errors.2"}, nil),
			"gragas rule retire go.errors.1 --replaced-by go.errors.2"},
	} {
		t.Run(c.field, func(t *testing.T) {
			t.Parallel()
			is := heldRule()
			c.to(&is)
			got := holdOf(t, []model.Rule{heldRule()}, []model.Rule{is})
			if len(got) != 1 || got[0].Rule != "go.errors.1" || !strings.Contains(got[0].Msg, c.field) || !strings.Contains(got[0].Fix, c.fix) {
				t.Fatalf("findings %+v, want one for %s whose fix holds %q", got, c.field, c.fix)
			}
			if got := holdOf(t, []model.Rule{heldRule()}, []model.Rule{is}, c.entry); len(got) != 0 {
				t.Fatalf("with its entry: %+v, want none", got)
			}
		})
	}
}

// TestTheHoldFollowsTheLastEntryThatMovedAField: a field put back by hand
// after a command moved it is a finding, and a field moved twice by commands
// is held to the second.
// Risk: a retired rule is made active again by editing its line, and check
// sees no difference from the merge base.
func TestTheHoldFollowsTheLastEntryThatMovedAField(t *testing.T) {
	t.Parallel()
	retire := recorded{kind: "retire", entity: "rule:go.errors.1", before: map[string]string{"status": "active"}, after: map[string]string{"status": "retired"}}
	if got := holdOf(t, []model.Rule{heldRule()}, []model.Rule{heldRule()}, retire); len(got) != 1 {
		t.Fatalf("status put back after retire: %+v, want one finding", got)
	}
	words := func(from, to string) recorded {
		return recorded{kind: "edit", entity: "rule:go.errors.1", before: map[string]string{}, after: map[string]string{}, words: map[string][2]string{"statement": {from, to}}}
	}
	first, second := words("Wrap errors.", "Two."), words("Two.", "Three.")
	for statement, findings := range map[string]int{"Three.": 0, "Two.": 1, "Wrap errors.": 1} {
		is := heldRule()
		is.Statement = statement
		if got := holdOf(t, []model.Rule{heldRule()}, []model.Rule{is}, first, second); len(got) != findings {
			t.Errorf("statement %q after two edits: %+v, want %d findings", statement, got, findings)
		}
	}
}

// TestARuleAddedOrGoneWithNoEntryIsOneFindingOfTheHold: a rule line added by
// hand and one removed are one finding each; a rule new added is none, until
// its status is changed by hand, and a book not kept as tables is not held.
// Risk: a rule is added or dropped by editing rules.jsonl.
func TestARuleAddedOrGoneWithNoEntryIsOneFindingOfTheHold(t *testing.T) {
	t.Parallel()
	added := model.Rule{ID: "go.errors.2", Statement: "Name errors.", Strength: model.May, Status: model.Proposed}
	one, two := []model.Rule{heldRule()}, []model.Rule{heldRule(), added}
	for name, got := range map[string][]model.GateFinding{"added": holdOf(t, one, two), "gone": holdOf(t, two, one)} {
		if len(got) != 1 || got[0].Rule != "go.errors.2" || !strings.Contains(got[0].Msg, "is "+name) {
			t.Errorf("a rule %s by hand: %+v, want one finding", name, got)
		}
	}
	entry := recorded{kind: "new", entity: "rule:go.errors.2", after: map[string]string{"status": "proposed"},
		words: map[string][2]string{"statement": {"", "Name errors."}, "strength": {"", "may"}}}
	if got := holdOf(t, one, two, entry); len(got) != 0 {
		t.Errorf("a rule added with its entry: %+v, want none", got)
	}
	two[1].Status = model.Active
	if got := holdOf(t, one, two, entry); len(got) != 1 || got[0].Rule != "go.errors.2" || !strings.Contains(got[0].Msg, "status") {
		t.Errorf("a rule added with its entry, its status then changed by hand: %+v, want one finding of the status", got)
	}
	in := release.GateIn{Book: gateBook(), Base: gateBook(), History: recordedHistory(t), BaseHistory: recordedHistory(t)}
	in.Book.Rules = two
	if got := release.Gate(in); slices.Contains(kindsOf(got), model.GateUnrecorded) {
		t.Errorf("a book not kept as tables: %+v, want no finding of the hold", got)
	}
}

// TestTheWithdrawnListIsHeldToItsWithdrawEntries: a release listed with no
// withdraw entry and one an entry withdraws that the list dropped are a
// finding each, and so is a list that cannot be read; a list at the old name
// is the one finding, whatever the entries withdraw.
// Risk: a withdrawn list edited by hand hides a withdrawal.
func TestTheWithdrawnListIsHeldToItsWithdrawEntries(t *testing.T) {
	t.Parallel()
	list := func(release string) []byte {
		return []byte(`{"format":1,"withdrawn":[{"release":"` + release + `","reason":"Broken.","date":"2026-01-02"}]}`)
	}
	withdraw := recorded{kind: "withdraw", entity: "release:1.0.0", before: map[string]string{"status": "active"}, after: map[string]string{"status": "retired"}}
	for _, c := range []struct {
		name    string
		list    []byte
		old     bool
		entries []recorded
		want    []string
	}{
		{name: "they agree", list: list("1.0.0"), entries: []recorded{withdraw}},
		{name: "neither"},
		{name: "listed with no entry", list: list("1.0.0"), want: []string{"release:1.0.0"}},
		{name: "an entry the list dropped", entries: []recorded{withdraw}, want: []string{"release:1.0.0"}},
		{name: "one swapped for another", list: list("1.1.0"), entries: []recorded{withdraw}, want: []string{"release:1.1.0", "release:1.0.0"}},
		{name: "unreadable", list: []byte(`{"withdrawn":"nothing"}`), want: []string{"withdrawn list"}},
		{name: "at the old name", old: true, want: []string{"withdrawn list"}},
		{name: "at the old name, with an entry", old: true, entries: []recorded{withdraw}, want: []string{"withdrawn list"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := release.GateIn{Book: gateBook(), Base: gateBook(), History: recordedHistory(t, c.entries...), BaseHistory: recordedHistory(t), WithdrawnList: c.list, OldList: c.old}
			var got []string
			for _, f := range release.Gate(in) {
				if f.Kind == model.GateUnrecorded {
					got = append(got, f.Entity)
				}
			}
			if !slices.Equal(got, c.want) {
				t.Fatalf("findings %q, want %q", got, c.want)
			}
		})
	}
}
