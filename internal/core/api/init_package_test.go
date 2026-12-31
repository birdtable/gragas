package coreapi_test

import (
	"errors"
	"maps"
	"path"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const packageNamed = "@example/rulebook"

// namedPackage is an empty project with the release's files installed as a
// package, and a form of init that names it. No copy of the release is in the
// releases cache, and asked counts what its source is asked.
type namedPackage struct {
	*porttest.World
	root  model.Root
	form  coreapi.ProjectInit
	book  map[string]string
	hash  string
	asked *sourceAsked
}

func namedPackageOf(t *testing.T) *namedPackage {
	t.Helper()
	book, _ := parentRelease(followed(t))
	return namedPackageWith(t, book)
}

// namedPackageWith is namedPackageOf over the release book.
func namedPackageWith(t *testing.T, book map[string]string) *namedPackage {
	t.Helper()
	w, _, f := projectInitWorldOf(t, book, "")
	root := w.Seed("/work/proj", map[string]string{}) // a package's place is judged by an absolute root
	e := &namedPackage{World: w, root: root, form: f, book: book, hash: f.ContentHash, asked: &sourceAsked{Medium: w.Ports().Medium, of: map[string]int{}}}
	e.form.ContentHash = ""
	e.form.Installed = &coreapi.InitPackage{Root: root, Name: packageNamed}
	e.install("", nil)
	return e
}

// install puts the release's files in the project as the package of the folder
// unit, with those of changed in their place, over what was there.
func (e *namedPackage) install(unit string, changed map[string]string) {
	files := map[string]string{}
	for at, text := range e.book {
		files[path.Join(unit, packageIn, at)] = text
	}
	for at, text := range changed {
		files[path.Join(unit, packageIn, at)] = text
	}
	e.Seed(string(e.root), files)
}

// says makes the source's tag hold message.
func (e *namedPackage) says(message string) {
	e.SeedTag(bookFrom, "v0.9.0", strings.Repeat("c", 40), message)
}

// change is init's change by the form f, each call to the source counted.
func (e *namedPackage) change(t *testing.T, f coreapi.ProjectInit) *coreapi.Change {
	t.Helper()
	p := e.Ports()
	p.Medium = e.asked
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true, Again: "gragas init --kind project --apply"}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	runs, _ := p.FileJournal.Runs(e.root)
	c, err := coreapi.InitProject(p, e.root, f, l, "run-"+strconv.Itoa(len(runs)+1), "v0.0.0-test")
	if err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	return c
}

