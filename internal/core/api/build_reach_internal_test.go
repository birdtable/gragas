package coreapi

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestByFiles holds a rule's own paths and an exemption's files to the rules
// they are of.
func TestByFiles(t *testing.T) {
	t.Parallel()
	rules := map[model.RuleID]model.Rule{
		"web.whole": {ID: "web.whole"},
		"web.paths": {ID: "web.paths", Scope: &model.RuleScope{Paths: []string{"web/src/**"}}},
		"web.lift":  {ID: "web.lift", Exemptions: []model.Exemption{{Paths: []string{"web/gen/**"}}}},
		"other.out": {ID: "other.out"},
	}
	reach := reachOf(project.Scope{Parts: []string{"web"}}, rules)
	got := link.ByFiles(reach, []link.Entry{{Rules: []model.RuleID{"web.whole", "web.paths", "web.lift", "other.out"}}})
	want := "[[web.whole] [] []] [[web.paths] [web/src/**] []] [[web.lift] [] [web/gen/**]] "
	var said string
	for _, f := range got {
		said += fmt.Sprintf("[%v %v %v] ", f.Rules, f.Files, f.Exempt)
	}
	if said != want {
		t.Errorf("got %s, want %s", said, want)
	}
}
