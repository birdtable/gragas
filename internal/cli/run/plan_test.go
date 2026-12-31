package run_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/cli/run"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// host keeps what a run did instead of drawing it.
type host struct {
	said, diag []string
	died       string
	ended      *run.Ending
	lead       []model.Block
	changes    []string
	applied    bool
	answers    []string
	asked      []string
}

func (h *host) Say(l string)          { h.said = append(h.said, l) }
func (h *host) Diag(l, m string)      { h.diag = append(h.diag, l+m) }
func (h *host) Fault(err error)       { h.diag = append(h.diag, "error: "+err.Error()) }
func (h *host) Die(m string) int      { h.died = m; return 1 }
func (h *host) SetChanges(l []string) { h.changes = l }
func (h *host) AddChanges(l []string) { h.changes = append(h.changes, l...) }
func (h *host) MarkApplied()          { h.applied = true }
func (h *host) End(e run.Ending, lead ...model.Block) int {
	h.ended, h.lead = &e, lead
	return 0
}
func (h *host) Ask(_ context.Context, p string) (string, error) {
	h.asked = append(h.asked, p)
	if len(h.answers) == 0 {
		return "", io.EOF
	}
	a := h.answers[0]
	h.answers = h.answers[1:]
	return a, nil
}

// change answers a preview with one file and an apply with what the test set.
type change struct {
	applied coreapi.Outcome
	moves   int
}

func (c *change) Preview(context.Context) (coreapi.Outcome, bool) {
	return coreapi.Outcome{Plan: model.Plan{Files: []model.Target{{Path: "a.yaml", Before: "x"}}}}, true
}

func (c *change) Apply(context.Context, model.Digest) coreapi.Outcome {
	if c.moves > 0 {
		c.moves--
		return coreapi.Outcome{Moved: true, Plan: model.Plan{Files: []model.Target{{Path: "b.yaml"}}}}
	}
	return c.applied
}

func plan(c run.Changer, mod func(*run.Plan)) run.Plan {
	p := run.Plan{Path: "gragas test", Takes: true, Change: c, Next: "gragas test --apply"}
	if mod != nil {
		mod(&p)
	}
	return p
}

// TestAFormNamesOnlyAFlagItsCommandTakes: a flag the command lacks, or one
// written without its dashes, is refused with the command's path.
func TestAFormNamesOnlyAFlagItsCommandTakes(t *testing.T) {
	t.Parallel()
	ran := 0
	for _, c := range []struct {
		takes bool
		flag  string
		ok    bool
	}{{true, "--apply", true}, {false, "--apply", false}, {true, "apply", false}, {true, "--", false}} {
		_, err := run.NewForm(c.takes, "gragas test", "apply?", c.flag)
		if (err == nil) != c.ok || (err != nil && !strings.Contains(err.Error(), "gragas test")) {
			t.Errorf("%+v: err = %v", c, err)
		}
		ran++
	}
	if ran != 4 {
		t.Fatalf("ran %d of 4", ran)
	}
	if f, _ := run.NewForm(true, "x", "apply?", run.ApplyFlag); f.Prompt() != "apply? (--apply answers it in a script)" {
		t.Errorf("prompt = %q", f.Prompt())
	}
}

func TestACommandWithoutTheFlagDiesBeforeAnythingIsPlanned(t *testing.T) {
	t.Parallel()
	h := &host{}
	if code := run.Run(t.Context(), h, plan(&change{}, func(p *run.Plan) { p.Takes = false })); code != 1 || !strings.Contains(h.died, "does not take") || h.ended != nil {
		t.Fatalf("code %d, died %q, ended %+v", code, h.died, h.ended)
	}
}