// lock is the lock the project has.
func (e *namedPackage) lock(t *testing.T) model.LockRecord {
	t.Helper()
	text, ok := e.File(e.root, project.LockPath)
	if !ok {
		t.Fatal("no lock was written")
	}
	lock, err := project.ReadLockRecord(project.LockPath, []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

// calls are the asks of the source, as "release 1, tag 1".
func (e *namedPackage) calls() string {
	var out []string
	for _, call := range []string{"release", "tag"} {
		if n := e.asked.of[call]; n > 0 {
			out = append(out, call+" "+strconv.Itoa(n))
		}
	}
	return strings.Join(out, ", ")
}

// TestInitTakesAPackageItsTagStates: with a package named and no fetched copy,
// init takes the release from the package once the source's tag states its
// fingerprint, whether a hash was typed or not. The source is asked for that
// one tag and for no files, and the plan says where the release came from and
// that its tag states the hash. A typed hash over a tag that states none, and a
// versions folder, take no package: the release is read from the source, no
// place is written, and the plan says why.
//
// Risk: a typed hash stands in for the source; the plan says the tag was not
// asked when it was; the package is left without a word.
func TestInitTakesAPackageItsTagStates(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tag    string // "" for the release's own message
		folder bool
		typed  bool
		calls  string
		place  string
		says   []string
	}{
		"no hash typed": {calls: "tag 1", place: packageIn,
			says: []string{"taken from the installed package at " + packageIn, "which its tag states"}},
		"the hash typed": {typed: true, calls: "tag 1", place: packageIn,
			says: []string{"taken from the installed package at " + packageIn, "which its tag states"}},
		"typed, over a silent tag": {tag: "a tag\n", typed: true, calls: "release 1, tag 1",
			says: []string{"fetched from " + bookFrom, "which its tag does not state", "the installed package at " + packageIn + " is not taken", "its tag states no fingerprint"}},
		"a versions folder": {folder: true, calls: "release 1, tag 1",
			says: []string{"fetched from " + bookFrom, "the installed package at " + packageIn + " is not taken", "a versions folder"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			if c.tag != "" {
				e.says(c.tag)
			}
			if c.folder {
				e.SeedFolderRelease(bookFrom, "v0.9.0", e.book)
			}
			if c.typed {
				e.form.ContentHash = e.hash
			}
			change := e.change(t, e.form)
			shown, ok := change.Preview(t.Context())
			if !ok {
				t.Fatalf("no plan was made, %s: %s", shown.Word, said(shown.Refusal))
			}
			said := sectionOf(shown.Plan, "what changes")
			for _, want := range append(c.says, "held to "+e.hash) {
				if !strings.Contains(said, want) {
					t.Errorf("the plan says\n%s\nand not %q", said, want)
				}
			}
			if strings.Contains(said, "not asked") {
				t.Errorf("the plan says its tag was not asked:\n%s", said)
			}
			if got := e.calls(); got != c.calls {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
			if out := change.Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the yes ended %+v", out)
			}
			if lock := e.lock(t); lock.First().Package != c.place || lock.First().Fingerprint != e.hash {
				t.Errorf("the lock names the package %q at %s; want %q at %s", lock.First().Package, lock.First().Fingerprint, c.place, e.hash)
			}
			if got := e.asked.of["tag"]; got != 1 {
				t.Errorf("the tag was asked %d times over the plan and the yes; want 1", got)
			}
		})
	}
}

// TestInitWritesNoLockWithoutACommit: the lock of a release taken from a
// package holds the commit its tag names, and where the source is not reached
// no plan is made, a typed hash or none: the run is not ready.
// Risk: a lock with an empty commit, so a tag that moves later is never seen.
func TestInitWritesNoLockWithoutACommit(t *testing.T) {
	t.Parallel()
	e := namedPackageOf(t)
	e.says(porttest.TagMessage("fixture-parent", "0.9.0", e.hash))
	if out := e.change(t, e.form).Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("init ended %+v", out)
	}
	if got, want := e.lock(t).First().Commit, strings.Repeat("c", 40); got != want {
		t.Errorf("the lock holds the commit %q; want %q", got, want)
	}
	for name, typed := range map[string]bool{"no hash typed": false, "the hash typed": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			if typed {
				e.form.ContentHash = e.hash
			}
			e.asked.Medium = noTags{e.asked.Medium}
			before := heldFiles(t, e.World, e.root)
			out := e.change(t, e.form).Apply(t.Context(), "")
			if out.Word != model.NotReady || out.Refusal == nil || !strings.Contains(said(out.Refusal), "its source") {
				t.Errorf("init over a source out of reach ended %+v (%s); want not ready, naming the source", out, said(out.Refusal))
			}
			if e.asked.of["release"] != 0 {
				t.Error("the source was asked for the release's files after its tag was not reached")
			}
			asBefore(t, before, heldFiles(t, e.World, e.root))
		})
	}
}

