package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestInitMovesThePartsOfASetUpProject: over a project init set up, a form
// that moves the parts writes the pin with the new ones and makes the lock of
// the same release again. It leaves the state file as it is.
// Risk: a project whose parts can be changed only by hand, or a move that
// takes it to another release unasked.
func TestInitMovesThePartsOfASetUpProject(t *testing.T) {
	t.Parallel()
	w, _, f := placingWorld(t, placingRelease(t))
	root := w.Seed("proj", map[string]string{})
	hosted(w, root)
	f.Parts = []string{"base"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	const place = `"package":"node_modules/house-rules"`
	lock, _ := w.File(root, ".gragas/lock.json")
	if err := w.Ports().Writer.Replace(root, ".gragas/lock.json", []byte(strings.Replace(lock, `"package":""`, place, 1))); err != nil {
		t.Fatal(err)
	}
	before := heldFiles(t, w, root)
	f.Parts, f.Moves = []string{"base", "std"}, true
	if _, moves := coreapi.PartsToMove(w.Ports(), root, f.Parts, nil, nil); !moves {
		t.Fatal("new parts are no move")
	}
	if _, moves := coreapi.PartsToMove(w.Ports(), root, []string{"base"}, nil, nil); moves {
		t.Fatal("the pin's own parts are a move")
	}
	other := f
	other.Version = "9.9.9"
	if out, ok := newProjectInit(t, w, root, other, true).Preview(t.Context()); ok {
		t.Fatalf("another version is planned: %+v", out)
	}
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out)
	}
	if said := strings.Join(out.Plan.Sections[0].Lines, "\n"); !strings.Contains(said, "its parts were base") {
		t.Errorf("the plan says\n%s", said)
	}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done || done.Nothing {
		t.Fatalf("ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	now := heldFiles(t, w, root)
	if pin := now[".gragas/pin.json"]; !strings.Contains(pin, `"part:std"`) {
		t.Errorf("the pin is %s", pin)
	}
	if now[".gragas/state.json"] != before[".gragas/state.json"] {
		t.Error("the state file changed")
	}
	if lock := now[".gragas/lock.json"]; !strings.Contains(lock, f.ContentHash) || !strings.Contains(lock, place) {
		t.Errorf("the lock is %s", lock)
	}
	if !slices.Contains(f.Parts, "std") {
		t.Fatal("the form was changed")
	}
}

// TestAMoveOfThePartsNeedsTheLockOfThePin: over a lock that holds another
// release than the pin names, a move ends not ready and writes nothing, and
// over one that holds the release to another fingerprint it is refused.
// Risk: a move that takes a project to another release unasked.
func TestAMoveOfThePartsNeedsTheLockOfThePin(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		move func(*model.LockRecord)
		ends model.Word
	}{
		"another version":     {func(l *model.LockRecord) { l.Head().Version = "0.0.1" }, model.NotReady},
		"another fingerprint": {func(l *model.LockRecord) { l.Head().Fingerprint = "t2:" + strings.Repeat("0", 64) }, model.Refused},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, f := placingWorld(t, placingRelease(t))
			root := w.Seed("proj", map[string]string{})
			hosted(w, root)
			f.Parts = []string{"base"}
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
				t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			files := heldFiles(t, w, root)
			lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(files[".gragas/lock.json"]))
			if err != nil {
				t.Fatal(err)
			}
			c.move(&lock)
			other, err := project.WriteLockRecord(lock)
			if err != nil {
				t.Fatal(err)
			}
			files[".gragas/lock.json"] = string(other)
			// no hash is typed, so the lock's release alone stops the move
			f.ContentHash = ""
			w.Seed(string(root), files)
			before := heldFiles(t, w, root)
			f.Parts, f.Moves = []string{"base", "std"}, true
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != c.ends {
				t.Errorf("it ends %s: %+v, %v, want %s", done.Word, done.Refusal, done.Cause, c.ends)
			}
			asBefore(t, before, heldFiles(t, w, root))
		})
	}
}

