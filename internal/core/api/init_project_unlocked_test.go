package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// builtPin is a pin of the release 0.9.0 at hash as a person writes it: with a
// key, and its tags in an order init does not write.
func builtPin(hash string) string {
	return `{"content_hash":"` + hash + `","format":1,"key":"` + signingKey + `","rulebook":"fixture-parent","source":"` + bookFrom +
		`","tags":["kind:library","part:base","part:std"],"version":"0.9.0"}` + "\n"
}

// unlocked is a project with files and no lock, over a source that holds the
// release 0.9.0 with a file it places, and the form that says what builtPin
// says.
func unlocked(t *testing.T, files func(hash string) map[string]string) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	w, _, f := projectInitWorldOf(t, placingRelease(t), "")
	f.Parts, f.Kinds = []string{"base", "std"}, []string{"library"}
	return w, w.Seed("proj", files(f.ContentHash)), f
}

// TestProjectInitMakesTheLockAPinOfABuiltReleaseLacks: over a pin of a built
// release with no lock, the plan says that the pin stays and names what it
// makes, and writes nothing. The yes makes the lock at the pin's own version
// and hash, the state file when it is gone and the file the release places,
// and leaves the pin as it is, byte for byte.
// Risk: a pin lost to a deleted lock, or a key or a kind dropped in silence.
func TestProjectInitMakesTheLockAPinOfABuiltReleaseLacks(t *testing.T) {
	t.Parallel()
	const state = `{"format": 1, "kept": true}` + "\n"
	for name, c := range map[string]struct {
		more  map[string]string
		makes string
	}{
		"the pin alone":                 {makes: "this makes .gragas/state.json and .gragas/lock.json beside it"},
		"the state and the placed file": {more: map[string]string{".gragas/state.json": state, placedAt: placedText}, makes: "this makes .gragas/lock.json beside it"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unlocked(t, func(hash string) map[string]string {
				files := map[string]string{".gragas/pin.json": builtPin(hash)}
				maps.Copy(files, c.more)
				return files
			})
			before := heldFiles(t, w, root)
			out, ok := newProjectInit(t, w, root, f, true).Preview(t.Context())
			if !ok {
				t.Fatalf("no plan: %+v", out)
			}
			if said := strings.Join(out.Plan.Sections[0].Lines, "\n"); !strings.Contains(said, ".gragas/pin.json says so already and stays as it is") || !strings.Contains(said, c.makes) {
				t.Errorf("the plan says\n%s\nwant the pin kept and %q", said, c.makes)
			}
			for _, ch := range out.Plan.Delta.Changes {
				if strings.Contains(ch.Entity, "pin.json") {
					t.Errorf("the plan changes the pin: %+v", ch)
				}
			}
			if !maps.Equal(heldFiles(t, w, root), before) {
				t.Fatal("the plan changed the project's files")
			}
			if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done || done.Nothing {
				t.Fatalf("ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			now := heldFiles(t, w, root)
			for p, want := range before {
				if now[p] != want {
					t.Errorf("%s is now %q, want it as it was, %q", p, now[p], want)
				}
			}
			if now[".gragas/state.json"] == "" || now[placedAt] != placedText {
				t.Errorf("the project holds %v, want a state file and the placed file", now)
			}
			if lock := now[".gragas/lock.json"]; !strings.Contains(lock, f.ContentHash) || !strings.Contains(lock, `"0.9.0"`) || lockTools(t, w, root)[placedAt] == "" {
				t.Errorf("the lock made is\n%s", lock)
			}
		})
	}
}

// TestProjectInitMakesTheLockThatWasDeleted: a project init set up, its lock
// deleted, gets the same lock again, and no other file of it changes but the
// history, which holds one yes more.
func TestProjectInitMakesTheLockThatWasDeleted(t *testing.T) {
	t.Parallel()
	w, root, f := unlocked(t, func(string) map[string]string { return map[string]string{} })
	setUp := func(w *porttest.World, root model.Root) map[string]string {
		t.Helper()
		if out := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); out.Word != model.Done || out.Nothing {
			t.Fatalf("ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
		}
		return heldFiles(t, w, root)
	}
	first := setUp(w, root)
	w, root, _ = unlocked(t, func(string) map[string]string {
		left := maps.Clone(first)
		delete(left, ".gragas/lock.json")
		return left
	})
	again := setUp(w, root)
	const history = ".gragas/history.jsonl"
	if got := strings.Count(again[history], "\n"); got != 2 || !strings.HasPrefix(again[history], first[history]) {
		t.Errorf("the history is\n%s\nwant the first yes and one more", again[history])
	}
	delete(first, history)
	delete(again, history)
	if !maps.Equal(again, first) {
		t.Errorf("the project now holds %v, want %v", again, first)
	}
}

// TestProjectInitRefusesAnAnswerABuiltPinDoesNotGive: over a pin of a built
// release with no lock, an answer that says something else than the pin is
// refused by its flag, with no value said, and nothing is written. The pin's
// own words in another order are the same answer.
// Risk: init as an upgrade or a switch with no lock to hold it, or a flag
// merged into a pin in silence.
func TestProjectInitRefusesAnAnswerABuiltPinDoesNotGive(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(f *coreapi.ProjectInit)
		flags  string // the flags refused, "" when the form is taken
	}{
		"another rulebook":          {func(f *coreapi.ProjectInit) { f.Rulebook = "elsewhere" }, "--rulebook"},
		"another source":            {func(f *coreapi.ProjectInit) { f.Source = "https://example.test/elsewhere.git" }, "--from"},
		"another version":           {func(f *coreapi.ProjectInit) { f.Version = "0.8.0" }, "--version"},
		"another content hash":      {func(f *coreapi.ProjectInit) { f.ContentHash = "t2:" + strings.Repeat("0", 64) }, "--content-hash"},
		"a part fewer":              {func(f *coreapi.ProjectInit) { f.Parts = []string{"base"} }, "--parts"},
		"a kind more":               {func(f *coreapi.ProjectInit) { f.Kinds = []string{"library", "service"} }, "--kinds"},
		"no kind":                   {func(f *coreapi.ProjectInit) { f.Kinds = nil }, "--kinds"},
		"two at once":               {func(f *coreapi.ProjectInit) { f.Version, f.Kinds = "0.8.0", nil }, "--version, --kinds"},
		"the same in another order": {func(f *coreapi.ProjectInit) { f.Parts = []string{"std", "base"} }, ""},
		"no content hash":           {func(f *coreapi.ProjectInit) { f.ContentHash = "" }, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := unlocked(t, func(hash string) map[string]string { return map[string]string{".gragas/pin.json": builtPin(hash)} })
			c.change(&f)
			before := heldFiles(t, w, root)
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if c.flags == "" {
				if out.Word != model.Done || out.Nothing {
					t.Errorf("ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
				}
				return
			}
			if out.Word != model.Refused || out.Refusal == nil {
				t.Fatalf("ends %s, %v, want it refused", out.Word, out.Cause)
			}
			said := out.Refusal.Observed()
			if !strings.HasSuffix(said, "something else with "+c.flags) || out.Refusal.Hint() != "leave "+c.flags+" out" || strings.Contains(said, "elsewhere") {
				t.Errorf("says %q, then %q, want %s named and no value", said, out.Refusal.Hint(), c.flags)
			}
			if now := heldFiles(t, w, root); !maps.Equal(now, before) {
				t.Errorf("the project now holds %v", now)
			}
		})
	}
}

