package coreapi_test

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	ignoreFile = ".gragas/.gitignore"
	ignoreSays = "state.json\nholds.json\nruns/\n"
	stateLine  = ".gragas/state.json"
	runsLine   = ".gragas/runs/"
	holdsLine  = ".gragas/holds.json"
)

// namesIgnoreFile is whether the plan has its line for the .gitignore.
func namesIgnoreFile(changes []model.Change) bool {
	return slices.ContainsFunc(changes, func(c model.Change) bool { return c.Entity == "file:"+ignoreFile })
}

// ignoreLines is what the printed wiring of a project at root asks the person
// to ignore.
func ignoreLines(t *testing.T, w *porttest.World, root model.Root) []string {
	t.Helper()
	got, err := coreapi.ProjectWiringOf(t.Context(), w.Ports(), releasedBy(t, w, coreapi.ProjectWiringAsk{Root: root, Ignore: ".gragas/state.json", Line: markedLine}))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range got.Lines {
		if l.Kind == model.WiringIgnore {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestProjectInitWritesTheStateFilesGitignoreOnlyWhereItIsMissing: a missing
// file is written and named in the plan, and no ignore line is printed. A file
// that is there stays as it is and the plan has no line for it; a line is
// printed for the state file and one for the recorded runs, unless the file
// names it.
// Planted failure: a project's own file written over, a link written through,
// or the person told nothing where gragas writes nothing.
func TestProjectInitWritesTheStateFilesGitignoreOnlyWhereItIsMissing(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		there, link string
		lines       []string
	}{
		"missing":                    {},
		"names all three":            {there: "cache/\n/state.json\n/holds.json\n/runs/\n"},
		"names the state file":       {there: "cache/\n/state.json\n", lines: []string{holdsLine, runsLine}},
		"names the runs":             {there: "runs\n", lines: []string{stateLine, holdsLine}},
		"lacks the holds file alone": {there: "state.json\nruns/\n", lines: []string{holdsLine}},
		"names something else":       {there: "cache/\nruns/a\n", lines: []string{stateLine, holdsLine, runsLine}},
		"takes the name back":        {there: "!state.json\nholds.json\nruns/\n", lines: []string{stateLine}},
		"takes it back later":        {there: "holds.json\nruns/\nstate.json\n!/state.json\n", lines: []string{stateLine}},
		"takes the holds file back":  {there: "state.json\nholds.json\nruns/\n!holds.json\n", lines: []string{holdsLine}},
		"names it again later":       {there: "!state.json\nstate.json\nholds.json\nruns/\n"},
		"takes the runs back later":  {there: "state.json\nholds.json\nruns/\n!/runs\n", lines: []string{runsLine}},
		"names the runs again":       {there: "state.json\nholds.json\n!runs/\n/runs\n"},
		"is a link":                  {link: "../notes", lines: []string{stateLine, holdsLine, runsLine}},
		"is a link to no file":       {link: "../nothing", lines: []string{stateLine, holdsLine, runsLine}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := projectInitWorld(t, followed(t))
			files := map[string]string{"notes": "kept\n"}
			if c.there != "" {
				files[ignoreFile] = c.there
			}
			w.Seed("proj", files)
			if c.link != "" {
				w.Link(root, ignoreFile, c.link)
			}
			written := c.there == "" && c.link == ""
			if got := ignoreLines(t, w, root); !slices.Equal(got, c.lines) {
				t.Errorf("before the run the ignore lines are %q, want %q", got, c.lines)
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word != model.Done || out.Nothing {
				t.Fatalf("outcome = %+v", out)
			}
			if got := namesIgnoreFile(out.Plan.Delta.Changes); got != written {
				t.Errorf("the plan has a line for the file: %v, want %v: %+v", got, written, out.Plan.Delta.Changes)
			}
			got, there := w.File(root, ignoreFile)
			switch {
			case written && got != ignoreSays:
				t.Errorf("the file holds %q, want %q", got, ignoreSays)
			case c.there != "" && got != c.there:
				t.Errorf("the project's file holds %q, want %q", got, c.there)
			case c.link != "" && there:
				t.Errorf("a file of its own stands where the link was, holding %q", got)
			}
			if kept, _ := w.File(root, "notes"); kept != "kept\n" {
				t.Errorf("notes holds %q", kept)
			}
			if _, there := w.File(root, "nothing"); there {
				t.Error("the link was written through")
			}
		})
	}
}

// TestAProjectInitThatEndsEarlyLeavesNoStateFilesGitignore: a run whose first
// write fails after it is made is rolled back, the .gitignore with it.
func TestAProjectInitThatEndsEarlyLeavesNoStateFilesGitignore(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	ports := w.Ports()
	ports.FileJournal = failingJournal{ports.FileJournal}
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema, Fetch: true}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	ch, err := coreapi.InitProject(ports, root, f, l, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	out := ch.Apply(t.Context(), "")
	if out.Word != model.Failed || !out.RolledBack {
		t.Fatalf("outcome = %+v, want failed and rolled back", out)
	}
	if got := filesOf(t, w, root); len(got) != 0 {
		t.Errorf("the run left %v", got)
	}
	if _, there := w.File(root, ignoreFile); there {
		t.Error("the run left the .gitignore")
	}
}

// TestProjectInitRunAgainWritesOnlyTheStateFilesGitignoreThatIsGone: a
// project set up already gets the file back, and nothing else.
func TestProjectInitRunAgainWritesOnlyTheStateFilesGitignoreThatIsGone(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("outcome = %+v", out)
	}
	if err := w.Ports().Writer.Remove(root, ignoreFile); err != nil {
		t.Fatal(err)
	}
	lock, _ := w.File(root, ".gragas/lock.json")
	out := initAgain(t, w, root, f, "run-2").Apply(t.Context(), "")
	if out.Word != model.Done || out.Nothing || len(out.Plan.Delta.Changes) != 1 || !namesIgnoreFile(out.Plan.Delta.Changes) {
		t.Fatalf("outcome = %+v, want the one file written", out)
	}
	if got, _ := w.File(root, ignoreFile); got != ignoreSays {
		t.Errorf("the file holds %q", got)
	}
	if got, _ := w.File(root, ".gragas/lock.json"); got != lock {
		t.Errorf("the lock changed:\n%s", got)
	}
	if out := initAgain(t, w, root, f, "run-3").Apply(t.Context(), ""); !out.Nothing {
		t.Errorf("a third run = %+v, want nothing to do", out)
	}
}

// initAgain is a later run of the project form, under a run id of its own.
func initAgain(t *testing.T, w *porttest.World, root model.Root, f coreapi.ProjectInit, run string) *coreapi.Change {
	t.Helper()
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	ch, err := coreapi.InitProject(w.Ports(), root, f, l, run, "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	return ch
}

// appearing is a Tree at which someone else makes the .gitignore right after
// it was read as missing: after the plan is read and before the write.
type appearing struct {
	port.Tree
	w     *porttest.World
	armed bool
}

func (a *appearing) Read(root model.Root, p string) ([]byte, error) {
	b, err := a.Tree.Read(root, p)
	if a.armed && p == ignoreFile && errors.Is(err, fs.ErrNotExist) {
		a.armed = false
		if werr := a.w.Ports().Writer.Replace(root, ignoreFile, []byte("theirs\n")); werr != nil {
			return nil, werr
		}
	}
	return b, err
}

// leftToThem holds the run to ending refused over the file that appeared, with
// the file as it was made.
func leftToThem(t *testing.T, w *porttest.World, root model.Root, out coreapi.Outcome) {
	t.Helper()
	if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), ignoreFile) {
		t.Errorf("outcome = %+v (%v), want it refused over %s", out, out.Refusal, ignoreFile)
	}
	if got, _ := w.File(root, ignoreFile); got != "theirs\n" {
		t.Errorf("the file holds %q", got)
	}
}

