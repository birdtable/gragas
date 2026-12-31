package check_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/cmd/check"
	"github.com/birdtable/gragas/internal/cli/kit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// A session that is only the kit's.
type bare struct{ kit.Session }

func TestTheRowIsTheOneOfTheSpecTable(t *testing.T) {
	t.Parallel()
	r := check.Row()
	if r.Name != "check" || r.Order != 410 || r.State != kit.Built || !r.Menu.Offered {
		t.Fatalf("the row is %+v", r)
	}
}

// inBook is a session in a folder whose check is the rulebook's: it answers
// CheckRulebook with what the test set, and keeps how the run ended.
type inBook struct {
	bare
	asked   *bool
	json    bool
	sarif   bool
	encoded *[]byte
	res     model.RulebookCheck
	ref     *model.Refusal
	err     error
	ended   *kit.Ending
	written *any
	// the project check: where the run is, what it answers, and whether it was asked
	here, pinned bool
	project      model.ProjectCheck
	projectRef   *model.Refusal
	projectErr   error
	projectAsked *bool
	// point is the run point the check was told
	point *model.RunPoint
	// ci is whether it was told --ci
	ci *bool
	// failOn is the kinds it was told to end on
	failOn *[]model.GateKind
}

func (s inBook) JSON() bool                                  { return s.json }
func (s inBook) Document(v any)                              { *s.written = v }
func (s inBook) SARIF() bool                                 { return s.sarif }
func (s inBook) Encoded(doc []byte)                          { *s.encoded = doc }
func (s inBook) Build() kit.Build                            { return kit.Build{} }
func (s inBook) Exit(int) error                              { return nil }
func (s inBook) End(e kit.Ending) int                        { *s.ended = e; return 0 }
func (s inBook) TryRulebook(string)                          {}
func (s inBook) HoldsRulebook(context.Context) (bool, error) { return s.here, nil }
func (s inBook) HoldsPin(context.Context) (bool, error)      { return s.pinned, nil }
func (s inBook) CheckProject(_ context.Context, run kit.CheckRun) (model.ProjectCheck, *model.Refusal, error) {
	*s.projectAsked, *s.point, *s.ci, *s.failOn = true, run.At, run.CI, run.FailOn
	return s.project, s.projectRef, s.projectErr
}
func (s inBook) CheckRulebook(context.Context) (model.RulebookCheck, *model.Refusal, error) {
	*s.asked = true
	return s.res, s.ref, s.err
}

// newInBook is an inBook whose rulebook's check answers with nothing found.
func newInBook() inBook {
	return inBook{asked: new(bool), ended: &kit.Ending{}, written: new(any), encoded: new([]byte), projectAsked: new(bool), point: new(model.RunPoint), ci: new(bool), failOn: new([]model.GateKind)}
}

// runCheck runs check over s with args.
func runCheck(t *testing.T, s inBook, args ...string) {
	t.Helper()
	c := check.New(s)
	c.SetArgs(append([]string{}, args...)) // never nil: cobra reads os.Args for a nil list, the test binary's flags
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	if err := c.ExecuteContext(context.Background()); err != nil {
		t.Fatal(err)
	}
}

// TestAFolderWithNoOneRulebookAndNoPinIsRefused: no rulebook.yaml, or more
// than one, and no pin above leaves nothing to check: the run ends refused,
// saying what check reads, with gragas init to type. Planted failure: a run
// that ends done there, as a check of nothing would.
func TestAFolderWithNoOneRulebookAndNoPinIsRefused(t *testing.T) {
	t.Parallel()
	for name, err := range map[string]error{"none": coreapi.ErrNoBook, "two": coreapi.ErrTwoBooks} {
		s := newInBook()
		s.err = err
		runCheck(t, s)
		e := *s.ended
		if !*s.asked || e.Word != model.Refused || e.Next != "gragas init" || !strings.Contains(e.What, "check reads a rulebook, or a project below a .gragas/pin.json") {
			t.Errorf("%s: rulebook asked %t, ended %+v; want refused naming what check reads, and gragas init", name, *s.asked, e)
		}
	}
}