// lockUnread is a tree whose lock is there and cannot be read.
type lockUnread struct{ port.Tree }

func (l lockUnread) Stat(root model.Root, p string) (model.Entry, error) {
	if p == ".gragas/lock.json" {
		return model.Entry{}, errors.New("the disk gave up")
	}
	return l.Tree.Stat(root, p)
}

// TestInitTakesNoPinAsUnlockedOverALockItCannotRead: a lock that is there is
// no lost lock: one with other bytes leaves the pin as no pin of init's, and
// one that cannot be read at all is an error that names it. A built release
// that has not the pin's hash is refused.
// Risk: a lock a person can still mend, made anew over what it held.
func TestInitTakesNoPinAsUnlockedOverALockItCannotRead(t *testing.T) {
	t.Parallel()
	ask := func(t *testing.T, pin func(hash string) string, lock string, wrap func(port.Tree) port.Tree) (*model.Pin, error) {
		t.Helper()
		w, root, _ := unlocked(t, func(hash string) map[string]string {
			files := map[string]string{".gragas/pin.json": pin(hash)}
			if lock != "" {
				files[".gragas/lock.json"] = lock
			}
			return files
		})
		p := w.Ports()
		p.Tree = wrap(p.Tree)
		got, _, err := coreapi.UnlockedPin(t.Context(), p, root, coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}, "", "")
		return got, err
	}
	asIs := func(tree port.Tree) port.Tree { return tree }
	if pin, err := ask(t, builtPin, "", asIs); err != nil || pin == nil || pin.Version != "0.9.0" {
		t.Errorf("with no lock: %+v, %v, want the pin", pin, err)
	}
	if pin, err := ask(t, builtPin, "<<<<<<< ours\n", asIs); err != nil || pin != nil {
		t.Errorf("over a lock with other bytes: %+v, %v, want no pin", pin, err)
	}
	if pin, err := ask(t, builtPin, "", func(tree port.Tree) port.Tree { return lockUnread{tree} }); pin != nil || err == nil || !strings.Contains(err.Error(), ".gragas/lock.json could not be read") {
		t.Errorf("over a lock that cannot be read: %+v, %v, want an error that names it", pin, err)
	}
	moved := func(string) string { return builtPin("t2:" + strings.Repeat("0", 64)) }
	pin, err := ask(t, moved, "", asIs)
	if r, ok, rerr := coreapi.RefusalOf(err); pin != nil || !ok || rerr != nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), "hash-mismatch") {
		t.Errorf("over a pin with another hash: %+v, %v, want a refusal by the hash", pin, err)
	}
}

