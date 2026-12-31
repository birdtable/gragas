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
	runCheck(t, s)
	e := *s.ended
	if e.Word != model.NotReady || !strings.Contains(e.What, "examplelint: 36 bindings not judged") || e.Next == "" {
		t.Errorf("ended %+v; want not ready naming the tool and its count, and the next line", e)
	}
}

func TestCheckProjectWithFindingsAndAToolNotChecked(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{Findings: []model.GateFinding{weaker()},
		NotChecked: []model.NotChecked{{Tool: "examplelint", Bindings: 2, Msg: "unread"}}})
	runCheck(t, s)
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

// TestTheProjectEndingTable: a finding that fails the check, one of a kind
// that is only listed, one marked advisory, a clean run and a pin that cannot
// be read. No value of --fail-on lets a kind of the set pass
// (TestNoValueOfFailOnLetsAKindOfTheSetPass). Risk: a project that chooses to
// pass what it lost.
func TestTheProjectEndingTable(t *testing.T) {
	t.Parallel()
	advisory := weaker()
	advisory.Advisory = true
	notReady := errors.Join(coreapi.ErrNotReady, errors.New(".gragas/pin.json:1: the pin is refused"))
	for _, c := range []struct {
		name string
		p    model.ProjectCheck
		err  error
		want model.Word
	}{
		{"a weaker setting", model.ProjectCheck{Findings: []model.GateFinding{weaker()}}, nil, model.Findings},
		{"an edited installed file", model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateInstalledFileDiffers, Entity: "file:a.json", Msg: "edited"}}}, nil, model.Findings},
		{"a count alone", model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateCounts, Entity: "a.go:3", Msg: "new"}}}, nil, model.Done},
		{"a finding of no must rule", model.ProjectCheck{Findings: []model.GateFinding{advisory}}, nil, model.Done},
		{"the pin cannot be read", model.ProjectCheck{}, notReady, model.NotReady},
		{"a clean run", model.ProjectCheck{}, nil, model.Done},
	} {
		s := inProject(c.p)
		s.projectErr = c.err
		runCheck(t, s)
		if got := s.ended.Word; got != c.want || !*s.projectAsked {
			t.Errorf("%s: ended %q (project asked %t); want %q", c.name, got, *s.projectAsked, c.want)
		}
	}
}

// TestTheClosingLineCountsWhatWasNotJudged: what was not judged has its own
// number in the last line. Risk: it is read as green.
func TestTheClosingLineCountsWhatWasNotJudged(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{Unread: []model.RuleID{"a.b.1", "a.b.2"}})
	runCheck(t, s)
	if e := *s.ended; !strings.Contains(e.What, "2 not judged") {
		t.Errorf("the closing line is %q; want 2 not judged", e.What)
	}
}

// TestTheProjectDocumentHoldsTheFindingsTheirKindsAndTheRowsNotChecked: under
// --json the run hands the root one document with the words of the closing
// word, the findings in the order given, and what was not checked. The root
// writes it; its text is compared where it is written (internal/cli/root).
func TestTheProjectDocumentHoldsTheFindingsTheirKindsAndTheRowsNotChecked(t *testing.T) {
	t.Parallel()
	p := model.ProjectCheck{
		Findings: []model.GateFinding{weaker(), {Kind: model.GateExemption, Entity: "gate/exemptions.json:4", Msg: "the row expired on 2026-10-01"}},
		Exempt:   []string{"arch.ports.24 is exempt until 2026-12-31"},
		NotChecked: []model.NotChecked{{Tool: "examplelint", Bindings: 36, Msg: "the pinned linter was not found"},
			{Msg: "names: no list named"}},
	}
	s := inProject(p)
	s.json = true
	runCheck(t, s)
	want := coreapi.ProjectDoc{Schema: coreapi.CheckSchema, Contract: model.ContractVersion, Command: "check", Word: "not ready",
		Findings: []coreapi.DocFinding{{GateFinding: p.Findings[0], Fails: true}, {GateFinding: p.Findings[1], Fails: true}},
		Exempt:   p.Exempt, NotChecked: p.NotChecked}
	if got, ok := (*s.written).(coreapi.ProjectDoc); !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("the document is %+v; want %+v", *s.written, want)
	}
	if e := *s.ended; len(e.Lead) != 0 {
		t.Errorf("under --json the run drew %v", e.Lead)
	}
}