// TestAListAskedForWronglyIsAUsageErrorAndChecksNothing: --since without
// --list, and --list with --sarif or --try-rulebook, end on usage with what is
// wrong; --list alone and with --since run the check. Risk: a comparison asked
// for that the run leaves out without a word, or the list of a folder nobody
// released that passes for the release's.
func TestAListAskedForWronglyIsAUsageErrorAndChecksNothing(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		args  []string
		sarif bool
		wrong string
	}{
		{[]string{"--since", "HEAD"}, false, "--since is used with --list"},
		{[]string{"--since", "HEAD"}, true, "--since is used with --list"},
		{[]string{"--list"}, true, "--list has no --sarif form"},
		{[]string{"--list", "--since", "HEAD"}, true, "--list has no --sarif form"},
		{[]string{"--list", "--try-rulebook", "../book"}, false, "--list is of the pinned release: it is not used with --try-rulebook"},
		{[]string{"--list", "--since", "HEAD", "--try-rulebook", "../book"}, false, "--list is of the pinned release: it is not used with --try-rulebook"},
		{[]string{"--try-rulebook", "../book"}, false, ""},
		{[]string{"--list"}, false, ""},
		{[]string{"--list", "--since", "HEAD"}, false, ""},
	} {
		s := newInBook()
		s.pinned, s.sarif = true, c.sarif
		runCheck(t, s, c.args...)
		e := *s.ended
		if *s.projectAsked != (c.wrong == "") || (e.Word == model.Usage) != (c.wrong != "") || c.wrong != "" && e.What != c.wrong {
			t.Errorf("%q, SARIF %t: project asked %t, ended %+v; want %q", c.args, c.sarif, *s.projectAsked, e, c.wrong)
		}
	}
}

// TestCheckHasNoDashC: the folder check reads is the working folder; -C was
// the old check's, and is unknown.
func TestCheckHasNoDashC(t *testing.T) {
	t.Parallel()
	if err := dashCIsRefused(check.New(newInBook())); err != nil {
		t.Error(err)
	}
	t.Run("a check that takes -C is caught", func(t *testing.T) {
		t.Parallel()
		c := check.New(newInBook())
		c.Flags().StringP("directory", "C", "", "planted")
		if dashCIsRefused(c) == nil {
			t.Error("a check with a -C flag passed the guard")
		}
	})
}

// dashCIsRefused is nil when check -C ends on the flag being unknown.
func dashCIsRefused(c *cobra.Command) error {
	c.SetArgs([]string{"-C", "../other"})
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	err := c.ExecuteContext(context.Background())
	if err == nil {
		return errors.New("check -C ended with no error, want the flag unknown")
	}
	if !strings.Contains(err.Error(), "unknown shorthand flag: 'C'") {
		return fmt.Errorf("check -C: %w, want the flag unknown", err)
	}
	return nil
}

func TestAGateFindingEndsOnFindingsAndIsListedWithWhatIsNotAvailable(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.res = model.RulebookCheck{BaseRef: "origin/main",
		Gate:        []model.GateFinding{{Kind: model.GateRewritten, Entity: "history.jsonl", Msg: "line 3 was rewritten", Fix: "put line 3 back as it was"}},
		Unavailable: []model.Unavailable{{Name: "proof marks", Reason: "check takes them in a later release"}}}
	runCheck(t, s)
	e := *s.ended
	if e.Word != model.Findings || !strings.Contains(e.What, "1 gate finding") || !strings.Contains(e.What, "origin/main") {
		t.Fatalf("ended %+v; want findings naming the gate finding and the base ref", e)
	}
	text := fmt.Sprint(e.Lead)
	for _, want := range []string{"Gate", string(model.GateRewritten), "line 3 was rewritten", "Fix: put line 3 back", "Not available yet", "a later release"} {
		if !strings.Contains(text, want) {
			t.Errorf("the listing does not say %q: %s", want, text)
		}
	}
}