func TestApplyingWritesAndEndsDoneNamingTheRun(t *testing.T) {
	t.Parallel()
	h := &host{}
	c := &change{applied: coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml", "b.yaml"}, Run: "r1"}}
	run.Run(t.Context(), h, plan(c, func(p *run.Plan) { p.Applying = true }))
	if !h.applied || h.ended.Word != model.Done || h.ended.What != "2 files written, run r1" || !slices.Equal(h.changes, []string{"wrote a.yaml", "wrote b.yaml"}) {
		t.Fatalf("%+v %v", h.ended, h.changes)
	}
}

// closer is a change whose applied run says more, as plugin upgrade's does.
type closer struct {
	change
	what, next string
}

func (c *closer) Closing() (string, string) { return c.what, c.next }

// TestAnAppliedCloserSaysWhatItLeftAndAFileRemovedIsNotWritten: the words of
// a Closer follow the count and its line is the next; a file the plan removed
// is recorded as removed and counted apart from the writes; a Closer with
// nothing to say adds nothing. Planted: the closing words dropped, a removal
// recorded as a write, or a removal counted as one.
func TestAnAppliedCloserSaysWhatItLeftAndAFileRemovedIsNotWritten(t *testing.T) {
	t.Parallel()
	out := coreapi.Outcome{Word: model.Done, Changes: []string{"new.yaml", "old.yaml"}, Run: "r1",
		Plan: model.Plan{Files: []model.Target{{Path: "new.yaml"}, {Path: "old.yaml", Before: "sha256:x", Delete: true}}}}
	h := &host{}
	c := &closer{applied: out, what: "p@2.0.0 is installed and not approved by this upgrade", next: "gragas plugin approve p@2.0.0"}
	run.Run(t.Context(), h, plan(c, func(p *run.Plan) { p.Applying = true }))
	if h.ended.What != "1 file written, 1 removed, run r1; p@2.0.0 is installed and not approved by this upgrade" || h.ended.Next != "gragas plugin approve p@2.0.0" {
		t.Errorf("ended %+v", h.ended)
	}
	if !slices.Equal(h.changes, []string{"wrote new.yaml", "removed old.yaml"}) {
		t.Errorf("changes = %v", h.changes)
	}
	quiet := &host{}
	run.Run(t.Context(), quiet, plan(&closer{applied: out}, func(p *run.Plan) { p.Applying = true }))
	if quiet.ended.What != "1 file written, 1 removed, run r1" || quiet.ended.Next != "" {
		t.Errorf("a closer with nothing to say ended %+v", quiet.ended)
	}
}

type noted struct{ change }

func (*noted) Notes() []string { return []string{"the file placed for x holds no rule"} }

// TestAnAppliedRunSaysTheNotesItsPlanHeld: an --apply run shows no plan, so a
// note the plan held is said after it, and not where the plan was not applied.
func TestAnAppliedRunSaysTheNotesItsPlanHeld(t *testing.T) {
	t.Parallel()
	done := coreapi.Outcome{Word: model.Done, Changes: []string{"new.yaml"}, Run: "r1"}
	h := &host{}
	run.Run(t.Context(), h, plan(&noted{change{applied: done}}, func(p *run.Plan) { p.Applying = true }))
	if !slices.Equal(h.said, []string{"the file placed for x holds no rule"}) {
		t.Errorf("said %q", h.said)
	}
	failed := &host{}
	run.Run(t.Context(), failed, plan(&noted{change{applied: coreapi.Outcome{Word: model.Failed}}}, func(p *run.Plan) { p.Applying = true }))
	if len(failed.said) != 0 {
		t.Errorf("a run that failed said %q", failed.said)
	}
}

// TestADryRunSaysAFileItWouldRemove: a delete target is "would remove", not
// "would replace". Planted: verbOf without its delete case.
func TestADryRunSaysAFileItWouldRemove(t *testing.T) {
	t.Parallel()
	h := &host{}
	run.Run(t.Context(), h, plan(&removes{}, nil))
	if !slices.Equal(h.changes, []string{"would remove old.yaml"}) {
		t.Errorf("changes = %v", h.changes)
	}
}

// removes previews a plan that removes one file.
type removes struct{ change }

func (*removes) Preview(context.Context) (coreapi.Outcome, bool) {
	return coreapi.Outcome{Plan: model.Plan{Files: []model.Target{{Path: "old.yaml", Before: "sha256:x", Delete: true}}}}, true
}

// TestNobodyToAskPrintsThePlanAndDeclines: the plan, the footer naming the
// flag and the word declined, with nothing asked.
func TestNobodyToAskPrintsThePlanAndDeclines(t *testing.T) {
	t.Parallel()
	h := &host{}
	run.Run(t.Context(), h, plan(&change{}, nil))
	if len(h.asked) != 0 || h.ended.Word != model.Declined || h.ended.Next != "gragas test --apply" || !slices.Equal(h.changes, []string{"would replace a.yaml"}) {
		t.Fatalf("%+v %v asked %v", h.ended, h.changes, h.asked)
	}
	if foot, ok := h.lead[len(h.lead)-1].(model.DryRunFooter); !ok || foot.Flag != "--apply" {
		t.Errorf("lead = %+v", h.lead)
	}
}

// TestAtATerminalAYesAppliesTheShownPlanAndAnythingElseDeclines, and a plan
// that moved while the person read is shown again and asked of again.
func TestAtATerminalAYesAppliesTheShownPlanAndAnythingElseDeclines(t *testing.T) {
	t.Parallel()
	done := coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml"}, Run: "r2"}
	for name, c := range map[string]struct {
		answers []string
		moves   int
		word    model.Word
		asked   int
	}{
		"yes":            {[]string{"Yes"}, 0, model.Done, 1},
		"no":             {[]string{"n"}, 0, model.Declined, 1},
		"the input ends": {nil, 0, model.Declined, 1},
		"it moved":       {[]string{"y", "y"}, 1, model.Done, 2},
	} {
		h := &host{answers: c.answers}
		run.Run(t.Context(), h, plan(&change{applied: done, moves: c.moves}, func(p *run.Plan) { p.Ask = true }))
		if h.ended.Word != c.word || len(h.asked) != c.asked {
			t.Errorf("%s: %+v asked %d", name, h.ended, len(h.asked))
		}
		if moved := slices.Contains(h.said, "The plan changed while you read it, and nothing was written. This is the plan now:"); moved != (c.moves > 0) {
			t.Errorf("%s: said %q", name, h.said)
		}
	}
}

func TestAFailureWithNoRecordEndsFailedWithTheBareWords(t *testing.T) {
	t.Parallel()
	h := &host{}
	c := &change{applied: coreapi.Outcome{Word: model.Failed, RolledBack: true}}
	run.Run(t.Context(), h, plan(c, func(p *run.Plan) { p.Applying = true }))
	if h.ended.Word != model.Failed || h.ended.What != "the run failed" {
		t.Fatalf("%+v", h.ended)
	}
}

// refusedRelease is the way on and the error of a project check over a release
// that is refused, for its copy, though the one the lock holds, holds no digest
// list, as a release gragas did not make.
func refusedRelease(t *testing.T) (string, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC))
	w.ReadTables(coreapi.LoadQueries())
	const source, said = "https://example.com/demo.git", "t2:1ee93231531bb2b6091cb30afbc44d374c0c3ea63ace5c80a18c91f636a579e8"
	root := w.Seed("app", map[string]string{
		".git":             "gitdir: elsewhere\n",
		".gragas/pin.json": `{"format":1,"rulebooks":[{"name":"demo","source":"` + source + `","version":"0.9.0"}],"tags":["part:go"]}` + "\n",
		".gragas/lock.json": `{"format":5,"gragas":{"sums":{"darwin_arm64":"` + said[3:] +
			`","linux_amd64":"` + said[3:] + `","linux_arm64":"` + said[3:] + `","windows_amd64":"` + said[3:] + `"},"version":"1.0.0"},"rulebooks":[{"commit":"","files":[{"digest":"sha256:29969b29040148fd526aedec66419eb967d4a5369fc3e870148f512ef1f68f0a","path":"rulebook.json"}],` +
			`"fingerprint":"` + said + `","package":"","plugins":[],"release":"demo","version":"0.9.0"}],"tools":[],"written":[]}` + "\n",
	})
	w.Seed("/releases", nil)
	w.SeedRelease(source, "v0.9.0", map[string]string{"rulebook.json": `{"contract":3,"name":"demo","version":"0.9.0"}` + "\n"})
	w.SeedTag(source, "v0.9.0", strings.Repeat("ab", 20), porttest.TagMessage("demo", "0.9.0", said))
	// the copy is in the releases cache, which a check reads and never fills
	if _, err := w.Ports().Medium.Release(t.Context(), source, "0.9.0"); err != nil {
		t.Fatal(err)
	}
	ask := coreapi.ProjectAsk{
		Releases: coreapi.Releases{Cache: "/releases", Contracts: w.Ports().Schema, Fetch: true},
		Files:    coreapi.ProjectNames{Lock: ".gragas/lock.json"},
	}
	_, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", ask)
	if !coreapi.RefusedRelease(err) {
		t.Fatalf("got %v, want a release refused", err)
	}
	return coreapi.NextOf(err, ""), err
}