// TestAPinWithNoLockIsARulebooksSourceByItsTagsMessage: a release holds the
// source's own files, so a tag that states no fingerprint is what makes the
// tree at the pin's hash the source, which init replaces. A tag as gragas
// release writes it keeps the pin, and so does the hash typed by a person.
// Risk: a source tag kept as a release, or a release's pin replaced.
func TestAPinWithNoLockIsARulebooksSourceByItsTagsMessage(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		message string
		folder  bool
		typed   bool
		built   bool
		refused bool
	}{
		"a fingerprint line, no release's": {message: "the source\nfingerprint: " + porttest.TreeSum(sourceTree()) + "\n", refused: true},
		"a versions folder":                {folder: true, built: true},
		"a lightweight tag":                {},
		"a message of a person's own":      {message: "the source at 0.8.0\n"},
		"no fingerprint line":              {message: "release fixture-parent 0.8.0\n"},
		"the hash typed":                   {typed: true, built: true},
		"a release's message":              {message: "release", built: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, _, _ := projectInitWorldOf(t, placingRelease(t), "")
			hash := porttest.TreeSum(placingRelease(t))
			// a tag of its own: lightweight until a message is seeded
			w.SeedRelease(bookFrom, "v0.8.0", placingRelease(t))
			message := c.message
			if message == "release" {
				message = porttest.TagMessage("fixture-parent", "0.8.0", hash)
			}
			if message != "" {
				w.SeedTag(bookFrom, "v0.8.0", strings.Repeat("ab", 20), message)
			}
			if c.folder {
				w.SeedFolderRelease(bookFrom, "v0.8.0", placingRelease(t))
			}
			root := w.Seed("proj", map[string]string{".gragas/pin.json": handPin(hash)})
			typed := ""
			if c.typed {
				typed = hash
			}
			pin, built, err := coreapi.UnlockedPin(t.Context(), w.Ports(), root,
				coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}, "", typed)
			if c.refused {
				if r, ok, rerr := coreapi.RefusalOf(err); pin != nil || !ok || rerr != nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), string(release.TagMessageBad)) {
					t.Errorf("= %+v, %v; want the tag's message refused", pin, err)
				}
				return
			}
			if err != nil || pin == nil || built != c.built {
				t.Errorf("= %+v, built %v, %v; want built %v", pin, built, err, c.built)
			}
		})
	}
}