func TestACleanRulebookEndsDone(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.res = model.RulebookCheck{BaseRef: "origin/main", Validation: model.Validation{Rules: 3}}
	runCheck(t, s)
	if e := *s.ended; e.Word != model.Done || !strings.HasPrefix(e.What, "0 findings, 0 proof findings, 0 gate findings") {
		t.Errorf("ended %+v; want done", e)
	}
}

func TestARefusalEndsOnItsWordWithItsLine(t *testing.T) {
	t.Parallel()
	s := newInBook()
	ref, err := model.NewRefusal(model.NotReady, "no base ref is named", nil, "base-ref: origin/main")
	if err != nil {
		t.Fatal(err)
	}
	s.ref = &ref
	runCheck(t, s)
	if e := *s.ended; e.Word != model.NotReady || e.What != "no base ref is named" || !slices.Equal(e.Steps, ref.Steps()) {
		t.Errorf("ended %+v; want the refusal's word, observation and line", e)
	}
}

// TestAPluginNotApprovedHereEndsNotReadyOnItsApproval: the link's part of
// check fails closed on a plugin this machine has not approved, and the run
// names the approval that opens it. Planted failure: the error ends failed,
// with no line to type.
func TestAPluginNotApprovedHereEndsNotReadyOnItsApproval(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.err = &coreapi.UnapprovedPlugin{Ref: model.PluginRef{Name: "demo-plugin", Version: "1.1.1"}, Err: fmt.Errorf("the plugin is not approved: sha256:95c1")}
	runCheck(t, s)
	if e := *s.ended; e.Word != model.NotReady || !strings.Contains(e.What, "demo-plugin 1.1.1") || e.Next != "gragas plugin approve demo-plugin@1.1.1" {
		t.Errorf("ended %+v; want not ready on gragas plugin approve demo-plugin@1.1.1", e)
	}
}

func TestUnderJSONTheDocumentIsChecks(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.json = true
	s.res = model.RulebookCheck{BaseRef: "origin/main", Base: "1111", Gate: []model.GateFinding{{Kind: model.GateRewritten}}}
	runCheck(t, s)
	doc, ok := (*s.written).(coreapi.Check)
	if !ok || doc.Command != "check" || doc.Word != "findings" || doc.Base != "1111" || len(doc.Gate) != 1 {
		t.Errorf("the document %+v; want check's, on findings", *s.written)
	}
	if e := *s.ended; e.Word != model.Findings || len(e.Lead) != 0 {
		t.Errorf("ended %+v; want findings, and nothing drawn", e)
	}
}

// TestAProofFindingEndsOnFindingsAndIsListed: the proof grid's findings end
// the check on findings, under a Proof heading, each with its fix.
func TestAProofFindingEndsOnFindingsAndIsListed(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.res = model.RulebookCheck{BaseRef: "origin/main",
		Proof: []model.GateFinding{{Kind: model.GateProofFailing, Entity: "rule:go.errors.1", Msg: "go.errors.1: it failed under lint 2", Fix: "mend the pair"}}}
	runCheck(t, s)
	e := *s.ended
	if e.Word != model.Findings {
		t.Fatalf("ended %+v; want findings", e)
	}
	text := fmt.Sprint(e.Lead)
	for _, want := range []string{"Proof", string(model.GateProofFailing), "failed under lint 2", "Fix: mend the pair"} {
		if !strings.Contains(text, want) {
			t.Errorf("the listing does not say %q: %s", want, text)
		}
	}
}

// TestUnderSARIFTheDocumentIsEveryFinding: --sarif in a rulebook writes one
// SARIF document holding validate's, the gate's and the proof grid's
// findings, each under its own check, and draws nothing.
func TestUnderSARIFTheDocumentIsEveryFinding(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.sarif = true
	s.res = model.RulebookCheck{BaseRef: "origin/main",
		Validation: model.Validation{Findings: []model.Finding{{Entity: "rulebook.yaml:3", Msg: "a key twice", File: "rulebook.yaml", Line: 3}}},
		Gate:       []model.GateFinding{{Kind: model.GateRewritten, Msg: "the pin moved", File: "rulebook.yaml", Line: 9}},
		Proof:      []model.GateFinding{{Kind: model.GateProofNoPair, Msg: "no pair", File: "rules/errors.yaml", Line: 4}}}
	runCheck(t, s)
	doc := string(*s.encoded)
	for _, want := range []string{model.ValidateCheck, coreapi.GateCheck, model.ProofCheck(model.GateProofNoPair), "rules/errors.yaml", "the pin moved"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the SARIF does not hold %q: %s", want, doc)
		}
	}
	if e := *s.ended; e.Word != model.Findings || len(e.Lead) != 0 {
		t.Errorf("ended %+v; want findings, and nothing drawn", e)
	}
}