// TestInitRefusesAPackageThatIsNotTheRelease: a named package that is not the
// release its tag states is refused with its place, as is one that is not
// there or whose tag states another hash than the one typed. Nothing is
// written and the source is asked for no files. A fetched copy of the release
// does not carry such a package: it is held to the copy before its place goes
// in the lock.
//
// Risk: a changed package is passed over for the source in silence, or its
// place is locked beside a release it is not.
func TestInitRefusesAPackageThatIsNotTheRelease(t *testing.T) {
	t.Parallel()
	changed := map[string]string{"presets/added.json": "{}\n"}
	for name, c := range map[string]struct {
		make func(t *testing.T, e *namedPackage)
		word model.Word
		says string
	}{
		"one file more": {word: model.Refused, says: packageIn, make: func(_ *testing.T, e *namedPackage) { e.install("", changed) }},
		"beside a fetched copy": {word: model.Refused, says: packageIn, make: func(t *testing.T, e *namedPackage) {
			t.Helper()
			if _, err := releasedRoot(t.Context(), e.Ports().Medium, bookFrom, "v0.9.0"); err != nil {
				t.Fatal(err)
			}
			e.install("", changed)
		}},
		"beside a filled copy": {word: model.Refused, says: packageIn, make: func(t *testing.T, e *namedPackage) {
			t.Helper()
			e.fill(t)
			e.install("", changed)
		}},
		"not installed": {word: model.NotReady, says: packageNamed, make: func(_ *testing.T, e *namedPackage) { e.Seed(string(e.root), map[string]string{"a.json": "{}\n"}) }},
		"the tag states another hash": {word: model.Refused, says: packageIn, make: func(_ *testing.T, e *namedPackage) {
			e.says(porttest.TagMessage("fixture-parent", "0.9.0", "t2:"+strings.Repeat("d", 64)))
		}},
		"another hash is typed": {word: model.Refused, says: "--content-hash", make: func(_ *testing.T, e *namedPackage) {
			e.form.ContentHash = "t2:" + strings.Repeat("d", 64)
		}},
		"the files of another rulebook": {word: model.Refused, says: "is the rulebook fixture-parent", make: func(_ *testing.T, e *namedPackage) {
			e.form.Rulebook = "other"
			e.says(porttest.TagMessage("other", "0.9.0", e.hash))
		}},
		"no hash anywhere": {word: model.Refused, says: "made with gragas release", make: func(_ *testing.T, e *namedPackage) { e.says("a tag\n") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			c.make(t, e)
			before := heldFiles(t, e.World, e.root)
			out := e.change(t, e.form).Apply(t.Context(), "")
			if out.Word != c.word || !strings.Contains(said(out.Refusal), c.says) {
				t.Errorf("init ended %s: %s; want %s, naming %q", out.Word, said(out.Refusal), c.word, c.says)
			}
			if got := e.asked.of["release"]; got != 0 {
				t.Errorf("the source was asked for the release's files %d times; want 0", got)
			}
			asBefore(t, before, heldFiles(t, e.World, e.root))
		})
	}
}

