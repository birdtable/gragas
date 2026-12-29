package coreapi_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

func TestAFileSetIsHeldToTheTrackedFilesOfTheCheck(t *testing.T) {
	t.Parallel()
	a := trackedAudit(t, map[string]string{"app/pkg/a/README.md": "a", "app/pkg/b/b.txt": "b"}, nil)
	a.Folder = "app"
	a.Sets = []model.FolderSet{
		{Rule: "base.r", In: "pkg/*", Holds: []string{"README.md"}},
		{Rule: "base.r", In: "none/*", Holds: []string{"README.md"}},
	}
	got := coreapi.CheckRepo(context.Background(), a)
	var files, notes []string
	for _, f := range got.Findings {
		if f.Key == "layout" {
			files = append(files, f.File)
		}
	}
	for _, n := range got.NotChecked {
		notes = append(notes, n.String())
	}
	if !slices.Equal(files, []string{"app/pkg/b"}) {
		t.Errorf("the findings are on %q", files)
	}
	if !slices.ContainsFunc(notes, func(s string) bool { return strings.Contains(s, "the set of none/* held nothing") }) {
		t.Errorf("a set that held nothing is not said: %q", notes)
	}
	counted := []model.FileSetRow{{Rule: "base.r", In: "pkg/*", Folders: 2}, {Rule: "base.r", In: "none/*"}}
	if !slices.Equal(got.FileSets, counted) {
		t.Errorf("the sets are listed as %+v", got.FileSets)
	}
	a.NoGit = true
	got = coreapi.CheckRepo(context.Background(), a)
	if !slices.ContainsFunc(got.NotChecked, func(n coreapi.ConfigNotChecked) bool { return strings.Contains(n.Tool, "layout") }) || len(got.Findings) != 0 {
		t.Errorf("with no git the sets are not said as not checked: %+v", got)
	}
}

// layoutRule is the go rules with one rule that binds gragas layout to value.
func layoutRule(value string) []model.Rule {
	r := rule("go.errors.1", "active", "gragas", "layout")
	if err := json.Unmarshal([]byte(value), &r.Bindings[0].Value); err != nil {
		panic(err)
	}
	return goRules(r)
}

func TestAProjectCheckHoldsTheBooksSetsAndTheProjectsOwn(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.go": "package p\n", "pkg/a/README.md": "a", "pkg/b/b.txt": "b"}
	w, l := projectOf(t, layoutRule(`[{"in":"pkg/*","holds":["README.md"]}]`), files, "go")
	l.Records.Layout = &model.ProjectLayout{Format: 1, Sets: []model.FolderSet{
		{Rule: "go.errors.1", In: "pkg/*", Holds: []string{"b.txt"}},
		{Rule: "go.errors.9", In: "pkg/*", Holds: []string{"x"}},
	}}
	got, err := checkIn(t, w, l, tracked(t, w, l, files))
	if err != nil {
		t.Fatal(err)
	}
	var on, notes []string
	for _, f := range got.Findings {
		on = append(on, f.Entity+": "+f.Msg)
	}
	for _, n := range got.NotChecked {
		notes = append(notes, n.Msg)
	}
	if len(on) != 2 || !strings.HasPrefix(on[0], "pkg/") || !strings.HasPrefix(on[1], "pkg/") {
		t.Errorf("want a finding for the book's set and one for the project's: %q", on)
	}
	if !slices.ContainsFunc(notes, func(s string) bool { return strings.Contains(s, "go.errors.9") }) {
		t.Errorf("a rule not in force is not said: %q", notes)
	}
}

func TestARuleWithNoFileSetIsLeftToTheProjectsOwnCheck(t *testing.T) {
	t.Parallel()
	for claim, c := range map[string]struct {
		rules []model.Rule
		want  model.HeldState
	}{
		"a rule with no set is left to it":      {goRules(rule("go.errors.1", "active", "gragas", "layout")), model.HeldIsWired},
		"a rule with a set is gragas's to hold": {layoutRule(`[{"in":"pkg/*","holds":["README.md"]}]`), model.HeldIsNoEffect},
	} {
		files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "sh run.sh\n"}
		w, l := projectOf(t, c.rules, files, "go")
		l.Records.Checks = &model.HeldChecks{Format: 1, Checks: []model.HeldCheck{{Rule: "go.errors.1", Command: "sh run.sh", Wired: model.HeldWired{File: ".husky/pre-push"}}}}
		got, err := checkIn(t, w, l, tracked(t, w, l, files))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.ProjectChecks) != 1 || got.ProjectChecks[0].State != c.want {
			t.Errorf("%s: %+v", claim, got.ProjectChecks)
		}
	}
}