// TestUnderSARIFAProjectWritesEveryFindingWhateverEndsIt: --sarif below
// a pin writes one SARIF document holding every finding under the check of
// its kind and draws nothing; the findings still decide the closing word, and
// with no rulebook and no pin there is nothing to check, so the run ends
// refused and writes nothing.
func TestUnderSARIFAProjectWritesEveryFindingWhateverFailOnNames(t *testing.T) {
	t.Parallel()
	project := newInBook()
	project.sarif, project.pinned = true, true
	project.project = model.ProjectCheck{Findings: []model.GateFinding{
		{Kind: model.GateToolConfig, Msg: "lint holds the rule weaker", File: ".golangci.yml", Line: 4},
		{Kind: model.GateCounts, Msg: "a debt marker is new", File: "main.go", Line: 9}}}
	runCheck(t, project)
	doc := string(*project.encoded)
	for _, want := range []string{model.ProjectCheckID(model.GateToolConfig), model.ProjectCheckID(model.GateCounts), ".golangci.yml", "a debt marker is new"} {
		if !strings.Contains(doc, want) {
			t.Errorf("the SARIF does not hold %q: %s", want, doc)
		}
	}
	if e := *project.ended; e.Word != model.Findings || len(e.Lead) != 0 {
		t.Errorf("ended %+v; want findings (tool-config), and nothing drawn", e)
	}
	none := newInBook()
	none.sarif, none.err = true, coreapi.ErrNoBook
	runCheck(t, none)
	if e := *none.ended; e.Word != model.Refused || *none.projectAsked || len(*none.encoded) != 0 {
		t.Errorf("no rulebook and no pin: ended %+v, project asked %t; want refused and nothing written", e, *none.projectAsked)
	}
}

// TestAPluginNotRunEndsNotReady: a plugin whose module did not compile at its
// first call, for a cause that is not the module's, ends check not ready in the
// host's own words and not on the plugin list.
func TestAPluginNotRunEndsNotReady(t *testing.T) {
	t.Parallel()
	// a refused module, on the plugin list, is asked in core/api, where the
	// host's error may be named
	for _, why := range []string{"over the time limit while compiling", "the system refused the compiler"} {
		s := newInBook()
		s.err = fmt.Errorf("the plugin demo-plugin 1.1.1 could not be opened: %w: %w", errors.New(why), coreapi.ErrNotReady)
		runCheck(t, s)
		if e := *s.ended; e.Word != model.NotReady || !strings.Contains(e.What, "demo-plugin 1.1.1") || !strings.Contains(e.What, why) || e.Next != "gragas version" {
			t.Errorf("%s ended %+v; want not ready on gragas version", why, e)
		}
	}
}

