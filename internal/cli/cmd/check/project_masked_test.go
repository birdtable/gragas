package check_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// hides stands for a run's names list: it hides one word.
type hides string

func (h hides) Mask(s string) string { return strings.ReplaceAll(s, string(h), "[hidden]") }

// TestTheProjectListingSaysNoListedName: the listing and the closing line of
// check below a pin say a finding's file and words and a tool's name masked.
//
// Risk: the screen reads the run's result. Planted: runProject without the
// masked copy.
func TestTheProjectListingSaysNoListedName(t *testing.T) {
	t.Parallel()
	const name = "quuxzorb"
	s := inProject(model.ProjectCheck{
		Findings:   []model.GateFinding{{Kind: model.GateExemption, File: name + ".yaml", Entity: name, Msg: "m " + name}},
		NotChecked: []model.NotChecked{{Tool: name, Bindings: 1, Msg: "n " + name}},
		Names:      hides(name),
	})
	runCheck(t, s)
	e := *s.ended
	if said := sprint(e.Lead) + e.What; strings.Contains(said, name) || !strings.Contains(said, "[hidden]") {
		t.Errorf("the run says %s", said)
	}
}
