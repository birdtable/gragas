package check_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// weaker is one finding of the project check, of the first kind.
func weaker() model.GateFinding {
	return model.GateFinding{Kind: model.GateToolConfig, Entity: "rule:go.errors.1", Msg: "examplelint holds errcheck weaker than the rule", Fix: "set errcheck to error"}
}

// inProject is a session below a pin, with what the project check answers.
func inProject(p model.ProjectCheck) inBook {
	s := newInBook()
	s.pinned = true
	s.project = p
	return s
}

// asked says which of the three checks a run reached.
func asked(s inBook) (project, rulebook bool) { return *s.projectAsked, *s.asked }

func TestCheckBelowAPinIsTheProjectCheck(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{})
	runCheck(t, s)
	if project, rulebook := asked(s); !project || rulebook {
		t.Errorf("reached project %t, rulebook %t; want only the project check", project, rulebook)
	}
}

// TestCheckInAFolderWithItsOwnRulebookIsTheGate: a pin above does not win
// over the folder's own rulebook.yaml.
func TestCheckInAFolderWithItsOwnRulebookIsTheGate(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{})
	s.here = true
	runCheck(t, s)
	if project, rulebook := asked(s); project || !rulebook {
		t.Errorf("reached project %t, rulebook %t; want only the rulebook's gate", project, rulebook)
	}
}

// TestCheckAtARootWithAPinAndABookBelowIsTheProjectCheck: the folder holds no
// rulebook.yaml of its own, so a book below (one, or two as gragas's fixtures
// make) never makes the answer of the rulebook's check the project's.
func TestCheckAtARootWithAPinAndABookBelowIsTheProjectCheck(t *testing.T) {
	t.Parallel()
	for name, err := range map[string]error{"one book below": nil, "two books below": coreapi.ErrTwoBooks} {
		s := inProject(model.ProjectCheck{})
		s.err = err
		runCheck(t, s)
		if project, rulebook := asked(s); !project || rulebook {
			t.Errorf("%s: reached project %t, rulebook %t; want only the project check", name, project, rulebook)
		}
	}
}

// TestCheckWithNoPinIsTheRulebooksOrRefused: branch c, one book below is the
// rulebook's gate, and none is refused once the rulebook's was asked.
func TestCheckWithNoPinIsTheRulebooksOrRefused(t *testing.T) {
	t.Parallel()
	s := newInBook() // one book below: CheckRulebook answers
	runCheck(t, s)
	if project, rulebook := asked(s); project || !rulebook {
		t.Errorf("one book: reached project %t, rulebook %t; want only the rulebook's gate", project, rulebook)
	}
	s = newInBook()
	s.err = coreapi.ErrNoBook
	runCheck(t, s)
	if project, rulebook := asked(s); project || !rulebook || s.ended.Word != model.Refused {
		t.Errorf("no book: reached project %t, rulebook %t, ended %+v; want refused after the rulebook's was asked", project, rulebook, *s.ended)
	}
}

func TestCheckProjectWithAToolNotCheckedIsNotReady(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{NotChecked: []model.NotChecked{{Tool: "examplelint", Bindings: 36, Msg: "the pinned linter was not found"}}})
	runCheck(t, s, "--fail-on", "tool-config")
	e := *s.ended
	if e.Word != model.NotReady || !strings.Contains(e.What, "examplelint: 36 bindings not judged") || e.Next == "" {
		t.Errorf("ended %+v; want not ready naming the tool and its count, and the next line", e)
	}
}

func TestCheckProjectWithFindingsAndAToolNotChecked(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{Findings: []model.GateFinding{weaker()},
		NotChecked: []model.NotChecked{{Tool: "examplelint", Bindings: 2, Msg: "unread"}}})
	runCheck(t, s, "--fail-on", "tool-config")
	e := *s.ended
	if e.Word != model.NotReady || !strings.Contains(e.What, "1 finding") || !strings.Contains(e.What, "examplelint: 2 bindings") {
		t.Errorf("ended %+v; want not ready, with the findings counted and the tool named", e)
	}
	if text := strings.Join(strings.Fields(sprint(e.Lead)), " "); !strings.Contains(text, "Findings") || !strings.Contains(text, "Not checked") {
		t.Errorf("the listing holds %s; want the findings and the tools both", text)
	}
}