// TestAMoveOfThePartsPrintsTheLinesOfTheNewToolsAlone: a move asks for the
// lines of the tools the new parts need and the old ones did not, so a move to
// the parts it has beside none asks for none of theirs.
// Risk: a move that has a project add the lines of its tools a second time.
func TestAMoveOfThePartsPrintsTheLinesOfTheNewToolsAlone(t *testing.T) {
	t.Parallel()
	tree := placingRelease(t)
	// a tool the set up uses, so the move has one it must not ask for again
	book := followedBook(t)
	own := book.Rules[0]
	own.ID, own.Bindings = "base.own.1", slices.Clone(own.Bindings)
	own.Bindings[0].Tool = "standin"
	book.Rules = append(book.Rules, own)
	tree[format.RulebookFile] = releaseJSON(bookText(t, book))
	w, _, f := placingWorld(t, tree)
	root := w.Seed("proj", map[string]string{})
	hosted(w, root)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	f.Parts = []string{"base"}
	had := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{}).Tools
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	f.Parts = []string{"base", "std"}
	all := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{}).Tools
	f.Moves = true
	want := slices.DeleteFunc(slices.Clone(all), func(tool string) bool { return slices.Contains(had, tool) })
	if got := f.Releasing(t.Context(), w.Ports(), root, coreapi.ProjectWiringAsk{}).Tools; len(had) == 0 || !slices.Equal(got, want) {
		t.Errorf("a move asks for %q, want %q: the set up had %q, the new parts use %q", got, want, had, all)
	}
}

// TestAMoveOfThePartsKeepsThePublishers: a move of the parts leaves the
// publishers the pin names as they are. Over a pin that lacks the publisher of
// a check, it is refused with nothing written, and with that yes the pin takes
// the new parts and the name, and the history the check.
// Risk: a move that drops a yes, or that takes a check nobody said yes to.
func TestAMoveOfThePartsKeepsThePublishers(t *testing.T) {
	t.Parallel()
	check := bookCheck{name: "no-dots", publisher: "birch", text: "b"}
	w, _, f := placingWorld(t, withChecks(t, placingRelease(t), check))
	root := w.Seed("proj", map[string]string{})
	hosted(w, root)
	f.Parts, f.Publishers = []string{"base"}, []string{"birch"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	f.Parts, f.Publishers, f.Moves = []string{"base", "std"}, nil, true
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done || done.Nothing {
		t.Fatalf("the move ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	if pin := heldFiles(t, w, root)[pinFile]; publishersNamed(pin) != ",\n      \"publishers\": [\n        \"birch\"\n      ]" {
		t.Errorf("the pin is %s", pin)
	}

	files := heldFiles(t, w, root)
	files[pinFile] = strings.Replace(files[pinFile], publishersNamed(files[pinFile]), "", 1)
	w.Seed(string(root), files)
	f.Parts = []string{"base"}
	before := heldFiles(t, w, root)
	if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Refused || !strings.Contains(said(out.Refusal), "--publisher birch") {
		t.Errorf("with no yes it ends %+v, want refused with the way to say it", out)
	}
	asBefore(t, before, heldFiles(t, w, root))

	f.Publishers = []string{"birch"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("with the yes it ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	if got := publishersIn(t, w, root); got != "birch" {
		t.Errorf("the pin names %q, want birch", got)
	}
	added, _ := strings.CutPrefix(heldFiles(t, w, root)[format.ProjectHistoryFile], before[format.ProjectHistoryFile])
	if !strings.Contains(added, "publisher:birch check:no-dots") {
		t.Errorf("the history gained\n%s", added)
	}
}

// TestAMoveOfThePartsSaysWhichTagsStay: a move that names parts alone says in
// the plan which tags of other dimensions stay, and the pin keeps them.
// Risk: a person who reads the list as whole and thinks a kind is gone.
func TestAMoveOfThePartsSaysWhichTagsStay(t *testing.T) {
	t.Parallel()
	w, _, f := placingWorld(t, placingReleaseOf(t, withKinds(t)))
	root := w.Seed("proj", map[string]string{})
	hosted(w, root)
	f.Parts, f.Kinds = []string{"base", "std"}, []string{"go"}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	f.Parts, f.Kinds, f.Moves = []string{"base"}, nil, true
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out)
	}
	if said := out.Plan.Sections[0].Lines; !slices.Contains(said, "its other tags stay: kind:go") {
		t.Errorf("the plan says\n%s", strings.Join(said, "\n"))
	}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	if pin := heldFiles(t, w, root)[".gragas/pin.json"]; !strings.Contains(pin, `"kind:go"`) || strings.Contains(pin, `"part:std"`) {
		t.Errorf("the pin is %s", pin)
	}
}
