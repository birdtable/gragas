package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const baselineBy = "gragas baseline"

// baselineReq is a whole new baseline of go.errors.1, the fixture's must
// rule, counting 12 of the linter's findings.
func baselineReq() model.CountBaseline {
	return model.CountBaseline{ID: "legacy-errors", Rule: "go.errors.1", Tool: "linter", Count: 12, Counted: true,
		Owner: "team-a", ZeroBy: "2027-06-30", Ticket: "acme/api#12"}
}

// recordedBaseline is the file holding baselineReq's baseline, counted
// earlier by someone else.
func recordedBaseline() model.Baselines {
	return model.Baselines{Format: project.BaselinesFormat, Baselines: []model.Baseline{{
		ID: "legacy-errors", Rule: "go.errors.1", Tool: "linter", Count: 12, Owner: "team-a", ZeroBy: "2027-06-30", Ticket: "acme/api#12",
		Created: model.Stamp{By: "o", On: "2026-01-01"}, Counted: model.Stamp{By: "o", On: "2026-02-01"},
	}}}
}

// lower is a request to the recorded baseline that gives only a count.
func lower(n int) model.CountBaseline {
	return model.CountBaseline{ID: "legacy-errors", Count: n, Counted: true}
}

// refusedAs is err as a *BaselineRefused whose words hold every one of says.
func refusedAs(t *testing.T, err error, field bool, says ...string) {
	t.Helper()
	var r *project.BaselineRefused
	if !errors.As(err, &r) {
		t.Fatalf("got %v, want a refused baseline", err)
	}
	if r.Field != field {
		t.Errorf("%q: Field %v, want %v", r.Msg, r.Field, field)
	}
	for _, s := range says {
		if !strings.Contains(r.Msg, s) {
			t.Errorf("%q lacks %q", r.Msg, s)
		}
	}
	if r.Hint == "" {
		t.Errorf("%q has no hint", r.Msg)
	}
}

// TestANewBaselineIsRecordedWithTheCommandAsItsCounter: a new baseline takes
// every field as given, is made and counted by the command today, and the
// file it makes is one baselines.json reads back. Risk: a baseline recorded
// as counted by a person read from somewhere, or a file the check cannot read.
func TestANewBaselineIsRecordedWithTheCommandAsItsCounter(t *testing.T) {
	t.Parallel()
	got, err := project.CountBaseline(model.Baselines{}, baselineReq(), waiveRules(), waiveToday, baselineBy)
	if err != nil {
		t.Fatal(err)
	}
	b, stamp := got.Baseline, model.Stamp{By: baselineBy, On: waiveToday}
	if got.Already || got.Recorded || got.Closed() || b.Count != 12 || b.Tool != "linter" || b.Created != stamp || b.Counted != stamp {
		t.Fatalf("got %+v, want a new baseline of 12, made and counted by the command today", got)
	}
	back, err := project.ParseBaselines(".gragas/baselines.json", written(project.RenderBaselines(got.Next)))
	if err != nil || len(back.Baselines) != 1 || back.Baselines[0] != b {
		t.Fatalf("read back %+v, %v; want the one baseline", back, err)
	}
}

// TestACountThatWouldGrowIsRefusedWithTheGrowthNamed: a count above the
// recorded one is refused, naming both counts, and so is a later zero-by;
// a lower count is taken and re-stamped, and the same count again is
// Already. Risk: a baseline raised to hide new findings (gates.ratchets.1),
// a zero-by pushed out by the command, or a second run that writes.
func TestACountThatWouldGrowIsRefusedWithTheGrowthNamed(t *testing.T) {
	t.Parallel()
	have := recordedBaseline()
	_, err := project.CountBaseline(have, lower(13), waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "would grow from 12 to 13", "may only shrink")

	later := model.CountBaseline{ID: "legacy-errors", ZeroBy: "2028-01-01"}
	_, err = project.CountBaseline(have, later, waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "later than 2027-06-30", "may only come earlier")

	got, err := project.CountBaseline(have, lower(9), waiveRules(), waiveToday, baselineBy)
	if err != nil {
		t.Fatal(err)
	}
	if got.Already || !got.Recorded || got.Baseline.Count != 9 || got.Was.Count != 12 ||
		got.Baseline.Counted != (model.Stamp{By: baselineBy, On: waiveToday}) || got.Baseline.Created != have.Baselines[0].Created {
		t.Fatalf("got %+v, want 12 lowered to 9, counted today, made as before", got)
	}
	if have.Baselines[0].Count != 12 {
		t.Fatalf("the file as read was changed to %+v", have.Baselines[0])
	}

	again, err := project.CountBaseline(got.Next, lower(9), waiveRules(), waiveToday, baselineBy)
	if err != nil || !again.Already {
		t.Fatalf("a second run got %+v, %v; want nothing to do", again, err)
	}
	same, err := project.CountBaseline(have, baselineReq(), waiveRules(), waiveToday, baselineBy)
	if err != nil || !same.Already {
		t.Fatalf("the whole request again got %+v, %v; want nothing to do", same, err)
	}
}

