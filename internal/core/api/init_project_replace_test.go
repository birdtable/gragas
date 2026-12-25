package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// sourceTree is a rulebook's source, as a tag made before gragas release holds
// it: no bundle.
func sourceTree() map[string]string {
	return map[string]string{"rulebook.yaml": "format: 3\nname: fixture-parent\n"}
}

const signingKey = "SHA256:" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

// handPin is a pin written by hand to version 0.8.0 of the stand-in, held to
// hash.
func handPin(hash string) string {
	return `{"content_hash":"` + hash + `","format":1,"key":"` + signingKey + `","rulebook":"fixture-parent","source":"` + bookFrom +
		`","tags":["part:base","kind:library"],"version":"0.8.0"}` + "\n"
}

// pinnedByHand is projectInitWorld with files in the project, and a tag v0.8.0
// at the source that holds tree.
func pinnedByHand(t *testing.T, tree, files map[string]string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, _, f := projectInitWorld(t, followed(t))
	w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", tree)
	return w, w.Seed("proj", files), f
}

// namedViews is what a pin holds that names the place views.
const namedViews = `"places":{"views":["a/**"]},`

// handPinNaming is handPin to the rulebook's source, with namedViews.
func handPinNaming() string {
	return strings.Replace(handPin(porttest.TreeSum(sourceTree())), `"rulebook"`, namedViews+`"rulebook"`, 1)
}

// declareViews has each release w holds declare the place views.
func declareViews(w *porttest.World) {
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		book.Vocabulary.Places = []model.Place{{ID: "views", Shape: "paths", Line: "where the views lie", Example: `["a/**"]`}}
		return book, ok
	})
}

func heldFiles(t *testing.T, w *porttest.World, root model.Root) map[string]string {
	t.Helper()
	held := map[string]string{}
	for _, p := range filesOf(t, w, root) {
		held[p], _ = w.File(root, p)
	}
	return held
}

// TestProjectInitReplacesAPinOfTheRulebooksSource: a pin written by hand to a
// tag that holds the source and no bundle, in a project with no lock, is
// replaced. The plan names the pin that goes, with its parts, its kinds and
// its key, and writes nothing; the yes writes the pin and the lock at the
// built release, keeps the key, and leaves the state file as it is.
// Risk: a pin lost with nothing said of it, or a key dropped in silence.
func TestProjectInitReplacesAPinOfTheRulebooksSource(t *testing.T) {
	t.Parallel()
	const state = `{"format": 1, "kept": true}` + "\n"
	w, root, f := pinnedByHand(t, sourceTree(), map[string]string{".gragas/pin.json": handPinNaming(), ".gragas/state.json": state})
	declareViews(w)
	before := heldFiles(t, w, root)
	out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %s, %v, %v", out.Word, out.Refusal, out.Cause)
	}
	var said strings.Builder
	for _, s := range out.Plan.Sections {
		said.WriteString(strings.Join(s.Lines, "\n") + "\n")
	}
	for _, want := range []string{"the pin it replaces: fixture-parent 0.8.0", "its parts base", "its kinds library", "holds no rulebook.json", signingKey} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("the plan lacks %q:\n%s", want, said.String())
		}
	}
	if !maps.Equal(heldFiles(t, w, root), before) {
		t.Fatal("the plan changed the project's files")
	}
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done || done.Nothing {
		t.Fatalf("ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	now := heldFiles(t, w, root)
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(now[".gragas/pin.json"]))
	if err != nil || pin.Version != "0.9.0" || pin.ContentHash != f.ContentHash || pin.KeyFingerprint != signingKey {
		t.Errorf("the pin written = %+v, %v", pin, err)
	}
	if !strings.Contains(now[".gragas/pin.json"], namedViews) {
		t.Errorf("the pin lost what the project named: %s", now[".gragas/pin.json"])
	}
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(now[".gragas/lock.json"]))
	if err != nil || lock.Version != "0.9.0" {
		t.Errorf("the lock written = %+v, %v", lock, err)
	}
	if now[".gragas/state.json"] != state {
		t.Errorf("the state file is now %q", now[".gragas/state.json"])
	}
}

