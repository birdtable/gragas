package coreapi

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestARuleReachesAProjectInAFolderAsCheckExplainAndFactsSayIt. Risk: the
// three count a rule's globs from different folders, so one of them holds a
// file another says is free.
func TestARuleReachesAProjectInAFolderAsCheckExplainAndFactsSayIt(t *testing.T) {
	t.Parallel()
	rule := model.Rule{
		ID: "a.b.1", Status: model.Active,
		Scope:      &model.RuleScope{Paths: []string{"src/**"}},
		Exemptions: []model.Exemption{{Paths: []string{"src/gen/**"}, Reason: "made by a tool"}},
	}
	declared := project.Scope{Parts: []string{"a"}}
	row := project.IndexRow{ID: "a.b.1", Scope: rule.Scope.Paths, Exemptions: []project.IndexExemption{{Paths: rule.Exemptions[0].Paths}}}
	u := unit{dir: "svc", scope: declared, root: "svc", files: []string{"svc/src/a.go"}}
	verdict := unitVerdicts(model.Book{Rules: []model.Rule{rule}}, []unit{u})
	rows := project.Answered([]model.Rule{rule}, "svc", []project.Package{{ID: 1, Path: "."}},
		func([]string) project.Scope { return declared },
		project.Rows{Files: []project.FileRow{{Path: "src/a.go"}, {Path: "src/gen/b.go"}, {Path: "docs/c.md"}}}, folderGlob)
	of := map[string][]string{}
	for _, f := range rows.GlobFiles {
		of[f.Glob] = append(of[f.Glob], f.Path)
	}

	for file, want := range map[string]audit.Unit{"svc/src/a.go": audit.UnitJudged, "svc/src/gen/b.go": audit.UnitLifted, "svc/docs/c.md": audit.UnitOutside} {
		if got := verdict("a.b.1", file); got != want {
			t.Errorf("check, %s: %v, want %v", file, got, want)
		}
		if got := appliesTo(declared, row, "svc", file); got != (want == audit.UnitJudged) {
			t.Errorf("explain, %s: applies %v", file, got)
		}
	}
	if !u.holds(declared.Applies(rule)) {
		t.Error("check asks no config to hold a rule of the project's own files")
	}
	if !slices.Equal(of["src/**"], []string{"src/a.go", "src/gen/b.go"}) || !slices.Equal(of["src/gen/**"], []string{"src/gen/b.go"}) {
		t.Errorf("facts: %v", of)
	}
}
