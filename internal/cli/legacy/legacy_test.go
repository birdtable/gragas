package legacy

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	oldport "github.com/birdtable/gragas/internal/port/legacy"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestMain starts from the shared test setup.
func TestMain(m *testing.M) {
	os.Exit(configtest.Main(m))
}

// recorder is the host a command ends on: it keeps the ending and the blocks
// of the answer.
type recorder struct {
	ending Ending
	lead   []model.Block
	backs  []oldport.Undo
}

func (r *recorder) Say(string)          {}
func (r *recorder) Warn(string, ...any) {}
func (r *recorder) End(e Ending, lead ...model.Block) int {
	r.ending, r.lead = e, lead
	return 0
}
func (r *recorder) Data(any)                           {}
func (r *recorder) Applied(bool)                       {}
func (r *recorder) Change(verb, path string) string    { return verb + " " + path }
func (r *recorder) WayBack(u oldport.Undo)             { r.backs = append(r.backs, u) }
func (r *recorder) WithRun(what string) string         { return what }
func (r *recorder) Exit(code int) error                { return errors.New("exit " + strconv.Itoa(code)) }
func (r *recorder) Line(argv []string) (string, error) { return strings.Join(argv, " "), nil }

// rulebook is the small valid rulebook of internal/cli/root's testdata, in
// memory, read from there by path.
func rulebook(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	for _, p := range []string{"rulebook/parts.yaml", "rulebook/products.yaml", "rulebook/sources.yaml", "rulebook/baseline.json",
		"rulebook/base/arch/rules/layers.yaml", "rulebook/base/arch/tools.yaml", "rulebook/lang/go/rules/errors.yaml", "presets/layers.yml"} {
		data, err := os.ReadFile(path.Join("..", "root", "testdata", p))
		if err != nil {
			t.Fatal(err)
		}
		m[p] = &fstest.MapFile{Data: data}
	}
	return m
}

// checked runs the check command over a rulebook whose every document gives
// n problems, and answers how many findings it printed and its closing note.
func checked(t *testing.T, n int) (printed int, note string) {
	t.Helper()
	probs := make([]oldport.Problem, n)
	for i := range probs {
		probs[i] = oldport.Problem{Line: i + 1, Msg: "planted " + strconv.Itoa(i)}
	}
	f := &porttest.Fake{Repo: rulebook(t), Problems: probs, NamesErr: errors.New("no names file here")}
	h := &recorder{}
	c := &commands{h: h, d: Deps{Ports: f.Ports()}}
	c.check(t.Context(), ".")
	for _, b := range h.lead {
		switch b := b.(type) {
		case model.List:
			printed = len(b.Items)
		case model.Note:
			if strings.HasPrefix(b.Text, "... and ") {
				note = b.Text
			}
		}
	}
	return printed, note
}

// TestCheckPrintsMaxShownFindingsAndCountsTheRest (boundary: maxShown): a run
// with maxShown findings prints them all and no note, and one with a finding
// more prints maxShown and says it left one out, so the cut is the cap's.
func TestCheckPrintsMaxShownFindingsAndCountsTheRest(t *testing.T) {
	t.Parallel()
	printed, note := checked(t, maxShown)
	if printed != maxShown || note != "" {
		t.Errorf("maxShown findings: printed %d with note %q, want all of them and no note", printed, note)
	}
	printed, note = checked(t, maxShown+1)
	if printed != maxShown || note != "... and 1 more" {
		t.Errorf("maxShown+1 findings: printed %d with note %q, want %d and the note of 1 more", printed, note, maxShown)
	}
}

// TestAGenStoppedWhileItReadsEndsOnTheStop: a signal that cancels gen's
// context while the book is read ends the run on failed, stopped by a signal,
// with the line that runs it again, whatever the read answered. The book's
// load reads on past a signal, so the answer here is findings, as a load that
// read every file on would give. Risk: a person's interrupt during a long read
// that ends on the book's findings, not on the stop (the signal journeys,
// internal/journeys). Planted red: with gen's check of its context after the
// read taken out, the run ends on the findings.
func TestAGenStoppedWhileItReadsEndsOnTheStop(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	h := &recorder{}
	c := &commands{h: h, applied: true, d: Deps{Stale: func(context.Context, string) ([]coreapi.Output, error) {
		cancel()
		return nil, &coreapi.FindingsError{Count: 601}
	}}}
	c.gen(ctx, ".", false)
	if h.ending.Word != model.Failed || !strings.HasPrefix(h.ending.What, "stopped by a signal") || h.ending.Said != "gragas gen --apply" {
		t.Errorf("gen stopped while it reads ended %+v; want failed, stopped by a signal, with gragas gen --apply to run it again", h.ending)
	}
}

