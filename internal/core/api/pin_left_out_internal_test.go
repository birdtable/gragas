package coreapi

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestABuildIsHandedWhatThePinsSkipsLeaveOut holds left_out to the lines of
// skip: the rule by its id, folders from the repository's root, and no line
// whose day has passed.
func TestABuildIsHandedWhatThePinsSkipsLeaveOut(t *testing.T) {
	t.Parallel()
	book := model.Book{Rules: []model.Rule{{ID: "go.whole"}, {ID: "go.folder", Aliases: []model.RuleID{"go.old-name"}}, {ID: "go.ended"}}}
	skips := []model.Skip{
		{Rule: "go.whole"},
		{Rule: "go.old-name", In: []string{"z", "a"}, Until: "2027-01-02", Reason: "r", Owner: "o"},
		{Rule: "go.ended", Until: "2026-12-31", Reason: "r", Owner: "o"},
		{Rule: "go.not-in-the-book"},
	}
	for _, c := range []struct {
		name, folder, day string
		want              []plugin.RuleLeftOut
	}{
		{"at the root", "", "2027-01-02", []plugin.RuleLeftOut{
			{Rule: "go.folder", Folders: []string{"a", "z"}, Until: "2027-01-02"},
			{Rule: "go.whole", Folders: []string{}},
		}},
		{"a pin below the root", "svc", "2027-01-01", []plugin.RuleLeftOut{
			{Rule: "go.folder", Folders: []string{"svc/a", "svc/z"}, Until: "2027-01-02"},
			{Rule: "go.whole", Folders: []string{}},
		}},
		{"past the day", "", "2027-01-03", []plugin.RuleLeftOut{{Rule: "go.whole", Folders: []string{}}}},
		{"no day", "", "", []plugin.RuleLeftOut{{Rule: "go.whole", Folders: []string{}}}},
	} {
		if got := pinLeftOut(book, c.folder, nil, skips, c.day); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: left out %+v, want %+v", c.name, got, c.want)
		}
	}
}

// TestCompareIsHandedNoRuleASkipLeavesOut holds the packages compare gets to
// left_out, which its request has no member for.
func TestCompareIsHandedNoRuleASkipLeavesOut(t *testing.T) {
	t.Parallel()
	entry := func(key string, rules ...string) plugin.BuildEntry {
		return plugin.BuildEntry{Key: key, Rules: rules}
	}
	all := []plugin.BuildEntry{entry("whole", "go.whole"), entry("folder", "go.folder"), entry("shared", "go.whole", "go.kept")}
	got := withoutLeftOut([]plugin.BuildPackage{
		{Folder: "", Entries: all},
		{Folder: "old", Entries: all},
		{Folder: "old/deeper", Entries: all},
		{Folder: "older", Entries: all},
	}, []plugin.RuleLeftOut{{Rule: "go.whole", Folders: []string{}}, {Rule: "go.folder", Folders: []string{"old"}}})
	on, off := []plugin.BuildEntry{entry("folder", "go.folder"), entry("shared", "go.kept")}, []plugin.BuildEntry{entry("shared", "go.kept")}
	want := []plugin.BuildPackage{{Folder: "", Entries: on}, {Folder: "old", Entries: off}, {Folder: "old/deeper", Entries: off}, {Folder: "older", Entries: on}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("compare is handed %+v, want %+v", got, want)
	}
	if len(all) != 3 || len(all[2].Rules) != 2 {
		t.Errorf("the packages handed in were changed: %+v", all)
	}
}

// TestARuleNoLineOfTakeNamesIsLeftOutOfTheBuild: with a take, a build holds the
// rules a line names, by id or subject, in any folder, and no other.
func TestARuleNoLineOfTakeNamesIsLeftOutOfTheBuild(t *testing.T) {
	t.Parallel()
	of := []model.RuleTag{{Dimension: model.SubjectDimension, Tag: "subject.errors"}}
	book := model.Book{Rules: []model.Rule{{ID: "go.named"}, {ID: "go.other"}, {ID: "go.subject", Tags: of}}}
	take := []model.Take{{Rule: "go.named", In: []string{"cmd"}}, {Subject: "errors"}}
	skips := []model.Skip{{Rule: "go.other", In: []string{"a"}, Reason: "r"}}
	want := []plugin.RuleLeftOut{{Rule: "go.other", Folders: []string{}}}
	if got := pinLeftOut(book, "svc", take, skips, "2027-01-01"); !reflect.DeepEqual(got, want) {
		t.Errorf("left out %+v, want %+v", got, want)
	}
}
