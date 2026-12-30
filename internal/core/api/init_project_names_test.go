package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestProjectInitSaysNoListedNameOfTheWithdrawnList: a withdrawal's reason, a
// successor, the fault of a malformed list, the rulebook's name and a newer
// list are each said with <name> where the listed name stood, on the word init
// ends on, and fetch says a newer list so too. Risk: the unsigned list's word
// reaches the screen.
func TestProjectInitSaysNoListedNameOfTheWithdrawnList(t *testing.T) {
	t.Parallel()
	const successor = listOf080 + "archived:\n  successor: https://example.com/next.git\n  date: 2026-12-02\n"
	for where, c := range map[string]struct {
		list, name string
		word       model.Word
	}{
		"a reason":         {listOf090, "refuses", model.Refused},
		"a successor":      {successor, "next", model.Done},
		"a malformed list": {"format: 1\nwithdrawn: 3\n", "fixture-parent", model.Refused},
		"the rulebook":     {successor, "fixture-parent", model.Done},
		"a newer list":     {"format: 2\nwithdrawn: []\n", "engine", model.NotReady},
	} {
		w, root, f := projectInitWorld(t, followed(t))
		w.CommitTip(bookFrom, "withdrawn.json", jsonLine(c.list))
		w.SeedOutside("/names", c.name+"\n")
		f.NamesFile = "/names"
		out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		said := sectionLines(out.Plan, "warning") + fmt.Sprint(out.Cause)
		if out.Refusal != nil {
			said += out.Refusal.Observed() + strings.Join(out.Refusal.Steps(), " ")
		}
		if out.Cause != nil {
			said += allSaid(out.Cause)
		}
		if out.Word != c.word || strings.Contains(said, c.name) || !strings.Contains(said, "<name>") {
			t.Errorf("%s: %s says %q", where, out.Word, said)
		}
	}
	w := pinnedWorld(t, "format: 2\nwithdrawn: []\n")
	w.SeedOutside("/names", "engine\n")
	_, err := coreapi.FetchAt(t.Context(), w.Ports(), fetchRepo, pinFile, coreapi.FetchAsk{State: stateFile, NamesFile: "/names"})
	if said := allSaid(err); strings.Contains(said, "engine") || !strings.Contains(said, "<name>") || !strings.Contains(said, "not ready") {
		t.Errorf("fetch: %q", said)
	}
}