// nthCheck is a context that reports itself cancelled from its nth check of
// Err or Done onward, the check that crosses included; n 0 never does. It
// stands in for a signal that lands at a known step of a run: the run's own
// checks are the clock, so no row waits on a goroutine.
type nthCheck struct {
	context.Context
	cancel context.CancelFunc
	n      int64
	seen   atomic.Int64
}

func cancelledAt(t *testing.T, n int64) *nthCheck {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	return &nthCheck{Context: ctx, cancel: cancel, n: n}
}

func (c *nthCheck) check() {
	if c.seen.Add(1) == c.n {
		c.cancel()
	}
}

func (c *nthCheck) Err() error {
	c.check()
	return c.Context.Err()
}

func (c *nthCheck) Done() <-chan struct{} {
	c.check()
	return c.Context.Done()
}

// stopBook is a format-3 rulebook of four rule files with no generated file,
// so gen --apply has two files to write.
func stopBook() map[string]string {
	concerns := []string{"errors", "naming", "tests", "logs"}
	files := map[string]string{"rulebook/rulebook.yaml": `format: 3
name: example
version: 1.0.0
kind: base
licences:
  rules: CC-BY-4.0
language: en
owners: [team-a]
governance:
  contribution: open
  decision_required: false
  trial_releases: 1
  review_days: 30
`}
	structure := "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n"
	for _, c := range concerns {
		structure += "          - slug: " + c + "\n            name: " + strings.ToUpper(c[:1]) + c[1:] + "\n"
		files["rulebook/language/go/rules/"+c+".yaml"] = "format: 3\npart: go\nconcern: " + c + "\nrules:\n  - id: go." + c +
			".1\n    statement: Say what was being done.\n    strength: must\n    status: proposed\n    origin: authored\n"
	}
	files["rulebook/structure.yaml"] = structure + "kinds: []\n"
	return files
}

// stopRun is one gen --apply over stopBook through the book's real load, ctx
// the run's context: the ending, the paths written, and what the load
// answered with the count of checks ctx had seen when it answered.
type stopRun struct {
	ending    Ending
	wrote     []string
	loadErr   error
	loadStale int
	atAnswer  int64
}

func genStopped(t *testing.T, ctx *nthCheck) stopRun {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
	root := w.Seed(".", stopBook())
	f := &porttest.Fake{}
	h := &recorder{}
	var r stopRun
	c := &commands{h: h, applied: true, d: Deps{Ports: f.Ports(), Stale: func(ctx context.Context, _ string) ([]coreapi.Output, error) {
		stale, err := coreapi.StaleGenerated(ctx, w.Ports(), root)
		r.loadErr, r.loadStale, r.atAnswer = err, len(stale), ctx.(*nthCheck).seen.Load()
		return stale, err
	}}}
	c.gen(ctx, ".", false)
	r.ending, r.wrote = h.ending, f.Wrote
	return r
}

// TestASignalAtAnyStepOfGensReadEndsOnTheStop: a signal that lands before
// the book's load, between two of its files, or after the load has answered
// and before the closing word ends gen --apply on the stop with the line to
// run it again, and writes nothing. The signal is a context the row owns that
// reports cancelled from its nth check, n found by a run that is never
// cancelled, so no row races a goroutine. Risk: a person's interrupt during a
// long read that ends on what the read found, or writes (the signal
// journeys, internal/journeys, hold the plumbing from the signal to the
// context). Planted red: with the load's check before each file taken out
// the load checks its context twice and no row falls between its files; with
// gen's check after the load taken out the last row ends on the write's
// stop, not on "nothing was written".
func TestASignalAtAnyStepOfGensReadEndsOnTheStop(t *testing.T) {
	t.Parallel()
	never := cancelledAt(t, 0)
	whole := genStopped(t, never)
	if whole.ending.Word != model.Done || len(whole.wrote) != 2 || whole.loadErr != nil {
		t.Fatalf("gen --apply with no signal ended %+v, wrote %v, the load answered %v; want done and two files", whole.ending, whole.wrote, whole.loadErr)
	}
	afterLoad := whole.atAnswer + 1
	if all := never.seen.Load(); all < afterLoad {
		t.Fatalf("gen checks its context %d times and the load answers after %d: nothing checks it between the load and the closing word", all, whole.atAnswer)
	}
	// The book's four rule files, its identity and its structure are each
	// read past a check, and the listings too: half the load's checks is
	// past some of its files and before others.
	if whole.atAnswer < 6 {
		t.Fatalf("the load checks its context %d times; want one before each of its six files at least", whole.atAnswer)
	}
	for _, tc := range []struct {
		name string
		n    int64
		load string // what the load answers: "stop", or "read" for a load that finished
	}{
		{"before the load", 1, "stop"},
		{"mid-load, between two of its files", whole.atAnswer / 2, "stop"},
		{"after the load answered, before the closing word", afterLoad, "read"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := genStopped(t, cancelledAt(t, tc.n))
			if got.ending.Word != model.Failed || !strings.HasPrefix(got.ending.What, "stopped by a signal; nothing was written") || got.ending.Said != "gragas gen --apply" {
				t.Errorf("ended %+v; want failed, stopped by a signal, with gragas gen --apply to run it again", got.ending)
			}
			if len(got.wrote) != 0 {
				t.Errorf("a stopped gen wrote %v", got.wrote)
			}
			switch stopped := errors.Is(got.loadErr, context.Canceled); {
			case tc.load == "stop" && !stopped:
				t.Errorf("the load answered %v with %d files stale; want the stop", got.loadErr, got.loadStale)
			case tc.load == "read" && (got.loadErr != nil || got.loadStale != 2):
				t.Errorf("the load answered %v with %d files stale; want it finished, two stale", got.loadErr, got.loadStale)
			}
		})
	}
}