// TestACountOfZeroClosesTheBaselineAndKeepsTheRecord: lowered to 0 the
// baseline is closed and still in the file, and an earlier zero-by and a new
// owner are taken without re-stamping the count. Risk: a closed baseline
// removed, so a later growth has nothing to be held to.
func TestACountOfZeroClosesTheBaselineAndKeepsTheRecord(t *testing.T) {
	t.Parallel()
	got, err := project.CountBaseline(recordedBaseline(), lower(0), waiveRules(), waiveToday, baselineBy)
	if err != nil || !got.Closed() || len(got.Next.Baselines) != 1 || got.Next.Baselines[0].Count != 0 {
		t.Fatalf("got %+v, %v; want the baseline closed at zero and kept", got, err)
	}
	moved := model.CountBaseline{ID: "legacy-errors", Owner: "team-b", ZeroBy: "2027-01-31"}
	got, err = project.CountBaseline(recordedBaseline(), moved, waiveRules(), waiveToday, baselineBy)
	if err != nil {
		t.Fatal(err)
	}
	if b := got.Baseline; b.Owner != "team-b" || b.ZeroBy != "2027-01-31" || b.Count != 12 || b.Counted != recordedBaseline().Baselines[0].Counted {
		t.Fatalf("got %+v, want the owner and zero-by changed and the count as counted", b)
	}
}

// TestARecordedBaselineKeepsItsRuleAndTool: the rule by an alias is the
// baseline's own, another rule or tool is refused, and a baseline the
// tool's own file counts is refused whatever is asked. Risk: one baseline
// moved to cover another rule's debt, or a tool-owned count overwritten by
// hand.
func TestARecordedBaselineKeepsItsRuleAndTool(t *testing.T) {
	t.Parallel()
	alias := lower(10)
	alias.Rule = "go.wrap"
	if _, err := project.CountBaseline(recordedBaseline(), alias, waiveRules(), waiveToday, baselineBy); err != nil {
		t.Fatalf("the rule by its alias: %v", err)
	}
	other := lower(10)
	other.Rule = "go.style.2"
	_, err := project.CountBaseline(recordedBaseline(), other, waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "counts go.errors.1, not go.style.2")
	tool := lower(10)
	tool.Tool = "formatter"
	_, err = project.CountBaseline(recordedBaseline(), tool, waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "not formatter's")

	owned := recordedBaseline()
	owned.Baselines[0].ToolFile = "lint-baseline.json"
	_, err = project.CountBaseline(owned, lower(10), waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "lint-baseline.json", "takes no count")
}

// TestABaselineRequestIsHeldToTheFileBeforeAnythingIsRead: each field that
// cannot be a baseline is refused as a usage, as is a new baseline with a
// field missing or a count of zero, a recorded one asked to change nothing,
// and a rule the release does not hold is refused as the project's. Risk: a
// line break or a past date written into the file, or a request with no
// change taken for one.
func TestABaselineRequestIsHeldToTheFileBeforeAnythingIsRead(t *testing.T) {
	t.Parallel()
	with := func(f func(*model.CountBaseline)) model.CountBaseline {
		r := baselineReq()
		f(&r)
		return r
	}
	for _, tc := range []struct {
		name string
		have model.Baselines
		req  model.CountBaseline
		says string
	}{
		{"no id", model.Baselines{}, with(func(r *model.CountBaseline) { r.ID = "" }), "names its id"},
		{"an id not a slug", model.Baselines{}, with(func(r *model.CountBaseline) { r.ID = "Legacy Errors" }), "is not a slug"},
		{"an id with a path", model.Baselines{}, with(func(r *model.CountBaseline) { r.ID = "../x" }), "is not a slug"},
		{"a tool not a slug", model.Baselines{}, with(func(r *model.CountBaseline) { r.Tool = "lint\nx" }), "not a tool's slug"},
		{"a rule with a line break", model.Baselines{}, with(func(r *model.CountBaseline) { r.Rule = "go.errors.1\nx" }), "one line"},
		{"a count below zero", model.Baselines{}, with(func(r *model.CountBaseline) { r.Count = -1 }), "below zero"},
		{"an owner with a line break", model.Baselines{}, with(func(r *model.CountBaseline) { r.Owner = "a\nb" }), "one line"},
		{"an owner too long", model.Baselines{}, with(func(r *model.CountBaseline) { r.Owner = strings.Repeat("o", 201) }), "201 bytes"},
		{"a zero-by not a date", model.Baselines{}, with(func(r *model.CountBaseline) { r.ZeroBy = "2027-02-30" }), "is not a date"},
		{"a zero-by before today", model.Baselines{}, with(func(r *model.CountBaseline) { r.ZeroBy = "2026-12-08" }), "before today"},
		{"a new one with no tool", model.Baselines{}, with(func(r *model.CountBaseline) { r.Tool = "" }), "--tool missing"},
		{"a new one with no count", model.Baselines{}, with(func(r *model.CountBaseline) { r.Count, r.Counted = 0, false }), "--count missing"},
		{"a new one at zero", model.Baselines{}, with(func(r *model.CountBaseline) { r.Count = 0 }), "at least one finding"},
		{"a recorded one asked nothing", recordedBaseline(), model.CountBaseline{ID: "legacy-errors"}, "give --count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := project.CountBaseline(tc.have, tc.req, waiveRules(), waiveToday, baselineBy)
			refusedAs(t, err, true, tc.says)
		})
	}
	_, err := project.CountBaseline(model.Baselines{}, with(func(r *model.CountBaseline) { r.Rule = "go.nothing.9" }), waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, false, "go.nothing.9")
}