func TestCheckProjectWithARowAndNoToolBehindItIsDone(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{NotChecked: []model.NotChecked{{Msg: "names: no list named"}}})
	runCheck(t, s)
	if e := *s.ended; e.Word != model.Done {
		t.Errorf("ended %+v; want done: no tool is behind the row", e)
	}
}

// TestCheckWithTheCILinesWordsEndsFindings: the flags of the CI line init
// prints, which coreapi's wiring test pins, end check on findings when an
// installed file differs.
func TestCheckWithTheCILinesWordsEndsFindings(t *testing.T) {
	t.Parallel()
	words := []string{"--fail-on", string(model.GateUpgradeOwed), "--fail-on", string(model.GateInstalledFileDiffers)}
	s := inProject(model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateInstalledFileDiffers, Entity: "file:a.json", Msg: "edited"}}})
	runCheck(t, s, words...)
	if e := *s.ended; e.Word != model.Findings {
		t.Errorf("check %q ended %+v, want findings", words, e)
	}
}

// TestTheProjectEndingTable: the same findings with and without --fail-on, a
// kind that is not of the set, an empty value, and the pin that cannot be read.
func TestTheProjectEndingTable(t *testing.T) {
	t.Parallel()
	found := model.ProjectCheck{Findings: []model.GateFinding{weaker()}}
	notReady := errors.Join(coreapi.ErrNotReady, errors.New(".gragas/pin.json:1: the pin is refused"))
	for _, c := range []struct {
		name string
		p    model.ProjectCheck
		err  error
		args []string
		want model.Word
		asks bool // whether the project check was asked: a usage error asks nothing
	}{
		{"findings, no flag", found, nil, nil, model.Done, true},
		{"findings, flag names their kind", found, nil, []string{"--fail-on", "tool-config"}, model.Findings, true},
		{"findings, flag names another kind", found, nil, []string{"--fail-on", "exemption"}, model.Done, true},
		{"findings, two kinds with a comma", found, nil, []string{"--fail-on", "exemption,tool-config"}, model.Findings, true},
		{"a kind that is not of the set", found, nil, []string{"--fail-on", "style"}, model.Usage, false},
		{"an empty value", found, nil, []string{"--fail-on", ""}, model.Usage, false},
		{"the pin cannot be read", model.ProjectCheck{}, notReady, nil, model.NotReady, true},
		{"a clean run with the flag", model.ProjectCheck{}, nil, []string{"--fail-on", "tool-config"}, model.Done, true},
	} {
		s := inProject(c.p)
		s.projectErr = c.err
		runCheck(t, s, c.args...)
		if got := s.ended.Word; got != c.want || *s.projectAsked != c.asks {
			t.Errorf("%s: ended %q (project asked %t); want %q (asked %t)", c.name, got, *s.projectAsked, c.want, c.asks)
		}
	}
}

// TestTheProjectDocumentHoldsTheFindingsTheirKindsAndTheRowsNotChecked: under
// --json the run hands the root one document with the words of the closing
// word, the findings in the order given, and what was not checked. The root
// writes it; its text is compared where it is written (internal/cli/root).
func TestTheProjectDocumentHoldsTheFindingsTheirKindsAndTheRowsNotChecked(t *testing.T) {
	t.Parallel()
	p := model.ProjectCheck{
		Findings: []model.GateFinding{weaker(), {Kind: model.GateExemption, Entity: "gate/exemptions.yaml:4", Msg: "the row expired on 2026-10-01"}},
		Exempt:   []string{"arch.ports.24 is exempt until 2026-12-31"},
		NotChecked: []model.NotChecked{{Tool: "examplelint", Bindings: 36, Msg: "the pinned linter was not found"},
			{Msg: "names: no list named"}},
	}
	s := inProject(p)
	s.json = true
	runCheck(t, s, "--fail-on", "exemption")
	want := coreapi.ProjectDoc{Schema: coreapi.CheckSchema, Contract: model.ContractVersion, Command: "check", Word: "not ready",
		Findings: p.Findings, Exempt: p.Exempt, NotChecked: p.NotChecked}
	if got, ok := (*s.written).(coreapi.ProjectDoc); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("the document is %+v; want %+v", *s.written, want)
	}
	if e := *s.ended; len(e.Lead) != 0 {
		t.Errorf("under --json the run drew %v", e.Lead)
	}
}

