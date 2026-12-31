package coreapi_test

import (
	"io/fs"
	"path"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// releaseList is where the rows keep their names list, and listedWord the one
// made-up name on it.
const (
	releaseList = "/lists/names"
	listedWord  = "zorbquux"
)

// endsAs holds err to a refusal that ends as word, says says, and says neither
// the listed name nor any of places.
func endsAs(t *testing.T, err error, word model.Word, says string, places ...string) {
	t.Helper()
	r, ok, rerr := coreapi.RefusalOf(err)
	if !ok || rerr != nil {
		t.Fatalf("%v; want a refusal", err)
	}
	said := r.Observed() + "\n" + strings.Join(r.Steps(), "\n")
	if r.Word() != word || !strings.Contains(said, says) {
		t.Errorf("it ends %q and says %q; want %q and %q", r.Word(), said, word, says)
	}
	for _, not := range append(places, listedWord, "<name>") {
		if strings.Contains(said, not) {
			t.Errorf("%q is said:\n%s", not, said)
		}
	}
}

// givenAndProven puts files both in the built ESLint check --checkers holds and
// in the checkout's folder of it, which a release holds it to.
func givenAndProven(t *testing.T, w *porttest.World, root model.Root, files map[string]string) {
	t.Helper()
	w.Seed(ownerESLint, files)
	for name, text := range files {
		writeInto(t, w, root, "checkers/house-eslint/"+name, text)
	}
}

// TestAReleaseThatWouldHoldAListedNameIsRefused: a name on the names list, in the
// rulebook, the release note or an owner's folder, refuses the plan, in words that
// say which of them it came from and neither the name nor the place.
//
// Risk: a release goes out with a listed name in it.
func TestAReleaseThatWouldHoldAListedNameIsRefused(t *testing.T) {
	t.Parallel()
	const pair = "pairs/go.errors.1/1/good.go.txt"
	for label, c := range map[string]struct {
		book, owner map[string]string
		note        string
		place       string
		from        string
	}{
		"a pair":           {book: map[string]string{pair: "package a\n\n// " + listedWord + "\n"}, place: "pairs", from: "the rulebook"},
		"the licence":      {book: map[string]string{"LICENSE": "Copyright " + listedWord + "\n"}, place: "LICENSE", from: "the rulebook"},
		"the release note": {note: "Made for " + listedWord + ".", place: "changelog", from: "the release note"},
		"a check's file":   {owner: map[string]string{"index.js": "// " + listedWord + "\n"}, place: "index.js", from: "the owner's folder for a check"},
		"a check's file name": {owner: map[string]string{listedWord + ".js": "export {}\n"}, place: "house-eslint",
			// a given file's name stands in the checkout's dist too, which is asked first
			from: "the rulebook"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorldOf(t, "package wrap\n", c.book)
			if c.owner != nil {
				givenAndProven(t, w, ask.Root, c.owner)
			}
			ask.Note = c.note
			if _, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask); err != nil {
				t.Fatalf("with no list: %v; want a plan", err)
			}
			w.SeedOutside(releaseList, listedWord+"\n")
			ask.NamesFile = releaseList
			plan, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
			if len(plan.Files) > 0 {
				t.Errorf("the plan holds %d files, want none to write", len(plan.Files))
			}
			endsAs(t, err, model.Refused, "nothing was written: it comes from "+c.from, c.place)
		})
	}
}

// TestAReleaseAfterOneThatHoldsAListedNameIsRefused: a name that stands only in
// what an earlier release said, which every later changelog holds, refuses the
// plan, and the words name no input.
//
// Risk: a release goes out with a listed name in its changelog, or its owner is
// sent to look in a rulebook that does not hold the name.
func TestAReleaseAfterOneThatHoldsAListedNameIsRefused(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	w.Seed(string(ask.Root), chainBook(t, "1.3.0"))
	keptAsTables(t, w, ask.Root)
	ask.Note = "Made for " + listedWord + "."
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plannedOf(t, w, ask)); err != nil {
		t.Fatalf("WriteRelease of the first release: %v", err)
	}
	ask.Note, ask.Previous = "", path.Join(releaseOut, "1.3.0")
	w.Seed(string(ask.Root), chainBook(t, "1.3.0", [2]string{`"remedy":"Return the error you were given."`, `"remedy":"Return the error you were handed."`}))
	keptAsTables(t, w, ask.Root)
	for _, f := range plannedOf(t, w, ask).Files {
		if held := strings.Contains(string(f.Data), listedWord); held != (f.Path == coreapi.FolderChangelog) {
			t.Fatalf("control: %s holds the name: %v; want it in the changelog alone", f.Path, held)
		}
	}
	w.SeedOutside(releaseList, listedWord+"\n")
	ask.NamesFile = releaseList
	_, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	endsAs(t, err, model.Refused, "and nothing was written", "it comes from", "changelog")
}

