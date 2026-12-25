package link_test

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestByFiles holds a rule's own paths and an exemption's files to the rules
// they are of.
func TestByFiles(t *testing.T) {
	reach := func(id model.RuleID) (bool, []string, []string) {
		switch id {
		case "web.paths":
			return true, []string{"web/src/**"}, nil
		case "web.lift":
			return true, nil, []string{"web/gen/**"}
		case "web.gone":
			return false, nil, nil
		}
		return true, nil, nil
	}
	got := link.ByFiles(reach, []link.Entry{{Rules: []model.RuleID{"web.whole", "web.paths", "web.lift", "web.gone"}}})
	want := "[[web.whole] [] []] [[web.paths] [web/src/**] []] [[web.lift] [] [web/gen/**]] "
	var said string
	for _, f := range got {
		said += fmt.Sprintf("[%v %v %v] ", f.Rules, f.Files, f.Exempt)
	}
	if said != want {
		t.Errorf("got %s, want %s", said, want)
	}
}
