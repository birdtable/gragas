package project_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const waiveToday = "2026-12-09"

func waiveRules() []model.Rule {
	return []model.Rule{
		{ID: "go.errors.1", Aliases: []model.RuleID{"go.wrap"}, Strength: model.Must},
		{ID: "go.style.2", Strength: model.Should},
	}
}

func waiveReq() model.WaiveRule {
	return model.WaiveRule{Rule: "go.errors.1", Path: "internal/legacy", Reason: "old code",
		Owner: "team-a", Expiry: "2027-01-31"}
}

func skipOf(rule, folder, until string) model.Skip {
	s := model.Skip{Rule: rule, Reason: "r", Until: until, Owner: "o"}
	if folder != "" {
		s.In = []string{folder}
	}
	return s
}

// TestAWaiverOfAMustRuleIsRecordedAsASkipThePinReadsBack: a must rule is
// waived like any other; the skip holds the rule, the folder, the reason, the
// owner and the last day, and the pin it is added to reads it back.
// Risk: a waiver of a must rule refused, or one the pin cannot hold.
func TestAWaiverOfAMustRuleIsRecordedAsASkipThePinReadsBack(t *testing.T) {
	t.Parallel()
	got, err := project.Waive(nil, waiveReq(), waiveRules(), waiveToday)
	if err != nil {
		t.Fatal(err)
	}
	want := model.Skip{Rule: "go.errors.1", In: []string{"internal/legacy"}, Reason: "old code", Until: "2027-01-31", Owner: "team-a"}
	if got.Already || !reflect.DeepEqual(got.Skip, want) {
		t.Fatalf("got %+v, want the skip %+v", got, want)
	}
	pin := written(project.AddSkip([]byte(ownPin), got.Skip))
	back, err := project.ParsePin(porttest.NewWorld(t).Ports().FileNames, "pin.json", pin)
	if err != nil || len(back.Skips) != 1 {
		t.Fatalf("read back %+v, %v; want the one skip", back.Skips, err)
	}
	want.Line = back.Skips[0].Line
	if !reflect.DeepEqual(back.Skips[0], want) {
		t.Errorf("read back %+v, want %+v", back.Skips[0], want)
	}
}

// TestAWaiveOfTheWholeProjectHoldsNoFolder. Risk: a . written as a folder,
// which the pin refuses.
func TestAWaiveOfTheWholeProjectHoldsNoFolder(t *testing.T) {
	t.Parallel()
	req := waiveReq()
	req.Path = "."
	got, err := project.Waive([]model.Skip{skipOf("go.errors.1", "internal/legacy", "2027-06-30")}, req, waiveRules(), waiveToday)
	if err != nil || got.Already || got.Skip.In != nil {
		t.Fatalf("got %+v, %v; want a new skip with no folder", got, err)
	}
}

// TestASkipOfTheSameRuleAndPathThatHasNotEndedIsAlreadyThere: the same rule
// by its id or an alias typed, on the same path, not past its until, is
// nothing to add, and so is the project under a line with no until; one past
// its until, one with no until over another path, another path, a wider one
// with an until and another rule are not. Risk: the same waiver written twice,
// or a stale one taken as covering the request.
func TestASkipOfTheSameRuleAndPathThatHasNotEndedIsAlreadyThere(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		have    model.Skip
		req     string
		already bool
	}{
		{"the same id", skipOf("go.errors.1", "internal/legacy", "2027-06-30"), "go.errors.1", true},
		{"asked by alias", skipOf("go.errors.1", "internal/legacy", "2027-06-30"), "go.wrap", true},
		{"on its last day", skipOf("go.errors.1", "internal/legacy", waiveToday), "go.errors.1", true},
		{"with no until", skipOf("go.errors.1", "internal/legacy", ""), "go.errors.1", false},
		{"held by alias", skipOf("go.wrap", "internal/legacy", "2027-06-30"), "go.errors.1", true},
		{"held by alias, asked by it", skipOf("go.wrap", "internal/legacy", "2027-06-30"), "go.wrap", true},
		{"past its until", skipOf("go.errors.1", "internal/legacy", "2026-12-08"), "go.errors.1", false},
		{"another path", skipOf("go.errors.1", "internal/other", "2027-06-30"), "go.errors.1", false},
		{"of the whole project", skipOf("go.errors.1", "", "2027-06-30"), "go.errors.1", false},
		{"of the whole project with no until", skipOf("go.errors.1", "", ""), "go.errors.1", false},
		{"a folder above with no until", skipOf("go.errors.1", "internal", ""), "go.errors.1", false},
		{"a folder below with no until", skipOf("go.errors.1", "internal/legacy/a", ""), "go.errors.1", false},
		{"another rule with no until", skipOf("go.style.2", "", ""), "go.errors.1", false},
		{"another rule", skipOf("go.style.2", "internal/legacy", "2027-06-30"), "go.errors.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := waiveReq()
			req.Rule = tc.req
			got, err := project.Waive([]model.Skip{tc.have}, req, waiveRules(), waiveToday)
			if err != nil || got.Already != tc.already || got.Unchanged() != tc.already {
				t.Fatalf("got already %v, %v, want %v", got.Already, err, tc.already)
			}
			if tc.already && !reflect.DeepEqual(got.Skip, tc.have) {
				t.Errorf("got %+v, want the line already there", got.Skip)
			}
			if !tc.already && (got.Skip.Rule != "go.errors.1" || got.Skip.Until != "2027-01-31") {
				t.Errorf("got %+v, want a new line under the rule's id", got.Skip)
			}
		})
	}
}