// TestTheProjectsOwnSettingsAreListedAndEndNoRun: what a project's own settings
// add to a placed file is drawn under a heading of its own and stands in the
// document, and is no finding, whatever kind --fail-on names. Risk: an
// exclusion a project gives itself that nobody sees, or one that fails the
// build of a project that may keep it.
func TestTheProjectsOwnSettingsAreListedAndEndNoRun(t *testing.T) {
	t.Parallel()
	own := []model.OwnEntry{{File: ".gragas/presets/examplelint/example.conf", Tool: "examplelint", Key: "exclude:gen", Word: model.OwnAdded,
		Options: `{"paths":["gen/"]}`, Msg: "examplelint exclude:gen: added, off"}}
	for _, args := range [][]string{nil, {"--fail-on", "tool-config"}} {
		s := inProject(model.ProjectCheck{Own: own})
		runCheck(t, s, args...)
		e := *s.ended
		if e.Word != model.Done {
			t.Errorf("%v: ended %+v; want done", args, e)
		}
		if text := strings.Join(strings.Fields(sprint(e.Lead)), " "); !strings.Contains(text, "The project's own settings") || !strings.Contains(text, own[0].Msg) {
			t.Errorf("%v: the listing holds %s; want the project's own settings under their heading", args, text)
		}
	}
	s := inProject(model.ProjectCheck{Own: own})
	s.json = true
	runCheck(t, s)
	if got, ok := (*s.written).(coreapi.ProjectDoc); !ok || got.Word != "done" || !reflect.DeepEqual(got.Own, own) {
		t.Errorf("the document is %+v; want done, with %+v", *s.written, own)
	}
}

// TestTheProjectDocumentHoldsEmptyListsNeverNil: a clean run, whose lists the
// root writes as [] and never as null.
func TestTheProjectDocumentHoldsEmptyListsNeverNil(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{})
	s.json = true
	runCheck(t, s)
	got, ok := (*s.written).(coreapi.ProjectDoc)
	if !ok || got.Findings == nil || got.Exempt == nil || got.NotChecked == nil || got.Word != "done" {
		t.Errorf("the document is %+v; want a done one with three empty lists", *s.written)
	}
}

// sprint is the listing as one string.
func sprint(blocks []model.Block) string { return fmt.Sprint(blocks) }

