package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestWhyNoToolCanJudgeIsSaidMaskedAndEscaped: the text a rulebook gives shows no
// login and no control character wherever it is said, and in a project no listed
// name, which a rulebook's own explain has no list to hide.
//
// Risk: one of the four places hands the text on as it was read.
func TestWhyNoToolCanJudgeIsSaidMaskedAndEscaped(t *testing.T) {
	t.Parallel()
	const name, login = "zorbquux", "zq12pw"
	text := "ask " + name + " at https://someone:" + login + "@example.com/x \x1b[2J first"
	names, err := format.ParseNames([]byte(name + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for place, c := range map[string]struct {
		inProject bool
		said      func() string
	}{
		"status": {true, func() string {
			s := model.ProjectStatus{Groups: []model.StatusGroup{{Rules: []model.StatusRule{{NoTool: text}}}}}
			return maskedStatus(s, names).Groups[0].Rules[0].NoTool
		}},
		"explain in a project": {true, func() string {
			return maskedExplained(model.ProjectExplained{Says: &model.RuleText{NoTool: text}}, names).Says.NoTool
		}},
		"check --list": {true, func() string {
			return MaskedProject(model.ProjectCheck{Names: names, Listed: []model.ListedRule{{NoTool: text}}}).Listed[0].NoTool
		}},
		"explain of a rulebook": {false, func() string {
			return explainedSaid(model.Explained{Rules: []model.ExplainedRule{{NoTool: text}}}).Rules[0].NoTool
		}},
	} {
		got := c.said()
		if got == "" || strings.Contains(got, login) {
			t.Errorf("%s: the login is said, or nothing is: %q", place, got)
		}
		if c.inProject && strings.Contains(got, name) {
			t.Errorf("%s: the listed name is said: %q", place, got)
		}
		if strings.ContainsRune(got, '\x1b') || !strings.Contains(got, "[2J") {
			t.Errorf("%s: the control character is not escaped: %q", place, got)
		}
	}
}
