package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestCheckWithNoWordsIsNotReady: with a words file that is refused, or none,
// a project whose own check is not wired ends not ready and is told why.
// Risk: the run ends done with the check never looked at.
func TestCheckWithNoWordsIsNotReady(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		".husky/pre-commit": "echo ok\n", "package.json": `{"scripts":{"authz":"node authz.js"}}`,
		checksFile: jsonLine(`{"format":1,"checks":[{"rule":"go.errors.2","command":"npm run authz","wired":{"file":".husky/pre-commit"}}]}`),
	}
	refused := coreapi.CIWordsFile + " could not be read"
	for name, c := range map[string]struct {
		words project.Words
		says  string
	}{
		"refused": {project.Words{Refused: refused}, refused},
		"none":    {project.Words{}, project.Words{}.Missing()},
	} {
		w, l := projectOf(t, goRules(rule("go.errors.2", "active", "vet", "unread")), files, "go")
		l.Records.Checks = &model.HeldChecks{Format: 1, Checks: []model.HeldCheck{{Rule: "go.errors.2", Command: "npm run authz", Wired: model.HeldWired{File: ".husky/pre-commit"}}}}
		a := asked()
		a.Files = coreapi.ProjectNames{Checks: checksFile}
		check := func() model.ProjectCheck {
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			return got
		}
		if got := check(); len(ofKind(got, model.GateProjectCheckMissing)) != 1 {
			t.Fatalf("%s: with the words the findings are %+v", name, got.Findings)
		}
		a.Readers.Words = coreapi.WordsOf(c.words)
		got := check()
		row := false
		for _, n := range got.NotChecked {
			row = row || n.Contract && n.Tool != "" && c.says != "" && strings.Contains(n.Msg, c.says)
		}
		if !row || got.Word() != model.NotReady {
			t.Errorf("%s: ended %q with %+v", name, got.Word(), got.NotChecked)
		}
	}
}

// TestCheckFindsAFlagPassedUnderAProgramsEnding: a hook line that runs a tool
// by its file name with an ending, and passes it an ignore list, is a finding.
// Risk: the endings are not handed to the reading of the project's files.
func TestCheckFindsAFlagPassedUnderAProgramsEnding(t *testing.T) {
	t.Parallel()
	ends := coreapi.ShippedWords().ProgramEnds()
	if len(ends) == 0 {
		t.Fatal("the words file lists no program_ends")
	}
	files := map[string]string{".githooks/pre-push": "task" + ends[0] + " -i x\n", "a.go": "package p\n"}
	w, l := projectOf(t, repoRulesOfGo(), files, "go")
	a := tracked(t, w, l, files)
	a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
	a.Readers.Rows[1].IgnoreFlags = []string{"-i"}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	var passes []string
	for _, f := range got.Findings {
		if strings.Contains(f.Msg, "passes -i") {
			passes = append(passes, f.Msg)
		}
	}
	if len(passes) != 1 {
		t.Errorf("findings %q of %+v", passes, got.Findings)
	}
}
