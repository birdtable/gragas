package project_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

func TestAWeakerLineIsAskedAboutUntilASkipCoversIt(t *testing.T) {
	t.Parallel()
	const today = "2026-12-01"
	whole := project.WeakLine{Rules: []model.RuleID{"a", "b"}}
	inTwo := project.WeakLine{Rules: []model.RuleID{"a"}, Folders: []string{"web", "api"}}
	for _, tc := range []struct {
		name  string
		line  project.WeakLine
		skips []model.Skip
		open  []model.RuleID
	}{
		{"no skip", whole, nil, []model.RuleID{"a", "b"}},
		{"a standing skip of one rule", whole, []model.Skip{{Rule: "a", Until: "2026-12-01"}}, []model.RuleID{"b"}},
		{"a skip with no end", whole, []model.Skip{{Rule: "a"}, {Rule: "b"}}, nil},
		{"a skip that has ended", whole, []model.Skip{{Rule: "a", Until: "2026-11-30"}}, []model.RuleID{"a", "b"}},
		{"a skip of a folder, for a line of the whole project", whole, []model.Skip{{Rule: "a", In: []string{"web"}}}, []model.RuleID{"a", "b"}},
		{"one of the line's two folders", inTwo, []model.Skip{{Rule: "a", In: []string{"web"}}}, []model.RuleID{"a"}},
		{"both of them", inTwo, []model.Skip{{Rule: "a", In: []string{"web"}}, {Rule: "a", In: []string{"api"}}}, nil},
	} {
		if got := tc.line.Open(tc.skips, today); !slices.Equal(got, tc.open) {
			t.Errorf("%s: open %v, want %v", tc.name, got, tc.open)
		}
	}

	kept, err := whole.Kept([]model.Skip{{Rule: "a"}}, "2027-03-01", "split next", "web-team", today)
	if err != nil || len(kept) != 1 || kept[0].Rule != "b" || kept[0].Until != "2027-03-01" || kept[0].Owner != "web-team" {
		t.Errorf("kept %+v, %v", kept, err)
	}
	// the next run asks nothing, and asks again once the day has passed
	if got := whole.Open(append(kept, model.Skip{Rule: "a"}), "2027-03-01"); len(got) != 0 {
		t.Errorf("on its last day: open %v", got)
	}
	if got := whole.Open(kept, "2027-03-02"); len(got) != 2 {
		t.Errorf("after its last day: open %v", got)
	}
	// a folder kept to a day keeps it: the skip names the other one alone
	open, err := inTwo.Kept([]model.Skip{{Rule: "a", In: []string{"web"}, Until: "2027-01-01"}}, "", "r", "", today)
	if err != nil || len(open) != 1 || !slices.Equal(open[0].In, []string{"api"}) {
		t.Errorf("kept beside a dated folder: %+v, %v", open, err)
	}
	root, err := project.WeakLine{Rules: []model.RuleID{"a"}, Folders: []string{""}}.Kept(nil, "2027-03-01", "r", "o", today)
	if err != nil || len(root) != 1 || root[0].In != nil {
		t.Errorf("a line at the root: %+v, %v", root, err)
	}
	// for good: no day or owner, a reason, and no date asks again
	if _, err := whole.Kept(nil, "", "", "", today); err == nil {
		t.Error("kept for good with no reason")
	}
	for _, reason := range []string{"two report files"} {
		good, err := whole.Kept(nil, "", reason, "nobody", today)
		if err != nil || len(good) != 2 || good[0].Until != "" || good[0].Owner != "" || good[0].Reason != reason {
			t.Errorf("for good with %q: %+v, %v", reason, good, err)
		}
		if got := whole.Open(good, "2099-01-01"); len(got) != 0 {
			t.Errorf("for good, years on: open %v", got)
		}
		if got := whole.KeptTo(good, today); got != "" {
			t.Errorf("for good: kept to %q", got)
		}
	}
	two := []model.Skip{{Rule: "a", Until: "2027-05-01"}, {Rule: "a", Until: "2027-01-01"}, {Rule: "b", Until: "2027-03-01"}}
	if got := whole.KeptTo(two, today); got != "2027-03-01" {
		t.Errorf("kept to %q, want the first day a rule opens", got)
	}
	var refused *project.WaiveRefused
	if _, err := whole.Kept(nil, "2026-11-30", "r", "o", today); !errors.As(err, &refused) {
		t.Errorf("a day that has passed: %v", err)
	}
}
