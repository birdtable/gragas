package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	listOf080 = "format: 1\nwithdrawn:\n  - release: 0.8.0\n    reason: a rule that refuses good code\n    date: 2026-12-01\n"
	listOf090 = "format: 1\nwithdrawn:\n  - release: 0.9.0\n    reason: a rule that refuses good code\n    date: 2026-12-01\n"
)

// sectionLines is the lines of p's sections under title.
func sectionLines(p model.Plan, title string) string {
	var out []string
	for _, s := range p.Sections {
		if s.Title == title {
			out = append(out, s.Lines...)
		}
	}
	return strings.Join(out, "\n")
}

// TestProjectInitKeepsTheWithdrawnListInTheStateFileItWrites: init reads the
// list at the tip of the source, the plan says what the state file will hold,
// and a yes writes it there, so the first check after it has nothing to add.
// Planted failure: the state file written empty.
func TestProjectInitKeepsTheWithdrawnListInTheStateFileItWrites(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf080))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	state, _ := w.File(root, ".gragas/state.json")
	if !strings.Contains(state, `"format":2`) || !strings.Contains(state, "2026-12-08") || !strings.Contains(state, `"0.8.0"`) {
		t.Errorf("state file = %q; want the list read today, withdrawing 0.8.0", state)
	}
	said := ""
	for _, c := range out.Plan.Delta.Changes {
		if c.Entity == "file:.gragas/state.json" {
			said = c.After
		}
	}
	if !strings.Contains(said, "2026-12-08") || !strings.Contains(said, "0.8.0") {
		t.Errorf("the plan says of the state file %q; want what it will hold", said)
	}
}

// TestProjectInitWithAListItCannotReadWritesAnEmptyStateFileAndSaysWhy: a
// source out of reach leaves the list not checked: init ends done, the state
// file holds nothing and a warning says why. Planted failure: init not ready,
// or today written as a fetch that was not made.
func TestProjectInitWithAListItCannotReadWritesAnEmptyStateFileAndSaysWhy(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf080))
	w.Unreachable(bookFrom)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	if state, _ := w.File(root, ".gragas/state.json"); strings.TrimSpace(state) != `{"format":2}` {
		t.Errorf("state file = %q; want it holding nothing", state)
	}
	if said := sectionLines(out.Plan, "warning"); !strings.Contains(said, "withdrawn: not checked on this machine: ") {
		t.Errorf("the warning says %q; want the list not checked and why", said)
	}
}

// TestProjectInitRefusesAWithdrawnListThatFetchRefuses: a list that breaks
// its format is refused and nothing is written. Planted failure: a refused
// list read as none.
func TestProjectInitRefusesAWithdrawnListThatFetchRefuses(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine("format: 1\nwithdrawn: nothing\n"))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("ends %s, %v; want it refused", out.Word, out.Cause)
	}
	if said := out.Refusal.Observed(); !strings.Contains(said, "withdrawn.json") {
		t.Errorf("the refusal says %q; want the list named", said)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a refused init wrote %v", got)
	}
}

// TestProjectInitRefusesAWithdrawnReleaseAsUpgradeDoes: --version of a release
// the list withdraws is refused in upgrade's words, and nothing is written.
// Planted failure: the list read and not asked about the release.
func TestProjectInitRefusesAWithdrawnReleaseAsUpgradeDoes(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf090))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("ends %s, %v; want it refused", out.Word, out.Cause)
	}
	want := `release 0.9.0 is withdrawn, 2026-12-01, and is given on the command: "a rule that refuses good code"`
	if said := out.Refusal.Observed(); said != want {
		t.Errorf("the refusal says %q, want %q", said, want)
	}
	if hint := out.Refusal.Hint(); !strings.Contains(hint, "--version") {
		t.Errorf("the hint is %q; want another release named with --version", hint)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("a refused init wrote %v", got)
	}
}

// TestProjectInitOverAKeptPinWarnsAsCheckDoesAndLeavesTheStateFile: a pin with
// no lock names its release already, so a list that withdraws it warns in
// check's words and init goes on; a state file that is there stays as it is.
// Planted failure: the kept pin refused, or the state file written over.
func TestProjectInitOverAKeptPinWarnsAsCheckDoesAndLeavesTheStateFile(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	const held = `{"format":2}` + "\n"
	kept := w.Seed("kept", map[string]string{".gragas/pin.json": pin, ".gragas/state.json": held})
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf090))
	out := newProjectInit(t, w, kept, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	want := "warning: release 0.9.0 is withdrawn, as the list read on 2026-12-08 says"
	if said := sectionLines(out.Plan, "warning"); !strings.Contains(said, want) {
		t.Errorf("the warning says %q, want %q", said, want)
	}
	if state, _ := w.File(kept, ".gragas/state.json"); state != held {
		t.Errorf("state file = %q; want it left as %q", state, held)
	}
}

