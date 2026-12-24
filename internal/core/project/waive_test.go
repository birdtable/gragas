package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

const waiveToday = "2026-12-09"

func waiveRules() []model.Rule {
	return []model.Rule{
		{ID: "go.errors.1", Aliases: []model.RuleID{"go.wrap"}, Strength: model.Must},
		{ID: "go.style.2", Strength: model.Should},
	}
}

func waiveReq() model.WaiveRule {
	return model.WaiveRule{Rule: "go.errors.1", Path: "internal/legacy", Reason: "old code", Kind: model.WaiverLegacy,
		Owner: "team-a", Expiry: "2027-01-31"}
}

func waiverOf(id, rule, path string, state model.WaiverState) model.Waiver {
	return model.Waiver{ID: id, Rule: rule, Path: path, Reason: "r", Kind: model.WaiverLegacy, Owner: "o",
		Expiry: "2027-06-30", Created: model.Stamp{By: "o", On: "2026-01-01"}, State: state}
}

// TestAWaiverOfAMustRuleIsRecordedWithTheCommandAsItsMaker: a must rule is
// waived like any other; the waiver is active, made by the command today,
// and the file it makes is one waivers.jsonl reads back.
// Risk: a waiver of a must rule refused, or one recorded as made by a person
// read from somewhere.
func TestAWaiverOfAMustRuleIsRecordedWithTheCommandAsItsMaker(t *testing.T) {
	t.Parallel()
	got, err := project.Waive(model.Waivers{}, waiveReq(), waiveRules(), waiveToday, "gragas waive")
	if err != nil {
		t.Fatal(err)
	}
	w := got.Waiver
	if got.Already || w.ID != "w-1" || w.State != model.WaiverActive || w.Created != (model.Stamp{By: "gragas waive", On: waiveToday}) {
		t.Fatalf("got %+v, want w-1, active, made by gragas waive today", got)
	}
	back, err := project.ParseWaivers(".gragas/waivers.jsonl", written(project.RenderWaivers(got.Next)))
	if err != nil || len(back.Waivers) != 1 || back.Waivers[0] != w {
		t.Fatalf("read back %+v, %v; want the one waiver", back, err)
	}
}

// TestAWaiverIDIsOneMoreThanTheHighestAndNeverReused: a gap left by a removed
// waiver is not filled, a closed waiver's id counts, and an id of another form
// does not. Risk: a suppression comment citing a removed waiver quietly
// attaching to a new one.
func TestAWaiverIDIsOneMoreThanTheHighestAndNeverReused(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		ids  []string
		want string
	}{
		{"none", nil, "w-1"},
		{"a gap below", []string{"w-1", "w-7"}, "w-8"},
		{"another form only", []string{"w-legacy-a", "w-", "w-x1"}, "w-1"},
		{"leading zeros", []string{"w-009"}, "w-10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var have model.Waivers
			for _, id := range tc.ids {
				have.Waivers = append(have.Waivers, waiverOf(id, "go.style.2", "other/"+id, model.WaiverClosed))
			}
			got, err := project.Waive(have, waiveReq(), waiveRules(), waiveToday, "gragas waive")
			if err != nil || got.Waiver.ID != tc.want {
				t.Fatalf("got %q, %v, want %s", got.Waiver.ID, err, tc.want)
			}
		})
	}
	have := model.Waivers{Waivers: []model.Waiver{waiverOf("w-9223372036854775807", "go.style.2", "x", model.WaiverClosed)}}
	if _, err := project.Waive(have, waiveReq(), waiveRules(), waiveToday, "gragas waive"); !refusedSaying(err, "too high") {
		t.Errorf("an id at the top: %v, want a refusal", err)
	}
}

// TestAnActiveWaiverOfTheSameRuleAndPathIsAlreadyThere: the same rule by its
// id or an alias, on the same path, active and not past its expiry, is
// nothing to add; a closed one, one past its expiry, another path and another
// rule are not. Risk: the same waiver written twice, or a stale one taken as
// covering the request.
func TestAnActiveWaiverOfTheSameRuleAndPathIsAlreadyThere(t *testing.T) {
	t.Parallel()
	past := waiverOf("w-1", "go.errors.1", "internal/legacy", model.WaiverActive)
	past.Expiry = "2026-12-08"
	for _, tc := range []struct {
		name    string
		have    model.Waiver
		req     string
		already bool
	}{
		{"the same id", waiverOf("w-1", "go.errors.1", "internal/legacy", model.WaiverActive), "go.errors.1", true},
		{"asked by alias", waiverOf("w-1", "go.errors.1", "internal/legacy", model.WaiverActive), "go.wrap", true},
		{"held by alias", waiverOf("w-1", "go.wrap", "internal/legacy", model.WaiverActive), "go.errors.1", false},
		{"held by alias, asked by it", waiverOf("w-1", "go.wrap", "internal/legacy", model.WaiverActive), "go.wrap", false},
		{"closed", waiverOf("w-1", "go.errors.1", "internal/legacy", model.WaiverClosed), "go.errors.1", false},
		{"past its expiry", past, "go.errors.1", false},
		{"another path", waiverOf("w-1", "go.errors.1", "internal/other", model.WaiverActive), "go.errors.1", false},
		{"another rule", waiverOf("w-1", "go.style.2", "internal/legacy", model.WaiverActive), "go.errors.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := waiveReq()
			req.Rule = tc.req
			have := model.Waivers{Format: 1, Waivers: []model.Waiver{tc.have}}
			got, err := project.Waive(have, req, waiveRules(), waiveToday, "gragas waive")
			if err != nil || got.Already != tc.already {
				t.Fatalf("got already %v, %v, want %v", got.Already, err, tc.already)
			}
			if tc.already && len(got.Next.Waivers) != 1 {
				t.Errorf("a waiver already there added one: %+v", got.Next)
			}
			if !tc.already && (len(got.Next.Waivers) != 2 || got.Waiver.ID != "w-2" || got.Waiver.Rule != "go.errors.1") {
				t.Errorf("got %+v, want w-2 added under the rule's id", got.Next)
			}
		})
	}
}