// TestGenCheckHoldsOnlyTheFilesTheRepositoryCommits: gen --check ends done
// when the one stale file is a rules.json the book does not commit, and on
// findings naming ids.lock when the lock is stale too; gen without --check
// still plans both. Risk: a rulebook that keeps rules.json a build output
// whose CI check is red on a clean main, or a
// check that lets a new id land without its lock line. Planted red: with
// the filter taken out, the first run ends on findings.
func TestGenCheckHoldsOnlyTheFilesTheRepositoryCommits(t *testing.T) {
	t.Parallel()
	rulesJSON := coreapi.Output{Path: "rulebook/rules.json", Data: []byte("{}\n")}
	lock := coreapi.Output{Path: "rulebook/ids.lock", Data: []byte("a.b.1\n"), Committed: true}
	for _, tc := range []struct {
		name  string
		stale []coreapi.Output
		check bool
		word  model.Word
		plan  string
	}{
		{"a build output alone", []coreapi.Output{rulesJSON}, true, model.Done, ""},
		{"the lock stale too", []coreapi.Output{rulesJSON, lock}, true, model.Findings, "write rulebook/ids.lock"},
		{"the plan without --check", []coreapi.Output{rulesJSON, lock}, false, model.Declined, "write rulebook/rules.json write rulebook/ids.lock"},
	} {
		h := &recorder{}
		c := &commands{h: h, d: Deps{Stale: func(context.Context, string) ([]coreapi.Output, error) {
			return slices.Clone(tc.stale), nil
		}}}
		c.gen(t.Context(), ".", tc.check)
		var plan []string
		for _, b := range h.lead {
			if l, ok := b.(model.List); ok {
				plan = append(plan, l.Items...)
			}
		}
		if h.ending.Word != tc.word || strings.Join(plan, " ") != tc.plan {
			t.Errorf("%s: ended %s with %q, want %s with %q", tc.name, h.ending.Word, strings.Join(plan, " "), tc.word, tc.plan)
		}
	}
}

// TestGensWayBackNamesOnlyTheCommittedFiles: after a write, git is asked to
// restore the committed files alone, and a write of a build output alone
// prints no restore line. Risk: a restore line naming a file git does not
// hold, which fails and puts nothing back.
func TestGensWayBackNamesOnlyTheCommittedFiles(t *testing.T) {
	t.Parallel()
	rulesJSON := coreapi.Output{Path: "rulebook/rules.json"}
	lock := coreapi.Output{Path: "rulebook/ids.lock", Committed: true}
	h := &recorder{}
	(&commands{h: h}).genPutBack(".", []coreapi.Output{rulesJSON, lock})
	want := "git restore --source=HEAD -- rulebook/ids.lock"
	if len(h.backs) != 1 || strings.Join(h.backs[0].Lines, "\n") != want {
		t.Errorf("way back %+v, want the one line %q", h.backs, want)
	}
	h = &recorder{}
	(&commands{h: h}).genPutBack(".", []coreapi.Output{rulesJSON})
	if len(h.backs) != 0 {
		t.Errorf("a build output alone: way back %+v, want none", h.backs)
	}
}