// TestAPluginRowsNextLine: the rows of a plugin that was not run come before
// the tools', and the first of them says the line: the plugin list for a
// refused module and for a harness, the version for a compile over its time.
func TestAPluginRowsNextLine(t *testing.T) {
	t.Parallel()
	tool := model.NotChecked{Tool: "lint-z", Bindings: 1, Cause: model.CauseTool, Msg: "not found"}
	harness := model.NotChecked{Contract: true, Cause: model.CausePlugin, Next: "gragas plugin list", Msg: "not held"}
	refused := model.NotChecked{Tool: "lint-a", Bindings: 1, Cause: model.CausePlugin, Refused: true, Msg: "not run"}
	late := model.NotChecked{Tool: "lint-b", Bindings: 1, Cause: model.CausePlugin, Msg: "over the time limit while compiling"}
	for name, c := range map[string]struct {
		rows []model.NotChecked
		next string
	}{
		"a harness":                      {[]model.NotChecked{tool, harness}, "gragas plugin list"},
		"a refused module":               {[]model.NotChecked{tool, refused}, "gragas plugin list"},
		"a compile over its time":        {[]model.NotChecked{tool, late}, "gragas version"},
		"a harness, then a late compile": {[]model.NotChecked{harness, late}, "gragas plugin list"},
		"a late compile, then a harness": {[]model.NotChecked{late, harness}, "gragas version"},
	} {
		s := inProject(model.ProjectCheck{NotChecked: c.rows})
		runCheck(t, s)
		if e := *s.ended; e.Word != model.NotReady || e.Next != c.next {
			t.Errorf("%s ended %+v; want not ready on %s", name, e, c.next)
		}
	}
}

// TestCheckRefusesAnEmptyRulebookFolder: --try-rulebook given an empty path is
// a usage error, never a run by the pinned release.
//
// Risk: an unset variable, and the release read without a word. Planted: the
// empty path taken as no flag.
func TestCheckRefusesAnEmptyRulebookFolder(t *testing.T) {
	t.Parallel()
	s := newInBook()
	s.pinned = true
	runCheck(t, s, "--try-rulebook", "")
	if s.ended.Word != model.Usage || s.ended.What != kit.RulebookEmpty || *s.asked || *s.projectAsked {
		t.Errorf("ended %+v, asked %t %t, want the usage error and no run", *s.ended, *s.asked, *s.projectAsked)
	}
}

// adapterRefusal is a refusal of an adapter: its methods, and whether it says
// of itself that the machine is not ready.
type adapterRefusal struct {
	model.Refusal
	own bool
}

func (e *adapterRefusal) Error() string        { return e.Observed() }
func (e *adapterRefusal) Is(target error) bool { return e.own && target == coreapi.ErrNotReady }

// TestOnlyARefusalThatIsNotReadyItselfGivesTheEnding: a refusal that itself
// matches ErrNotReady ends check in its own words with its step. One that
// another error calls not ready is a cause alone: the run ends not ready in the
// words of the whole error, which name the release and are the ones a mask was
// held to. Risk: a check ends refused where it was not ready, names no release,
// or prints the words a mask hid. Planted: notReady taking any refusal the
// error holds.
func TestOnlyARefusalThatIsNotReadyItselfGivesTheEnding(t *testing.T) {
	t.Parallel()
	refusal := func(w model.Word, own bool) error {
		r, err := model.NewRefusal(w, "seen", nil, "mend it")
		if err != nil {
			t.Fatal(err)
		}
		return &adapterRefusal{r, own}
	}
	held := fmt.Errorf("%w: the release 1.0.0 of rules: %w", coreapi.ErrNotReady, refusal(model.Refused, false))
	for name, c := range map[string]struct {
		err  error
		what string
		step bool
	}{
		"its own":             {fmt.Errorf("load: %w", refusal(model.NotReady, true)), "seen", true},
		"a refused cause":     {held, held.Error(), false},
		"a not ready cause":   {fmt.Errorf("%w: the release: %w", coreapi.ErrNotReady, refusal(model.NotReady, false)), "not ready: the release: seen", false},
		"no refusal anywhere": {fmt.Errorf("%w: the release", coreapi.ErrNotReady), "not ready: the release", false},
	} {
		book, project := newInBook(), newInBook()
		book.here, book.err = true, c.err
		project.pinned, project.projectErr = true, c.err
		for where, s := range map[string]inBook{"a rulebook": book, "a project": project} {
			runCheck(t, s)
			if e := *s.ended; e.Word != model.NotReady || e.What != c.what || slices.Equal(e.Steps, []string{"mend it"}) != c.step {
				t.Errorf("%s, %s: ended %+v; want not ready, %q, the step %t", where, name, e, c.what, c.step)
			}
		}
	}
}