// TestABaselinesFileLaidOutByHandIsRefused: a file that is RenderBaselines'
// form passes, and one laid out by hand is refused naming its first line off. Risk: a baseline write that drops a team's own lines
// (cli.commands.23).
func TestABaselinesFileLaidOutByHandIsRefused(t *testing.T) {
	t.Parallel()
	have := recordedBaseline()
	data := written(project.RenderBaselines(have))
	if err := project.BaselinesInForm(".gragas/baselines.json", data, have); err != nil {
		t.Fatalf("gragas's own form: %v", err)
	}
	hand := append([]byte(" "), data...)
	err := project.BaselinesInForm(".gragas/baselines.json", hand, have)
	refusedAs(t, err, false, "not in gragas's own form from line 1")
}

// TestABaselineFieldIsHeldAtItsCap: an id of 64 bytes and a tool and an
// owner of 200 are taken, and one byte more of each is refused, naming the
// field.
// boundary: maxBaselineID
// boundary: maxBaselineName
// Risk: a field the baselines file keeps on one line grown without bound,
// or one cut a byte short of its cap.
func TestABaselineFieldIsHeldAtItsCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		field string
		most  int
		set   func(r *model.CountBaseline, v string)
	}{
		{"baseline id", 64, func(r *model.CountBaseline, v string) { r.ID = v }},
		{"--tool", 200, func(r *model.CountBaseline, v string) { r.Tool = v }},
		{"--baseline-owner", 200, func(r *model.CountBaseline, v string) { r.Owner = v }},
	} {
		t.Run(tc.field, func(t *testing.T) {
			t.Parallel()
			at := baselineReq()
			tc.set(&at, strings.Repeat("a", tc.most))
			if err := project.BaselineFields(at, waiveToday); err != nil {
				t.Fatalf("%s of %d bytes: %v", tc.field, tc.most, err)
			}
			over := baselineReq()
			tc.set(&over, strings.Repeat("a", tc.most+1))
			refusedAs(t, project.BaselineFields(over, waiveToday), true, tc.field)
		})
	}
}

// TestABaselineNamesItsTicket: a new baseline is not written with no ticket or
// with one that names no issue; a lowered one keeps its ticket, and a record
// from before takes one. A file with none is read, and one with a ticket that
// names no issue is not.
func TestABaselineNamesItsTicket(t *testing.T) {
	t.Parallel()
	none := baselineReq()
	none.Ticket = ""
	_, err := project.CountBaseline(model.Baselines{}, none, waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, true, "--ticket missing")
	bad := baselineReq()
	bad.Ticket = "TRACK-12"
	_, err = project.CountBaseline(model.Baselines{}, bad, waiveRules(), waiveToday, baselineBy)
	refusedAs(t, err, true, "names no issue")

	got, err := project.CountBaseline(recordedBaseline(), lower(9), waiveRules(), waiveToday, baselineBy)
	if err != nil || got.Baseline.Ticket != "acme/api#12" {
		t.Fatalf("lowered: ticket %q, %v", got.Baseline.Ticket, err)
	}
	old := recordedBaseline()
	old.Baselines[0].Ticket = ""
	got, err = project.CountBaseline(old, model.CountBaseline{ID: "legacy-errors", Ticket: "acme/api#13"}, waiveRules(), waiveToday, baselineBy)
	if err != nil || got.Baseline.Ticket != "acme/api#13" || got.Already {
		t.Fatalf("a record from before: %+v, %v", got.Baseline, err)
	}
	for claim, c := range map[string]struct {
		ticket string
		read   bool
	}{"no ticket is read": {read: true}, "an issue is read": {"acme/api#12", true}, "another word is not": {"TRACK-12", false}} {
		b := recordedBaseline()
		b.Baselines[0].Ticket = c.ticket
		data, err := project.RenderBaselines(b)
		if err != nil {
			t.Fatal(err)
		}
		if c.ticket == "" && strings.Contains(string(data), "ticket") {
			t.Errorf("a record with no ticket is written with one: %s", data)
		}
		if _, err := project.ParseBaselines("baselines.json", data); (err == nil) != c.read {
			t.Errorf("%s: ticket %q: read error %v, want read %v", claim, c.ticket, err, c.read)
		}
	}
}
