package coreapi

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestNoAnswerOfAProjectSaysALogin: explain, tools and status in a project say
// no login in what was typed, in a file or a folder of the project or in a
// plugin's words, with a names list and with none. A path that holds one is
// hidden whole, and the answer the mask was given stays as it was.
//
// Risk: a password in an answer that is no finding.
func TestNoAnswerOfAProjectSaysALogin(t *testing.T) {
	t.Parallel()
	list, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, names := range map[string]*format.Names{"with no list": nil, "with a list": list} {
		value := loginIn
		told := model.Told{Value: &value, Reason: loginIn}
		seen := []model.ObservedEntry{{Tool: loginIn, Key: loginIn, Text: loginIn}}
		explained := model.ProjectExplained{Asked: loginIn, Release: loginIn, Observations: seen,
			NotRead: []model.NotRead{{Tool: loginIn, Why: loginIn}},
			Says:    &model.RuleText{NoPair: loginIn, Pair: &model.RulePair{Installed: loginIn}}}
		tools := model.ProjectTools{Release: loginIn, Tools: []model.ProjectTool{{Tool: loginIn, Unknown: loginIn, Files: []string{loginIn}, Observations: seen}}}
		status := model.ProjectStatus{Pin: loginIn, Rulebook: loginIn, Release: told, Parts: []string{loginIn}, Kinds: []string{loginIn},
			Tools: []model.StatusTool{{Name: loginIn, Tested: []string{loginIn}, Found: told}}, LastFetch: told,
			Warnings: []model.StatusWarning{{Msg: loginIn}}, NotChecked: []string{loginIn}}

		e, s := maskedExplained(explained, names), maskedStatus(status, names)
		saidTools := maskedTools(tools, names)
		for what, said := range map[string]string{
			"explain": fmt.Sprintf("%+v %+v %+v", e, *e.Says, *e.Says.Pair),
			"tools":   fmt.Sprintf("%+v", saidTools),
			"status":  fmt.Sprintf("%+v %s %s %s", s, *s.Release.Value, *s.LastFetch.Value, *s.Tools[0].Found.Value),
		} {
			if strings.Contains(said, "zq12pw") || strings.Contains(said, "someone") {
				t.Errorf("%s: %s says the login:\n%s", name, what, said)
			}
		}
		if e.Says.Pair.Installed != loginNotShown || saidTools.Tools[0].Files[0] != loginNotShown {
			t.Errorf("%s: a path is said %q and %q", name, e.Says.Pair.Installed, saidTools.Tools[0].Files[0])
		}
		if want := "read " + loginNotShown + " now"; e.Asked != want || s.NotChecked[0] != want {
			t.Errorf("%s: a sentence is said %q and %q, want %q", name, e.Asked, s.NotChecked[0], want)
		}
		if explained.Says.Pair.Installed != loginIn || tools.Tools[0].Files[0] != loginIn || status.NotChecked[0] != loginIn || value != loginIn {
			t.Errorf("%s: the answer the mask was given changed", name)
		}
	}
}