// TestProjectInitWarnsOfAnArchivedRulebookAsCheckDoes: a list that names an
// archive warns in check's words and init ends done. Planted failure: the
// archive kept in the state file and not said.
func TestProjectInitWarnsOfAnArchivedRulebookAsCheckDoes(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf080+"archived:\n  successor: https://example.com/next.git\n  date: 2026-12-02\n"))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	want := `warning: the rulebook fixture-parent is archived, as the list read on 2026-12-08 says: it takes no further changes; the list names the successor "https://example.com/next.git", archived on 2026-12-02`
	if said := sectionLines(out.Plan, "warning"); !strings.Contains(said, want) {
		t.Errorf("the warning says %q, want %q", said, want)
	}
}

// TestProjectInitWarnsOfAnArchivedRelease: a release whose own identity says
// the rulebook is archived warns in check's words. Planted failure: only the
// list asked.
func TestProjectInitWarnsOfAnArchivedRelease(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	book.Identity.Kind = "archived"
	w, root, f := projectInitWorld(t, bookText(t, book))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	want := "warning: the rulebook fixture-parent is archived: it takes no further changes"
	if said := sectionLines(out.Plan, "warning"); said != want {
		t.Errorf("the warning says %q, want %q", said, want)
	}
}

// TestProjectInitHoldsAReleaseToTheCachedList: a source out of reach whose tip
// was read before warns that the list was not read today, and still refuses a
// release that list withdraws. Planted failure: a cached list taken as read
// today, or not asked about the release.
func TestProjectInitHoldsAReleaseToTheCachedList(t *testing.T) {
	t.Parallel()
	cached := func(list string) (*porttest.World, model.Root, coreapi.ProjectInit) {
		w, root, f := projectInitWorld(t, followed(t))
		w.CommitTip(bookFrom, "withdrawn.json", jsonLine(list))
		if _, err := w.Ports().Medium.Withdrawn(t.Context(), bookFrom); err != nil {
			t.Fatal(err)
		}
		w.Unreachable(bookFrom)
		return w, root, f
	}
	w, root, f := cached(listOf080)
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	want := "withdrawn: not checked on this machine: the source of fixture-parent could not be reached"
	if said := sectionLines(out.Plan, "warning"); said != want {
		t.Errorf("the warning says %q, want %q", said, want)
	}
	w, root, f = cached(listOf090)
	out = newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "release 0.9.0 is withdrawn") {
		t.Fatalf("ends %s, %v; want the cached list's withdrawal refused", out.Word, out.Cause)
	}
}

// TestProjectInitHoldsTheListToWhatTheStateFileKeeps: a list that drops a
// release the state file holds is refused over a kept pin, as fetch refuses
// it, and the file stays. Planted failure: the list read against an empty
// state.
func TestProjectInitHoldsTheListToWhatTheStateFileKeeps(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf080))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("ends %s, %v", out.Word, out.Cause)
	}
	pin, _ := w.File(root, ".gragas/pin.json")
	state, _ := w.File(root, ".gragas/state.json")
	kept := w.Seed("kept", map[string]string{".gragas/pin.json": pin, ".gragas/state.json": state})
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine("format: 1\nwithdrawn: []\n"))
	out := newProjectInit(t, w, kept, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "a withdrawal is never taken back") {
		t.Fatalf("ends %s, %v; want the rewritten list refused", out.Word, out.Cause)
	}
	if now, _ := w.File(kept, ".gragas/state.json"); now != state {
		t.Errorf("state file = %q; want it left as %q", now, state)
	}
}

// TestProjectInitIsNotReadyOnANewerWithdrawnList: a list in a newer format
// ends not ready, as upgrade ends on it, and names what to install. Planted
// failure: the read's error passed on as a failure.
func TestProjectInitIsNotReadyOnANewerWithdrawnList(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine("format: 2\nwithdrawn: []\n"))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.NotReady {
		t.Fatalf("ends %s, %v; want it not ready", out.Word, out.Cause)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("an init that is not ready wrote %v", got)
	}
}

// Planted failure: init's refusal says the reason a private rulebook's list
// gives.
func TestProjectInitHoldsBackAPrivateRulebooksWithdrawalReason(t *testing.T) {
	t.Parallel()
	book := followedBook(t)
	book.Identity.Private = true
	w, root, f := projectInitWorld(t, bookText(t, book))
	w.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf090))
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Refused || out.Refusal == nil {
		t.Fatalf("ends %s, %v; want it refused", out.Word, out.Cause)
	}
	if said := out.Refusal.Observed(); strings.Contains(said, "refuses good code") || !strings.Contains(said, model.HeldText) {
		t.Errorf("the refusal says %q, want the reason held", said)
	}
}