// TestAWaiveWithAFieldMissingOrWrongIsRefusedAsUsage: each field a waiver
// needs, a value of more than one line, an expiry that is no date or is before
// today, and a path outside the project are refused as usage, naming the flag;
// a rule no id or alias names is refused, not usage. Risk: a waiver the pin
// cannot hold written, or one expired as it is written.
func TestAWaiveWithAFieldMissingOrWrongIsRefusedAsUsage(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		edit  func(*model.WaiveRule)
		says  string
		field bool
	}{
		{"no rule", func(r *model.WaiveRule) { r.Rule = " " }, "names the rule", true},
		{"no path", func(r *model.WaiveRule) { r.Path = "" }, "--path", true},
		{"a path above the root", func(r *model.WaiveRule) { r.Path = "../x" }, "not a path in the project", true},
		{"an absolute path", func(r *model.WaiveRule) { r.Path = "/x" }, "not a path in the project", true},
		{"a backslash path", func(r *model.WaiveRule) { r.Path = "a" + `\` + "b" }, "not a path in the project", true},
		{"no reason", func(r *model.WaiveRule) { r.Reason = "" }, "--reason", true},
		{"a reason of two lines", func(r *model.WaiveRule) { r.Reason = "a\nb" }, "--reason is one line", true},
		{"a long reason", func(r *model.WaiveRule) { r.Reason = strings.Repeat("a", 401) }, "--reason is 401 bytes", true},
		{"no owner", func(r *model.WaiveRule) { r.Owner = "  " }, "--waiver-owner", true},
		{"an owner with a control character", func(r *model.WaiveRule) { r.Owner = "o\x1b[2J" }, "--waiver-owner is one line", true},
		{"no expiry", func(r *model.WaiveRule) { r.Expiry = "" }, "--expiry", true},
		{"an expiry that is no day", func(r *model.WaiveRule) { r.Expiry = "2027-02-30" }, "is not a date", true},
		{"an expiry before today", func(r *model.WaiveRule) { r.Expiry = "2026-12-08" }, "before today", true},
		{"a rule not held", func(r *model.WaiveRule) { r.Rule = "go.none.1" }, "go.none.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := waiveReq()
			tc.edit(&req)
			_, err := project.Waive(nil, req, waiveRules(), waiveToday)
			wr, ok := errors.AsType[*project.WaiveRefused](err)
			if !ok || wr.Field != tc.field || !strings.Contains(wr.Msg, tc.says) || wr.Hint == "" {
				t.Fatalf("got %v, want a refusal (field %v) saying %q with a hint", err, tc.field, tc.says)
			}
		})
	}
	req := waiveReq()
	req.Expiry = waiveToday
	if _, err := project.Waive(nil, req, waiveRules(), waiveToday); err != nil {
		t.Errorf("an expiry of today: %v, want it recorded", err)
	}
}

func refusedSaying(err error, says string) bool {
	wr, ok := errors.AsType[*project.WaiveRefused](err)
	return ok && strings.Contains(wr.Msg, says)
}

// TestAWaiveFieldIsHeldAtItsCap: a reason of 400 bytes and an owner of 200 are
// taken, and one byte more of each is refused, naming the flag.
// boundary: maxWaiveReason
// boundary: maxWaiveName
// Risk: a field the pin keeps on one line grown without bound, or one cut a
// byte short of its cap.
func TestAWaiveFieldIsHeldAtItsCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		flag string
		most int
		set  func(r *model.WaiveRule, v string)
	}{
		{"--reason", 400, func(r *model.WaiveRule, v string) { r.Reason = v }},
		{"--waiver-owner", 200, func(r *model.WaiveRule, v string) { r.Owner = v }},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			t.Parallel()
			at := waiveReq()
			tc.set(&at, strings.Repeat("a", tc.most))
			if err := project.WaiveFields(at, waiveToday); err != nil {
				t.Fatalf("%s of %d bytes: %v", tc.flag, tc.most, err)
			}
			over := waiveReq()
			tc.set(&over, strings.Repeat("a", tc.most+1))
			if err := project.WaiveFields(over, waiveToday); !refusedSaying(err, tc.flag) {
				t.Fatalf("%s of %d bytes: %v, want a refusal", tc.flag, tc.most+1, err)
			}
		})
	}
}

// TestAWaiveStoresTheRulesOwnID. Risk: a waiver asked for by another name of a
// rule is stored under it, and clears no finding of the rule.
func TestAWaiveStoresTheRulesOwnID(t *testing.T) {
	t.Parallel()
	req := waiveReq()
	req.Rule = "go.wrap"
	got, err := project.Waive(nil, req, waiveRules(), waiveToday)
	if err != nil || got.Skip.Rule != "go.errors.1" {
		t.Fatalf("asked by another name: stored %q, %v; want go.errors.1", got.Skip.Rule, err)
	}
	req.Rule = "go.no.such"
	if got, err := project.Waive(nil, req, waiveRules(), waiveToday); err == nil {
		t.Fatalf("a rule the release does not have was stored: %+v", got.Skip)
	}
}

// TestTheProjectUnderALineWithNoEndHasNothingToAdd. Risk: a line beside one
// that already excuses every finding that names the project.
func TestTheProjectUnderALineWithNoEndHasNothingToAdd(t *testing.T) {
	t.Parallel()
	req := waiveReq()
	req.Path = "."
	have := skipOf("go.errors.1", "", "")
	got, err := project.Waive([]model.Skip{have}, req, waiveRules(), waiveToday)
	if err != nil || !got.Already || !reflect.DeepEqual(got.Skip, have) {
		t.Fatalf("got %+v, %v, want the line already there", got, err)
	}
}