// TestARuleTheProjectsOwnCheckHoldsIsCountedApart: the listing counts and
// names the rules held that way, says an entry with no effect, and the
// document holds every entry. Risk: the project's word read as a tool's.
func TestARuleTheProjectsOwnCheckHoldsIsCountedApart(t *testing.T) {
	t.Parallel()
	rows := []model.HeldRow{
		{Rule: "go.errors.2", Command: "make authz", File: "Taskfile.yml", Name: "check", State: model.HeldIsWired},
		{Rule: "go.errors.2", Command: "make authz", File: ".husky/pre-push", State: model.HeldIsWired},
		{Rule: "go.errors.2", Command: "make authz", File: ".github/workflows/ci.yml", Name: "lint", State: model.HeldIsWired},
		{Rule: "go.errors.1", Command: "make lint", File: "Taskfile.yml", Name: "check", State: model.HeldIsNoEffect},
		{Rule: "go.errors.3", Command: "make x", File: "Taskfile.yml", Name: "check", State: model.HeldIsWired},
		{Rule: "go.errors.3", Command: "make y", File: "Taskfile.yml", Name: "check", State: model.HeldIsMissing},
	}
	s := inProject(model.ProjectCheck{ProjectChecks: rows})
	runCheck(t, s)
	text := strings.Join(strings.Fields(sprint((*s.ended).Lead)), " ")
	for _, want := range []string{"Held by the project's own check (1 rule; the wiring was read, not the result)", "go.errors.2: make authz, run by check in Taskfile.yml",
		"go.errors.2: make authz, run by job lint of .github/workflows/ci.yml",
		"go.errors.1: the entry for check in Taskfile.yml has no effect: a tool holds the rule"} {
		if !strings.Contains(text, want) {
			t.Errorf("the listing holds %s; want %q", text, want)
		}
	}
	if strings.Contains(text, "go.errors.3") {
		t.Errorf("a rule with a check that is not wired is listed as held: %s", text)
	}
	s = inProject(model.ProjectCheck{ProjectChecks: rows})
	s.json = true
	runCheck(t, s)
	if got, ok := (*s.written).(coreapi.ProjectDoc); !ok || !reflect.DeepEqual(got.ProjectChecks, rows) {
		t.Errorf("the document is %+v; want the entries %+v", *s.written, rows)
	}
}

// Planted failure: the closing line says nothing of the projects the check
// left out.
func TestTheClosingLineCountsTheNestedProjects(t *testing.T) {
	t.Parallel()
	row := func(dir string) model.NotChecked {
		return model.NotChecked{Msg: dir + ": a project of its own, not checked here"}
	}
	for _, c := range []struct {
		nested []string
		want   string
	}{
		{nil, "0 findings, 0 exempt, 0 not checked"},
		{[]string{"a"}, "0 findings, 0 exempt, 1 not checked, 1 project of its own not checked here"},
		{[]string{"a", "b"}, "0 findings, 0 exempt, 2 not checked, 2 projects of their own not checked here"},
	} {
		p := model.ProjectCheck{Nested: c.nested}
		for _, d := range c.nested {
			p.NotChecked = append(p.NotChecked, row(d))
		}
		s := inProject(p)
		runCheck(t, s)
		if got := s.ended.What; got != c.want {
			t.Errorf("%v: the closing line is %q; want %q", c.nested, got, c.want)
		}
	}
}

// TestAKindTypedAsAnAddressIsNotShown: --fail-on names a value that is no kind
// of finding as it was typed, and says of an address with a login that it is
// not shown. Planted failure: the value printed as it came.
func TestAKindTypedAsAnAddressIsNotShown(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{"https://someone:made-up@host.example/r": `names "(not shown)", which`, "no-such": `names "no-such", which`} {
		s := inProject(model.ProjectCheck{})
		runCheck(t, s, "--fail-on", typed)
		if e := s.ended; e == nil || e.Word != model.Usage || !strings.Contains(e.What, want) || strings.Contains(e.What, "made-up") {
			t.Errorf("--fail-on %s: ended %+v, want usage saying %s", typed, e, want)
		}
	}
}

// TestAKindCutInALoginIsNotShown: --fail-on is cut at its commas, and the usage
// error repeats no piece of an address with one in its login; a plain word is
// repeated. Planted failure: the piece judged as an address.
func TestAKindCutInALoginIsNotShown(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"https://someone:made,up@host.example": "(not shown)", "someone:made,up@host.example": "(not shown)", "style": `"style"`, "counts, style": `" style"`,
	} {
		s := inProject(model.ProjectCheck{})
		runCheck(t, s, "--fail-on", typed)
		if e := *s.ended; e.Word != model.Usage || !strings.Contains(e.What, want) || strings.Contains(e.What, "made") || strings.Contains(e.What, "host.example") {
			t.Errorf("--fail-on %s: ended %q, %q, want usage that says %s", typed, e.Word, e.What, want)
		}
	}
}