// TestAFailureOverAReleaseRefusedEndsRefused: a plan that a release refused
// stopped, and a run put back whole after one, end refused naming the run, and
// the second says every file was put back; a run not put back, and one a fault
// stopped, end failed. The cause is said each time. Planted failure: a refused
// run that says nothing of the files it had written, or a run left open that
// ends refused.
func TestAFailureOverAReleaseRefusedEndsRefused(t *testing.T) {
	t.Parallel()
	next, refused := refusedRelease(t)
	over := fmt.Errorf("make the plan: %w", refused)
	for name, c := range map[string]struct {
		kind  model.Kind
		cause error
		back  bool
		word  model.Word
		what  string
	}{
		"in the plan":       {kind: "plan", cause: over, word: model.Refused, what: "run r1 was refused (plan)"},
		"put back":          {kind: "goal", cause: over, back: true, word: model.Refused, what: "run r1 was refused (goal), and every file was put back as it was"},
		"not put back":      {kind: "write", cause: over, word: model.Failed, what: "run r1 failed (write)"},
		"a fault":           {kind: "plan", cause: errors.New("input/output error"), word: model.Failed, what: "run r1 failed (plan)"},
		"a fault, put back": {kind: "write", cause: errors.New("input/output error"), back: true, word: model.Failed, what: "run r1 failed (write), and every file was put back as it was"},
	} {
		f, err := model.NewFailure(c.kind, "r1")
		if err != nil {
			t.Fatal(err)
		}
		h := &host{}
		run.Run(t.Context(), h, plan(&change{applied: coreapi.Outcome{Word: model.Failed, Failure: &f, Cause: c.cause, RolledBack: c.back}}, func(p *run.Plan) { p.Applying = true }))
		way := ""
		if c.word == model.Refused {
			way = next
		}
		if h.ended.Word != c.word || h.ended.What != c.what || h.ended.Next != way || !slices.Equal(h.diag, []string{"error: " + c.cause.Error()}) {
			t.Errorf("%s: ended %+v, said %q; want %s, %q, next %q", name, h.ended, h.diag, c.word, c.what, way)
		}
	}
}

