package root

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheDocumentSaysOfEachToolNotRunWhatItsNoteSays: one entry a tool not
// run, its reason the note's words after the tool's name, masked where they
// hold a listed name, and no entry when the list cannot be read. Risk: a program reading
// --json told a tool was left out and never why, or handed a listed name.
func TestTheDocumentSaysOfEachToolNotRunWhatItsNoteSays(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	got := coreapi.Proved{Unserved: []string{"lint-a", "lint-b", "lint-c"}, Unversioned: []string{"lint-b"},
		Missing: map[string]string{"lint-c": "lint-c is not found; tried " + name}}
	for what, c := range map[string]struct {
		list    string
		entries int
	}{"a list": {endingsList, 3}, "a list that cannot be read": {"(\n", 0}} {
		j := newJournal(t, nil, "check")
		j.sc.out.SeedOutside("/names", c.list)
		j.p.Config.NamesFile = "/names"
		j.p.Config.Settings.Sandbox = "netblock"
		s := &session{p: j.p}
		said := s.notRun(got)
		if len(said) != c.entries {
			t.Fatalf("%s: %+v, want %d entries", what, said, c.entries)
		}
		notes := s.unserved(got)
		for i, u := range said {
			note := notes[i].(model.Note).Text
			// a hashed list hides the whole sentence that holds a name
			if strings.Contains(note, name) {
				note = u.Tool + ": <name>"
			}
			if u.Tool != got.Unserved[i] || u.Tool+": "+u.Reason != note {
				t.Errorf("%s: entry %+v is not the note %q", what, u, note)
			}
		}
		// With the block set, the tool it kept from its version has the way out.
		for _, u := range said {
			if u.Tool == "lint-b" && !strings.Contains(u.Reason, "sandbox set to none") {
				t.Errorf("%s: %q names no way out", what, u.Reason)
			}
		}
		if slices.ContainsFunc(said, func(u coreapi.ProofUnrun) bool { return strings.Contains(u.Reason, name) }) {
			t.Errorf("%s: a listed name is in %+v", what, said)
		}
	}
}