// fill places the release's filled copy, as another project's install left it.
func (e *namedPackage) fill(t *testing.T) model.Root {
	t.Helper()
	root, err := e.Ports().Medium.Fill(t.Context(), e.hash, func(put func(string, []byte) error) error {
		for at, text := range e.book {
			if err := put(at, []byte(text)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestInitWritesThePlaceOfItsPackage: the place init writes is where the
// package was found: the root's first, then the first unit's in path order. A
// package named beside a fetched copy of the release has its place written with
// no ask of the source, and an init that names none writes no place, though the
// package is installed.
//
// Risk: a lock that names a place nobody chose, or a package only a unit
// installs that is never found.
func TestInitWritesThePlaceOfItsPackage(t *testing.T) {
	t.Parallel()
	const manifest = ".gragas/manifest.json"
	for name, c := range map[string]struct {
		make  func(t *testing.T, e *namedPackage)
		place string
		calls string
	}{
		"the root's": {place: packageIn, calls: "tag 1", make: func(_ *testing.T, e *namedPackage) {}},
		"a unit's": {place: "apps/b/" + packageIn, calls: "tag 1", make: func(_ *testing.T, e *namedPackage) {
			files := map[string]string{"apps/a/" + manifest: `{"format":1}` + "\n", "apps/b/" + manifest: `{"format":1}` + "\n"}
			for at, text := range e.book {
				files[path.Join("apps/b", packageIn, at)] = text
			}
			e.Seed(string(e.root), files)
			e.form.Installed.Files = coreapi.ProjectNames{Manifest: manifest}
		}},
		"a unit's by its pin": {place: "apps/b/" + packageIn, calls: "tag 1", make: func(_ *testing.T, e *namedPackage) {
			files := map[string]string{"apps/b/.gragas/pin.json": `{"format":1,"tags":["part:go"]}` + "\n"}
			for at, text := range e.book {
				files[path.Join("apps/b", packageIn, at)] = text
			}
			e.Seed(string(e.root), files)
			e.form.Installed.Files = coreapi.ProjectNames{Manifest: manifest}
		}},
		"beside a fetched copy": {place: packageIn, make: func(t *testing.T, e *namedPackage) {
			t.Helper()
			if _, err := releasedRoot(t.Context(), e.Ports().Medium, bookFrom, "v0.9.0"); err != nil {
				t.Fatal(err)
			}
		}},
		"none named": {calls: "release 1", make: func(_ *testing.T, e *namedPackage) { e.form.Installed = nil }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			c.make(t, e)
			if out := e.change(t, e.form).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("init ended %s: %s", out.Word, said(out.Refusal))
			}
			if got := e.lock(t).First().Package; got != c.place {
				t.Errorf("the lock names the package %q; want %q", got, c.place)
			}
			if got := e.calls(); got != c.calls {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
		})
	}
}

// overPin runs init over the pin of the project as the command does: the pin is
// read first, then the change is made, both by one form's package.
func (e *namedPackage) overPin(t *testing.T) (built bool, out coreapi.Outcome) {
	t.Helper()
	p := e.Ports()
	p.Medium = e.asked
	f := e.form
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	_, built, _, err := coreapi.UnlockedPin(t.Context(), p, e.root, f)
	if err != nil {
		refused, ok, _ := coreapi.RefusalOf(err)
		if !ok {
			t.Fatalf("the pin could not be read: %v", err)
		}
		return false, coreapi.Outcome{Word: refused.Word(), Refusal: refused}
	}
	return built, e.change(t, e.form).Apply(t.Context(), "")
}

// TestInitOverAPinWithThePackageAsksTheTag: over a pin with no lock, init with a
// package named holds the package to the fingerprint the source's tag states, and
// a typed hash does not take the tag's place. The pin is read before the plan is
// made, and the tag is asked once for both. A typed hash over a silent tag reads
// the release from the source, and the plan says why; with none typed, and with
// the source out of reach, no lock is made.
//
// Risk: the first read of the pin fetches the release the package was named
// for, or takes the package by the hash typed.
func TestInitOverAPinWithThePackageAsksTheTag(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tag   string // "" for the release's own message
		away  bool
		typed bool
		word  model.Word
		calls string
		place string
		says  string
	}{
		"no hash typed":              {word: model.Done, calls: "tag 1", place: packageIn, says: "taken from the installed package at " + packageIn},
		"the hash typed":             {typed: true, word: model.Done, calls: "tag 1", place: packageIn, says: "taken from the installed package at " + packageIn},
		"typed, over a silent tag":   {tag: "a tag\n", typed: true, word: model.Done, calls: "release 1, tag 1", says: "its tag states no fingerprint"},
		"none typed, a silent tag":   {tag: "a tag\n", word: model.NotReady, calls: "tag 1", says: "made with gragas release"},
		"the source is not reached":  {away: true, word: model.NotReady, says: "its source"},
		"not reached, a hash typed":  {away: true, typed: true, word: model.NotReady, says: "its source"},
		"the tag states another one": {tag: porttest.TagMessage("fixture-parent", "0.9.0", "t2:"+strings.Repeat("d", 64)), typed: true, word: model.Refused, calls: "tag 1", says: "--content-hash"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			files := heldFiles(t, e.World, e.root)
			files[".gragas/pin.json"] = builtPin()
			e.Seed(string(e.root), files)
			e.form.Parts, e.form.Kinds = []string{"base", "std"}, []string{"library"}
			if c.tag != "" {
				e.says(c.tag)
			}
			if c.away {
				e.asked.Medium = noTags{e.asked.Medium}
			}
			if c.typed {
				e.form.ContentHash = e.hash
			}
			before := heldFiles(t, e.World, e.root)
			built, out := e.overPin(t)
			told := sectionOf(out.Plan, "what changes")
			if out.Refusal != nil {
				told = said(out.Refusal)
			}
			if out.Word != c.word || !strings.Contains(told, c.says) {
				t.Errorf("init ended %s:\n%s\nwant %s, saying %q", out.Word, told, c.word, c.says)
			}
			if got := e.calls(); !c.away && got != c.calls {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
			if e.asked.of["release"] > 0 && !strings.Contains(c.calls, "release") {
				t.Error("the source was asked for the release's files")
			}
			if c.word != model.Done {
				asBefore(t, before, heldFiles(t, e.World, e.root))
				return
			}
			if lock := e.lock(t); !built || lock.First().Package != c.place || lock.First().Fingerprint != e.hash {
				t.Errorf("built is %t and the lock names the package %q at %s; want true and %q at %s", built, lock.First().Package, lock.First().Fingerprint, c.place, e.hash)
			}
		})
	}
}

// TestMovingThePartsTakesNoHashAsTyped: a move of the parts holds the release to
// the lock's fingerprint, which nobody typed. With only the copy a package
// filled, the source's tag is asked: one that states the fingerprint lets the
// copy be read, one that states another ends the run in words of the lock and
// not of --content-hash, and a silent one leads to the source. The lock's place
// stays, and a package named on a move is refused by the flag's name.
//
// Risk: the lock's own hash is said to be typed, and so vouches for a filled
// copy or is blamed on a flag nobody gave.
func TestMovingThePartsTakesNoHashAsTyped(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tag   string // "" for the release's own message
		away  bool
		named bool
		word  model.Word
		calls string
		says  string
	}{
		"the tag states it":    {word: model.Done, calls: "tag 1", says: "read from the copy an installed package filled"},
		"a silent tag":         {tag: "a tag\n", word: model.Done, calls: "release 1, tag 1", says: "fetched from " + bookFrom},
		"the tag states other": {tag: porttest.TagMessage("fixture-parent", "0.9.0", "t2:"+strings.Repeat("d", 64)), word: model.Refused, calls: "tag 1", says: ".gragas/lock.json"},
		"the source is away":   {away: true, word: model.NotReady, says: "its source"},
		"a package is named":   {named: true, word: model.Refused, says: "leave --installed out"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			if out := e.change(t, e.form).Apply(t.Context(), ""); out.Word != model.Done {
				t.Fatalf("the set up ended %s: %s", out.Word, said(out.Refusal))
			}
			if c.tag != "" {
				e.says(c.tag)
			}
			if c.away {
				e.asked.Medium = noTags{e.asked.Medium}
			}
			clear(e.asked.of)
			e.form.Parts, e.form.Moves = []string{"base", "std"}, true
			e.form.Installed = &coreapi.InitPackage{Root: e.root}
			if c.named {
				e.form.Installed.Name = packageNamed
			}
			before := heldFiles(t, e.World, e.root)
			out := e.change(t, e.form).Apply(t.Context(), "")
			told := sectionOf(out.Plan, "what changes")
			if out.Refusal != nil {
				told = said(out.Refusal)
			}
			if out.Word != c.word || !strings.Contains(told, c.says) || strings.Contains(told, "--content-hash") {
				t.Errorf("the move ended %s:\n%s\nwant %s, saying %q and nothing of --content-hash", out.Word, told, c.word, c.says)
			}
			if got := e.calls(); !c.away && got != c.calls {
				t.Errorf("the source was asked %q; want %q", got, c.calls)
			}
			if c.word != model.Done {
				asBefore(t, before, heldFiles(t, e.World, e.root))
				return
			}
			if lock := e.lock(t); lock.First().Package != packageIn || lock.First().Fingerprint != e.hash {
				t.Errorf("the lock names the package %q at %s; want %q at %s", lock.First().Package, lock.First().Fingerprint, packageIn, e.hash)
			}
		})
	}
}

// TestARefusedPackageNeverGoesOnToTheSource: once init is to take its release
// from the package a command names, or from the copy that package filled, a
// refusal ends the run. The source holds the right release each time, and it is
// asked for no files, no copy of it is fetched and nothing is written.
//
// Risk: a changed package is passed over in silence, so nobody learns that what
// is installed is not the release.
func TestARefusedPackageNeverGoesOnToTheSource(t *testing.T) {
	t.Parallel()
	other := "t2:" + strings.Repeat("d", 64)
	for name, c := range map[string]struct {
		make func(t *testing.T, e *namedPackage)
		says string
	}{
		"a changed package": {says: packageIn, make: func(_ *testing.T, e *namedPackage) {
			e.install("", map[string]string{"sources.yaml": e.book["sources.yaml"] + "# changed\n"})
		}},
		"a changed filled copy": {says: "leave --installed out", make: func(t *testing.T, e *namedPackage) {
			t.Helper()
			files := maps.Clone(e.book)
			files["sources.yaml"] += "# changed\n"
			e.Seed(string(e.fill(t)), files)
		}},
		"a tag of another rulebook": {says: "another-book", make: func(_ *testing.T, e *namedPackage) {
			e.says(porttest.TagMessage("another-book", "0.9.0", e.hash))
		}},
		"a tag of another version": {says: "0.8.0", make: func(_ *testing.T, e *namedPackage) {
			e.says(porttest.TagMessage("fixture-parent", "0.8.0", e.hash))
		}},
		"another hash typed": {says: "--content-hash", make: func(_ *testing.T, e *namedPackage) { e.form.ContentHash = other }},
	} {
		t.Run("init, "+name, func(t *testing.T) {
			t.Parallel()
			e := namedPackageOf(t)
			c.make(t, e)
			before := heldFiles(t, e.World, e.root)
			out := e.change(t, e.form).Apply(t.Context(), "")
			if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.says) {
				t.Errorf("init ended %s: %s; want refused, saying %q", out.Word, said(out.Refusal), c.says)
			}
			if got := e.calls(); got != "tag 1" {
				t.Errorf("the source was asked %q; want its tag alone", got)
			}
			if _, err := e.Ports().Medium.Held(t.Context(), bookFrom, "0.9.0"); !errors.Is(err, port.ErrNotFetched) {
				t.Errorf("the releases cache answers %v for the release; want no fetched copy", err)
			}
			asBefore(t, before, heldFiles(t, e.World, e.root))
		})
	}
}