// TestProjectInitStopsAtAPlaceTheNewReleaseDoesNotDeclare: a place the pin that
// goes names, and the built release does not declare, ends the plan and the yes
// not ready with the place named, and the project's files stay as they are.
// Risk: a place dropped from a project's pin in silence.
func TestProjectInitStopsAtAPlaceTheNewReleaseDoesNotDeclare(t *testing.T) {
	t.Parallel()
	for under, c := range map[string]struct{ list, place string }{"no list": {"", "views"}, "the place listed": {"^views$\n", "<name>"}} {
		t.Run(under, func(t *testing.T) {
			t.Parallel()
			w, root, f := pinnedByHand(t, sourceTree(), map[string]string{".gragas/pin.json": handPinNaming()})
			if c.list != "" {
				w.SeedOutside("/names", c.list)
				f.NamesFile = "/names"
			}
			before := heldFiles(t, w, root)
			planned, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if ok {
				t.Error("there is a plan over a place the release does not declare")
			}
			for name, out := range map[string]coreapi.Outcome{"the plan": planned, "the yes": newProjectInit(t, w, root, f, true).Apply(t.Context(), "")} {
				if out.Word != model.NotReady || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), "the place "+c.place+", which this release does not know") {
					t.Errorf("%s ends %s, %v, %v; want it not ready with the place said as %s", name, out.Word, out.Refusal, out.Cause, c.place)
				}
			}
			if now := heldFiles(t, w, root); !maps.Equal(now, before) {
				t.Errorf("the project now holds %v", now)
			}
		})
	}
}

// TestProjectInitOverAReplacedPinPlacesTheReleasesFiles: where the built
// release places a file, an init that replaces the pin writes that file too and
// the lock holds its digest. A person's file at that path is refused by name,
// and the pin stays with everything else.
// Risk: a project moved off its pin without the files its tools read, or a
// person's file lost to a pin's change.
func TestProjectInitOverAReplacedPinPlacesTheReleasesFiles(t *testing.T) {
	t.Parallel()
	pinned := func(t *testing.T, more map[string]string) (*porttest.World, model.Root, coreapi.ProjectInit) {
		t.Helper()
		w, _, f := placingWorld(t, placingRelease(t))
		w.SeedAnnotatedRelease(bookFrom, "v0.8.0", "fixture-parent", sourceTree())
		files := map[string]string{".gragas/pin.json": handPin(porttest.TreeSum(sourceTree()))}
		maps.Copy(files, more)
		return w, w.Seed("proj", files), f
	}
	t.Run("nothing at the path", func(t *testing.T) {
		t.Parallel()
		w, root, f := pinned(t, nil)
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
			t.Fatalf("ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
		}
		if got, _ := w.File(root, placedAt); got != placedText {
			t.Errorf("%s holds %q, want the release's bytes", placedAt, got)
		}
		if held := lockTools(t, w, root); held[placedAt] != digest.Prefixed([]byte(placedText)) {
			t.Errorf("the lock holds the tool files %v, want %s at its digest", held, placedAt)
		}
	})
	t.Run("a person's file at the path", func(t *testing.T) {
		t.Parallel()
		w, root, f := pinned(t, map[string]string{placedAt: "mine\n"})
		before := heldFiles(t, w, root)
		out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
		if out.Word != model.Refused || out.Refusal == nil || !strings.Contains(out.Refusal.Observed(), placedAt) {
			t.Fatalf("outcome = %+v, want a refusal that names %s", out, placedAt)
		}
		if now := heldFiles(t, w, root); !maps.Equal(now, before) {
			t.Errorf("the project now holds %v", now)
		}
	})
}