// TestAWaiveWithAFieldMissingOrWrongIsRefusedAsUsage: each field the waivers
// file needs, a value of more than one line, a kind outside the four, an
// expiry that is no date or is before today, and a path outside the project
// are refused as usage, naming the flag; a rule no id or alias names is
// refused, not usage. Risk: a waiver the file cannot hold written, or one
// expired as it is written.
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
		{"a ticket with a control character", func(r *model.WaiveRule) { r.Ticket = "T-1\x1b[2J" }, "--ticket is one line", true},
		{"no kind", func(r *model.WaiveRule) { r.Kind = "" }, "--waiver-kind", true},
		{"another kind", func(r *model.WaiveRule) { r.Kind = "whim" }, "is not one of", true},
		{"no expiry", func(r *model.WaiveRule) { r.Expiry = "" }, "--expiry", true},
		{"an expiry that is no day", func(r *model.WaiveRule) { r.Expiry = "2027-02-30" }, "is not a date", true},
		{"an expiry before today", func(r *model.WaiveRule) { r.Expiry = "2026-12-08" }, "before today", true},
		{"a rule not held", func(r *model.WaiveRule) { r.Rule = "go.none.1" }, "go.none.1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			req := waiveReq()
			tc.edit(&req)
			_, err := project.Waive(model.Waivers{}, req, waiveRules(), waiveToday, "gragas waive")
			wr, ok := errors.AsType[*project.WaiveRefused](err)
			if !ok || wr.Field != tc.field || !strings.Contains(wr.Msg, tc.says) || wr.Hint == "" {
				t.Fatalf("got %v, want a refusal (field %v) saying %q with a hint", err, tc.field, tc.says)
			}
		})
	}
	req := waiveReq()
	req.Expiry = waiveToday
	if _, err := project.Waive(model.Waivers{}, req, waiveRules(), waiveToday, "gragas waive"); err != nil {
		t.Errorf("an expiry of today: %v, want it recorded", err)
	}
}

func refusedSaying(err error, says string) bool {
	wr, ok := errors.AsType[*project.WaiveRefused](err)
	return ok && strings.Contains(wr.Msg, says)
}

// TestAWaiversFileNotInGragasFormIsRefusedAtItsFirstOtherLine: a file as
// RenderWaivers writes it is taken; one laid out by hand or with no last
// line break is refused, naming the first line that
// differs. Risk: a waive rewriting lines of the file its plan does not own.
func TestAWaiversFileNotInGragasFormIsRefusedAtItsFirstOtherLine(t *testing.T) {
	t.Parallel()
	have := model.Waivers{Format: project.WaiversFormat, Waivers: []model.Waiver{waiverOf("w-1", "go.errors.1", "internal/legacy", model.WaiverActive)}}
	form := string(written(project.RenderWaivers(have)))
	if err := project.WaiversInForm(".gragas/waivers.jsonl", []byte(form), have); err != nil {
		t.Fatalf("the file as gragas writes it: %v", err)
	}
	for _, tc := range []struct {
		name, data, says string
	}{
		{"a line laid out by hand", strings.Replace(form, ":", " :", 1), "from line 1"},
		{"no last line break", strings.TrimSuffix(form, "\n"), "from line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := project.WaiversInForm(".gragas/waivers.jsonl", []byte(tc.data), have)
			if !refusedSaying(err, tc.says) || !refusedSaying(err, "nothing is written") {
				t.Fatalf("got %v, want a refusal saying %q", err, tc.says)
			}
			if wr, _ := errors.AsType[*project.WaiveRefused](err); wr.Field {
				t.Errorf("a file not in form is the project's, not a usage: %+v", wr)
			}
		})
	}
}

// TestAWaiveFieldIsHeldAtItsCap: a reason of 400 bytes and an owner and a
// ticket of 200 are taken, and one byte more of each is refused, naming the
// flag.
// boundary: maxWaiveReason
// boundary: maxWaiveName
// Risk: a field the waivers file keeps on one line grown without bound, or
// one cut a byte short of its cap.
func TestAWaiveFieldIsHeldAtItsCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		flag string
		most int
		set  func(r *model.WaiveRule, v string)
	}{
		{"--reason", 400, func(r *model.WaiveRule, v string) { r.Reason = v }},
		{"--waiver-owner", 200, func(r *model.WaiveRule, v string) { r.Owner = v }},
		{"--ticket", 200, func(r *model.WaiveRule, v string) { r.Ticket = v }},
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
	got, err := project.Waive(model.Waivers{}, req, waiveRules(), waiveToday, "gragas waive")
	if err != nil || got.Waiver.Rule != "go.errors.1" {
		t.Fatalf("asked by another name: stored %q, %v; want go.errors.1", got.Waiver.Rule, err)
	}
	req.Rule = "go.no.such"
	if got, err := project.Waive(model.Waivers{}, req, waiveRules(), waiveToday, "gragas waive"); err == nil {
		t.Fatalf("a rule the release does not have was stored: %+v", got.Waiver)
	}
}