// TestTheProjectsOwnSettingsAreListedAndEndNoRun: what a project's own settings
// add to a placed file is drawn under a heading of its own and stands in the
// document, and is no finding. Risk: an
// exclusion a project gives itself that nobody sees, or one that fails the
// build of a project that may keep it.
func TestTheProjectsOwnSettingsAreListedAndEndNoRun(t *testing.T) {
	t.Parallel()
	own := []model.OwnEntry{{File: ".gragas/presets/examplelint/example.conf", Tool: "examplelint", Key: "exclude:gen", Word: model.OwnAdded,
		Options: `{"paths":["gen/"]}`, Msg: "examplelint exclude:gen: added, off"}}
	drawn := inProject(model.ProjectCheck{Own: own})
	runCheck(t, drawn)
	e := *drawn.ended
	if e.Word != model.Done {
		t.Errorf("ended %+v; want done", e)
	}
	if text := strings.Join(strings.Fields(sprint(e.Lead)), " "); !strings.Contains(text, "The project's own settings") || !strings.Contains(text, own[0].Msg) {
		t.Errorf("the listing holds %s; want the project's own settings under their heading", text)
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
// names the rules held that way, says an entry with no effect and one that is
// not known to count, and the document holds every entry. Risk: the project's
// word read as a tool's.
func TestARuleTheProjectsOwnCheckHoldsIsCountedApart(t *testing.T) {
	t.Parallel()
	rows := []model.HeldRow{
		{Rule: "go.errors.2", Command: "make authz", File: "Taskfile.yml", Name: "check", State: model.HeldIsWired},
		{Rule: "go.errors.2", Command: "make authz", File: ".husky/pre-push", State: model.HeldIsWired},
		{Rule: "go.errors.2", Command: "make authz", File: ".github/workflows/ci.yml", Name: "lint", State: model.HeldIsWired},
		{Rule: "go.errors.1", Command: "make lint", File: "Taskfile.yml", Name: "check", State: model.HeldIsNoEffect},
		{Rule: "go.errors.3", Command: "make x", File: "Taskfile.yml", Name: "check", State: model.HeldIsWired},
		{Rule: "go.errors.3", Command: "make y", File: "Taskfile.yml", Name: "check", State: model.HeldIsMissing},
		{Rule: "go.errors.4", Command: "make restore", File: "Taskfile.yml", Name: "check", State: model.HeldIsWired, WordAlone: true},
		{Rule: "go.errors.5", Command: "make z", File: "Taskfile.yml", Name: "check", State: model.HeldIsNotKnown, Why: "no plugin was opened"},
	}
	s := inProject(model.ProjectCheck{ProjectChecks: rows})
	runCheck(t, s)
	text := strings.Join(strings.Fields(sprint((*s.ended).Lead)), " ")
	for _, want := range []string{"Held by the project's own check (2 rules; the wiring was read, not the result)", "go.errors.2: make authz, run by check in Taskfile.yml",
		"go.errors.4: make restore, run by check in Taskfile.yml; the entry asks for no recorded run, so the project's word alone holds the rule",
		"go.errors.2: make authz, run by job lint of .github/workflows/ci.yml",
		"go.errors.1: the entry for check in Taskfile.yml has no effect: a tool holds the rule",
		"Checks not known to count", "go.errors.5: make z, run by check in Taskfile.yml: no plugin was opened"} {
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
		{nil, "0 findings, 0 exempt, 0 not checked, 0 not judged"},
		{[]string{"a"}, "0 findings, 0 exempt, 1 not checked, 0 not judged, 1 project of its own not checked here"},
		{[]string{"a", "b"}, "0 findings, 0 exempt, 2 not checked, 0 not judged, 2 projects of their own not checked here"},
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

// TestOwnLinesAreListedByGroup: each group is headed by what the person does
// and how many lines it holds, and the suppressions are counted by rule. Risk:
// a line to delete read as one to keep.
func TestOwnLinesAreListedByGroup(t *testing.T) {
	t.Parallel()
	s := inProject(model.ProjectCheck{Own: []model.OwnEntry{{Word: model.OwnCovered, Msg: "one"}, {Word: model.OwnCovered, Msg: "two"}, {Word: model.OwnAdded, Msg: "three"}},
		Suppressed: []model.SuppressedRule{{Rule: "go.a.1", Count: 3, Uncited: 1}}})
	runCheck(t, s)
	text := strings.Join(strings.Fields(sprint(s.ended.Lead)), " ")
	for _, want := range []string{"delete the line (2)", "or drop it (1)", "go.a.1: 3, 1 with no waiver"} {
		if !strings.Contains(text, want) {
			t.Errorf("the listing holds %s; want %q", text, want)
		}
	}
}

// TestAFlagCheckCannotServeIsRefusedBeforeItRuns: --list with --sarif, and
// --since and --fail-on outside a project. Risk: a run that writes and then says usage, or a
// flag passed over, so a whole check reads as one since the ref.
func TestAFlagCheckCannotServeIsRefusedBeforeItRuns(t *testing.T) {
	t.Parallel()
	sarif := inProject(model.ProjectCheck{})
	sarif.sarif = true
	book, both, unpinned := inProject(model.ProjectCheck{}), inProject(model.ProjectCheck{}), newInBook()
	rules, nowhere := inProject(model.ProjectCheck{}), newInBook()
	book.here, both.here, rules.here = true, true, true
	for name, c := range map[string]struct {
		s    inBook
		args []string
	}{
		"--list --sarif":                   {sarif, []string{"--list"}},
		"--since in a rulebook":            {book, []string{"--since", "main"}},
		"--since with no pin":              {unpinned, []string{"--since", "main"}},
		"--list --since in a rulebook too": {both, []string{"--list", "--since", "main"}},
		"--fail-on in a rulebook":          {rules, []string{"--fail-on", "counts"}},
		"--fail-on with no pin":            {nowhere, []string{"--fail-on", "counts"}},
	} {
		runCheck(t, c.s, c.args...)
		if project, rulebook := asked(c.s); project || rulebook || c.s.ended.Word != model.Usage {
			t.Errorf("%s: reached project %t, rulebook %t, ended %q; want usage before any check", name, project, rulebook, c.s.ended.Word)
		}
	}
}