// unwritten is a change that binds tools no plugin writes a preset for.
type unwritten struct {
	change
	tools []string
}

func (u *unwritten) PresetsUnwritten() []string { return u.tools }

// TestAnApplyThatBindsAToolNoPluginWritesEndsNotReady: the record
// is written and the preset is not, so the run ends not ready naming the tools
// and the install line; a change that leaves none unwritten ends done.
func TestAnApplyThatBindsAToolNoPluginWritesEndsNotReady(t *testing.T) {
	t.Parallel()
	applied := coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml"}, Run: "r1"}
	h := &host{}
	run.Run(t.Context(), h, plan(&unwritten{applied: applied, tools: []string{"lint-a", "lint-b"}}, func(p *run.Plan) { p.Applying = true }))
	if !h.applied || h.ended.Word != model.NotReady || h.ended.Next != "gragas plugin add <folder>" ||
		h.ended.What != "1 file written, run r1; no installed plugin writes a preset for lint-a, lint-b" {
		t.Fatalf("%+v", h.ended)
	}
	h = &host{}
	run.Run(t.Context(), h, plan(&unwritten{applied: applied}, func(p *run.Plan) { p.Applying = true }))
	if h.ended.Word != model.Done {
		t.Fatalf("%+v", h.ended)
	}
}