// TestAReleasePlanSaysWhatTheNamesListWasAskedOf: a plan under a list says how
// many files are no text and were not judged, and with no list that the names
// check did not run.
func TestAReleasePlanSaysWhatTheNamesListWasAskedOf(t *testing.T) {
	t.Parallel()
	for label, c := range map[string]struct{ file, list, want string }{
		"a list":      {releaseList, listedWord + "\n", "not judged: 1 file"},
		"no list set": {"", listedWord + "\n", format.NamesUnlisted},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			givenAndProven(t, w, ask.Root, map[string]string{"logo.js": "\x00\x01"})
			w.SeedOutside(releaseList, c.list)
			ask.NamesFile = c.file
			plan := plannedOf(t, w, ask)
			if !strings.Contains(plan.Names, c.want) {
				t.Errorf("the plan says %q of the names list; want %q", plan.Names, c.want)
			}
		})
	}
}

// TestAReleaseFolderWithAListedNameIsNotTagged: the folder is held to the names
// list again at the tag, so a name written into it by hand is refused there.
//
// Risk: the tag that goes public holds a listed name.
func TestAReleaseFolderWithAListedNameIsNotTagged(t *testing.T) {
	t.Parallel()
	ask := coreapi.TagAsk{Root: tagBook, Folder: tagFolder}
	w, files := tagWorld(t, aRepo()), tagFolderFiles()
	files["go/errors/note.txt"], files["go/a.bin"] = listedWord+"\n", "\x00asm"
	w.Seed(tagFolder, files)
	plan, err := coreapi.PlanReleaseTag(t.Context(), w.Ports(), ask)
	if err != nil || plan.Names != format.NamesUnlisted {
		t.Fatalf("with no list: %q, %v; want a plan that says the check did not run", plan.Names, err)
	}
	ask.NamesFile = releaseList
	w.SeedOutside(releaseList, listedWord+"\n")
	_, err = coreapi.PlanReleaseTag(t.Context(), w.Ports(), ask)
	endsAs(t, err, model.Refused, "stands in the release folder the tag would hold, and no tag was made", "note.txt")
	w.SeedOutside(releaseList, "wibblefrotz\n")
	plan, err = coreapi.PlanReleaseTag(t.Context(), w.Ports(), ask)
	if err != nil || !strings.Contains(plan.Names, "not judged: 1 file") {
		t.Errorf("with a list that names nothing in it: %q, %v; want a plan that counts one file", plan.Names, err)
	}
}

// unusableLists are the names lists nothing can be held to, each with what is
// said of it.
func unusableLists() map[string]struct {
	owned port.Owned
	says  string
} {
	return map[string]struct {
		owned port.Owned
		says  string
	}{
		"the read fails": {namesList{err: fs.ErrPermission}, "the names file could not be read"},
		"not there":      {namesList{err: fs.ErrNotExist}, "does not exist"},
		"no pattern":     {namesList{text: "(\n"}, "names file"},
		"no name":        {namesList{text: "# none yet\n"}, "holds no name"},
	}
}

// TestAReleaseUnderAListThatCannotBeReadIsNotReady: release ends not ready where
// the names list that is set cannot be read, is not there, holds a line that is
// no pattern, or holds no name.
//
// Risk: a release is made that nothing was held to.
func TestAReleaseUnderAListThatCannotBeReadIsNotReady(t *testing.T) {
	t.Parallel()
	for label, c := range unusableLists() {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w, ask := ownerWorld(t, "package wrap\n")
			ask.NamesFile = releaseList
			p := w.Ports()
			p.Owned = c.owned
			_, err := coreapi.PlanRelease(t.Context(), p, ask)
			endsAs(t, err, model.NotReady, c.says, releaseList)
		})
	}
}

// TestATagUnderAListThatCannotBeReadIsNotReady: release tag ends not ready under
// the same lists.
//
// Risk: a release is tagged that nothing was held to.
func TestATagUnderAListThatCannotBeReadIsNotReady(t *testing.T) {
	t.Parallel()
	for label, c := range unusableLists() {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			p := tagWorld(t, aRepo()).Ports()
			p.Owned = c.owned
			_, err := coreapi.PlanReleaseTag(t.Context(), p, coreapi.TagAsk{Root: tagBook, Folder: tagFolder, NamesFile: releaseList})
			endsAs(t, err, model.NotReady, c.says, releaseList)
		})
	}
}