// TestAWithdrawnPackageIsStillNamed: a release taken from an installed package
// is held to the source's withdrawn list as a fetched one is: refused where the
// command names it, and warned of over a pin that names it already.
//
// Risk: a package goes round the list, since its source is not fetched from.
func TestAWithdrawnPackageIsStillNamed(t *testing.T) {
	t.Parallel()
	const listed = "release 0.9.0 is withdrawn"
	t.Run("init", func(t *testing.T) {
		t.Parallel()
		e := namedPackageOf(t)
		e.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf090))
		before := heldFiles(t, e.World, e.root)
		out := e.change(t, e.form).Apply(t.Context(), "")
		if out.Word != model.Refused || !strings.Contains(said(out.Refusal), listed) {
			t.Errorf("init ended %s: %s; want refused, saying %q", out.Word, said(out.Refusal), listed)
		}
		if e.asked.of["release"] != 0 {
			t.Error("the source was asked for the release's files")
		}
		asBefore(t, before, heldFiles(t, e.World, e.root))
	})
	t.Run("init over a pin", func(t *testing.T) {
		t.Parallel()
		e := namedPackageOf(t)
		files := heldFiles(t, e.World, e.root)
		files[".gragas/pin.json"] = builtPin()
		e.Seed(string(e.root), files)
		e.CommitTip(bookFrom, "withdrawn.json", jsonLine(listOf090))
		e.form.Parts, e.form.Kinds = []string{"base", "std"}, []string{"library"}
		_, out := e.overPin(t)
		if told := sectionLines(out.Plan, "warning"); out.Word != model.Done || !strings.Contains(told, listed) {
			t.Errorf("init ended %s: %s, and warns %q; want done, warning %q", out.Word, said(out.Refusal), told, listed)
		}
		if e.asked.of["release"] != 0 {
			t.Error("the source was asked for the release's files")
		}
	})
}