// adding is a change that answers the folders of what it placed.
type adding struct {
	change
	folders []string
	hidden  bool
}

func (a *adding) AddPlaced(model.Root, []string, func(string) string) ([]string, bool) {
	return a.folders, a.hidden
}

// TestAnApplyThatPlacesFilesSaysToAddThemToGit: check holds a placed file only
// once git tracks it, so a run that wrote one ends on the line that adds them,
// and on words where no line can carry the folders.
//
// Risk: the next check fails, and nothing said to add the files.
func TestAnApplyThatPlacesFilesSaysToAddThemToGit(t *testing.T) {
	t.Parallel()
	applied := coreapi.Outcome{Word: model.Done, Changes: []string{"a.yaml"}, Run: "r1"}
	line := func(argv []string) (string, error) {
		if strings.Contains(argv[len(argv)-1], "\n") {
			return "", model.ErrInWords
		}
		return strings.Join(argv, " "), nil
	}
	const words = "1 file written, run r1; add the files placed in each .gragas/presets folder to git"
	for name, c := range map[string]struct {
		folders    []string
		hidden     bool
		what, next string
	}{
		"none placed":     {what: "1 file written, run r1"},
		"a line":          {folders: []string{"x"}, what: "1 file written, run r1", next: "git add -- x"},
		"a hidden folder": {hidden: true, what: words},
		"no line for it":  {folders: []string{"a\nb"}, what: words},
	} {
		h := &host{}
		run.Run(t.Context(), h, plan(&adding{applied: applied, folders: c.folders, hidden: c.hidden}, func(p *run.Plan) { p.Applying, p.Line = true, line }))
		if h.ended.Word != model.Done || h.ended.What != c.what || h.ended.Next != c.next {
			t.Errorf("%s: %+v, want %q, next %q", name, h.ended, c.what, c.next)
		}
	}
}

// TestAPlanOnlyAskedNamesNoFlagThatAppliesIt: a fresh copy's yes is given at a
// terminal alone. Risk: a script told to type --apply, which would not ask.
func TestAPlanOnlyAskedNamesNoFlagThatAppliesIt(t *testing.T) {
	t.Parallel()
	only := func(p *run.Plan) { p.OnlyAsked, p.Next = true, "" }
	h := &host{}
	run.Run(t.Context(), h, plan(&change{}, only))
	if len(h.asked) != 0 || h.ended.Word != model.Declined || h.ended.Next != "" || !strings.Contains(h.ended.What, "only after a yes at a terminal") {
		t.Fatalf("nobody to ask: %+v asked %v", h.ended, h.asked)
	}
	if slices.ContainsFunc(h.lead, func(b model.Block) bool { _, is := b.(model.DryRunFooter); return is }) {
		t.Errorf("lead = %+v, want no footer", h.lead)
	}
	for answer, word := range map[string]model.Word{"y": model.Done, "n": model.Declined} {
		h := &host{answers: []string{answer}}
		run.Run(t.Context(), h, plan(&change{applied: coreapi.Outcome{Word: model.Done, Run: "r1"}}, func(p *run.Plan) { only(p); p.Ask = true }))
		if h.ended.Word != word || !slices.Equal(h.asked, []string{"apply?"}) {
			t.Errorf("%s: %+v asked %q", answer, h.ended, h.asked)
		}
	}
}