// TestAProjectInitWritesNoStateFilesGitignoreOverOneThatAppeared: a file
// made between the plan and the write stays, and nothing else is written.
func TestAProjectInitWritesNoStateFilesGitignoreOverOneThatAppeared(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorld(t, followed(t))
	ports := w.Ports()
	ports.Tree = &appearing{Tree: ports.Tree, w: w, armed: true}
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema, Fetch: true}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	ch, err := coreapi.InitProject(ports, root, f, l, "run-1", "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	leftToThem(t, w, root, ch.Apply(t.Context(), ""))
	if _, there := w.File(root, ".gragas/pin.json"); there {
		t.Error("a refused run wrote the pin")
	}
}

// TestAnUpgradePlanPrintsTheStateFilesGitignoreFirst: the printed section
// names the file, first, as it is written first.
// Planted failure: a yes given to a plan that leaves out a file it writes.
func TestAnUpgradePlanPrintsTheStateFilesGitignoreFirst(t *testing.T) {
	t.Parallel()
	_, plan, r, err := upgraded(t, upMoved(t, waiversText(t, threeWaivers())))
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a plan", r, err)
	}
	var got []string
	for _, s := range plan.Sections {
		if s.Title == project.UpgradeWritten {
			got = s.Lines
		}
	}
	if len(got) == 0 || !strings.HasPrefix(got[0], ignoreFile+": ") {
		t.Errorf("what is written where = %q, want %s first", got, ignoreFile)
	}
	if !namesIgnoreFile(plan.Delta.Changes) {
		t.Errorf("the delta = %+v, want the file in it", plan.Delta.Changes)
	}
}

// TestAnUpgradeWritesNoStateFilesGitignoreOverOneThatAppeared: the same for
// upgrade, whose lock stays at the release it was at.
func TestAnUpgradeWritesNoStateFilesGitignoreOverOneThatAppeared(t *testing.T) {
	t.Parallel()
	u := upMoved(t, waiversText(t, threeWaivers()))
	w := upWorld(t, u)
	ports := w.Ports()
	tree := &appearing{Tree: ports.Tree, w: w}
	ports.Tree = tree
	ch, r, err := upgradeWith(t, ports, w, u)
	if r != nil || err != nil {
		t.Fatalf("got %+v, %v; want a change", r, err)
	}
	lock, _ := w.File(upRepo, upLock)
	tree.armed = true
	leftToThem(t, w, upRepo, ch.Apply(t.Context(), ""))
	if got, _ := w.File(upRepo, upLock); got != lock {
		t.Errorf("a refused run changed the lock:\n%s", got)
	}
}