// TestAnUnapprovedPluginStopsInitAndUpgrade: a release taken from an installed
// package brings no yes of its own: a plugin of it that this machine has not
// approved stops the command as it does for a fetched release, in the same
// words, and it is never opened.
//
// Risk: an install that puts a plugin on disk stands in for the approval.
func TestAnUnapprovedPluginStopsInitAndUpgrade(t *testing.T) {
	t.Parallel()
	ends := map[bool]string{}
	for _, named := range []bool{false, true} {
		e := namedPackageWith(t, placingRelease(t))
		plugins := []*porttest.StandinPlugin{joins(e.World, e.root), servedBy(e.World, e.root, "other", "1.0.0", "other")}
		if !named {
			e.form.Installed = nil
		}
		before := heldFiles(t, e.World, e.root)
		out := e.change(t, e.form).Apply(t.Context(), "")
		ends[named] = string(out.Word) + ": " + said(out.Refusal)
		if out.Word != model.NotReady || !strings.Contains(ends[named], "gragas plugin approve") {
			t.Errorf("init with a package named (%t) ended %s; want not ready, naming the approval", named, ends[named])
		}
		for _, p := range plugins {
			if opened, _ := p.Opened(); opened != 0 {
				t.Errorf("the unapproved plugin %s was opened %d times", p.Facts.Name, opened)
			}
		}
		if want := map[bool]int{false: 1, true: 0}[named]; e.asked.of["release"] != want {
			t.Errorf("the source was asked for the release's files %d times with a package named (%t); want %d", e.asked.of["release"], named, want)
		}
		asBefore(t, before, heldFiles(t, e.World, e.root))
	}
	if ends[true] != ends[false] {
		t.Errorf("a release from a package ends\n%s\nand a fetched one\n%s", ends[true], ends[false])
	}
}
