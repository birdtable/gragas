package root

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// listing sets the names list of pw's run to one that holds list.
func (pw *planWorld) listing(list string) *planWorld {
	pw.names = filepath.Join(testenv.TempDir(pw.t), "names")
	pw.w.SeedOutside(pw.names, list)
	return pw
}

// all is every word pw's run said to a person.
func (pw *planWorld) all() string {
	out := slices.Concat(pw.w.Said, pw.w.Asked, pw.diag.Said)
	for _, sc := range pw.w.Shown {
		out = append(out, said(sc))
	}
	return strings.Join(out, "\n")
}

// TestAYesUnderANamesListWritesTheSame: with a list that hides a part of a
// path the question is asked and a yes writes the bytes, the history line and
// the journal's intent of a run with no list; the path is said masked.
//
// Risk: the plan a person agrees to depends on their names list. Planted: the
// form's plan given the masked paths.
func TestAYesUnderANamesListWritesTheSame(t *testing.T) {
	t.Parallel()
	ran := func(list string) (*planWorld, string) {
		pw := newPlanWorld(t, "y")
		if list != "" {
			pw.listing(list)
		}
		if code := pw.run(false, true); code != exit.Done || len(pw.w.Asked) != 1 {
			t.Fatalf("list %q: exit %d, asked %q\n%s", list, code, pw.w.Asked, pw.all())
		}
		return pw, pw.file("rules/a.yaml") + pw.file("history.jsonl") + string(pw.runs()["run-1"].Extra)
	}
	_, want := ran("")
	for list, says := range map[string]string{"^rules$\n": "replace <name>/a.yaml", "zorbquux\n": "replace rules/a.yaml"} {
		pw, got := ran(list)
		if got != want {
			t.Errorf("list %q: the run left %q, want %q", list, got, want)
		}
		if all := pw.all(); !strings.Contains(all, says) {
			t.Errorf("list %q: %q is not said:\n%s", list, says, all)
		}
	}
}

// TestANamesListThatCannotBeReadDrawsNoPlan: the run ends not ready on the
// list alone, asked or not and given --apply, and writes nothing.
//
// Risk: a plan drawn unmasked, or applied and then not said. Planted: the
// error of the list dropped.
func TestANamesListThatCannotBeReadDrawsNoPlan(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ apply, ask bool }{"shown": {}, "asked": {ask: true}, "applied": {apply: true}} {
		pw := newPlanWorld(t, "y").listing("(\n")
		code := pw.run(c.apply, c.ask)
		if code != codeOf(model.NotReady) || len(pw.w.Asked) != 0 || !strings.Contains(pw.closing().What(), "the names file") {
			t.Errorf("%s: exit %d, asked %q, closing %q", name, code, pw.w.Asked, pw.closing().What())
		}
		if all := pw.all(); strings.Contains(all, "rule a") || strings.Contains(all, "a.yaml") {
			t.Errorf("%s: the plan is drawn:\n%s", name, all)
		}
		if pw.file("rules/a.yaml") != "status: active\n" || len(pw.runs()) != 0 {
			t.Errorf("%s: the run wrote %q, journal %v", name, pw.file("rules/a.yaml"), pw.runs())
		}
	}
}

// TestAFaultsCauseHidesAListedName: each line of why a run failed is masked on
// its own.
//
// Risk: the error behind a failed run names what the list hides. Planted:
// Fault without the mask.
func TestAFaultsCauseHidesAListedName(t *testing.T) {
	t.Parallel()
	pw := newPlanWorld(t).listing(endingsList)
	s := &session{p: Process{World: pw.w.Ports(), Diagnostics: pw.diag.Ports().Terminal}, rec: &recorder{}}
	s.p.Config.NamesFile = pw.names
	planHost{s}.Fault(errors.Join(errors.New("open zorbquux"), errors.New("no space is left")))
	if want := []string{"error: <name>", "       no space is left"}; !slices.Equal(pw.diag.Said, want) {
		t.Errorf("said %q, want %q", pw.diag.Said, want)
	}
	s.p.Config.NamesFile = pw.listing("(\n").names
	pw.diag.Said = nil
	planHost{s}.Fault(errors.New("open zorbquux"))
	if got := strings.Join(pw.diag.Said, "\n"); strings.Contains(got, "zorbquux") || !strings.Contains(got, "not shown: the names list") {
		t.Errorf("under a list that cannot be read: said %q", got)
	}
}