// TestProjectInitReplacesNoOtherPin: a pin beside a lock, one of a built
// release where the form names another, one whose tree is not the one pinned, one that cannot be read, one
// of a folder and one gragas refuses are each left as they are, and so is a
// pin of the source when the form names another rulebook.
// Risk: init as a way round the content hash, or round upgrade and switch.
func TestProjectInitReplacesNoOtherPin(t *testing.T) {
	t.Parallel()
	sum := porttest.TreeSum(sourceTree())
	built, builtSum := parentRelease(followed(t))
	for name, c := range map[string]struct {
		tree  map[string]string
		pin   string
		lock  string
		other string // the rulebook the form names, when not the pin's
		again bool   // the form names the pinned release
		says  string
		hint  string // what a refusal says to do, when the row holds it
	}{
		"a lock beside it": {tree: sourceTree(), pin: handPin(sum), lock: "{}\n", says: "already there"},
		"a built release":  {tree: built, pin: handPin(builtSum), says: "something else with --version, --kinds"},
		"another tree": {tree: sourceTree(), pin: handPin("t2:" + strings.Repeat("0", 64)), says: "hash-mismatch",
			hint: "hold .gragas/pin.json: content_hash to the content hash"},
		"a release not there": {tree: sourceTree(), pin: strings.Replace(handPin(sum), "0.8.0", "0.7.0", 1), says: "0.7.0"},
		"a folder":            {tree: sourceTree(), pin: `{"format":1,"rulebook":"fixture-parent","source":"book","tags":["part:base"]}` + "\n", says: "already there"},
		"a pin refused":       {tree: sourceTree(), pin: "x", says: "already there"},
		"another rulebook":    {tree: sourceTree(), pin: handPin(sum), other: "elsewhere", says: "is a switch"},
		"the same release":    {tree: sourceTree(), pin: handPin(sum), again: true, says: "release 0.8.0 of fixture-parent " + release.NoTable},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{".gragas/pin.json": c.pin}
			if c.lock != "" {
				files[".gragas/lock.json"] = c.lock
			}
			w, root, f := pinnedByHand(t, c.tree, files)
			if c.other != "" {
				f.Rulebook = c.other
			}
			if c.again {
				f.Version, f.ContentHash = "0.8.0", ""
			}
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			said := ""
			if out.Refusal != nil {
				said = out.Refusal.Observed()
			}
			if out.Cause != nil {
				said += out.Cause.Error()
			}
			if out.Word == model.Done || !strings.Contains(said, c.says) {
				t.Errorf("ends %s, saying %q, want it to say %q", out.Word, said, c.says)
			}
			if c.hint != "" && (out.Word != model.Refused || out.Refusal == nil || !strings.HasPrefix(out.Refusal.Hint(), c.hint)) {
				t.Errorf("ends %s with %+v, want it refused with what to do as %q", out.Word, out.Refusal, c.hint)
			}
			if got := heldFiles(t, w, root); !maps.Equal(got, files) {
				t.Errorf("the project now holds %v", got)
			}
		})
	}
}

// TestAReplacedPinsLineIsSaidOnlyWhereItIsDrawn: the plan that replaces a pin
// holds the same lines and digest with no list, with a list that holds a word
// of the pin's source and with another; the drawn form of the pin's line alone
// hides the word, so it differs from the true line and nothing is asked.
// Risk: a person says yes to a line they were not shown.
func TestAReplacedPinsLineIsSaidOnlyWhereItIsDrawn(t *testing.T) {
	t.Parallel()
	planned := func(list string) model.Plan {
		w, root, f := pinnedByHand(t, sourceTree(), map[string]string{".gragas/pin.json": handPin(porttest.TreeSum(sourceTree()))})
		if list != "" {
			w.SeedOutside("/names", list)
			f.NamesFile = "/names"
		}
		out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
		if !ok {
			t.Fatalf("no plan: %+v", out)
		}
		return out.Plan
	}
	bare := planned("")
	for _, list := range []string{hashOf("book"), otherHash()} {
		p := planned(list)
		if p.Digest != bare.Digest || !slices.Equal(p.Sections[0].Lines, bare.Sections[0].Lines) {
			t.Errorf("another plan under a list: %q, want %q", p.Sections[0].Lines, bare.Sections[0].Lines)
		}
		for i, line := range p.Sections[0].Lines {
			if !strings.HasPrefix(line, "the pin it replaces: ") {
				continue
			}
			shown := p.Sections[0].Shown.Lines[i]
			if hidden := list == hashOf("book"); hidden == (shown == line) || hidden != strings.Contains(shown, "<name>") {
				t.Errorf("drawn %q for %q", shown, line)
			}
		}
	}
}
