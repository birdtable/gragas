package release_test

import (
	"errors"
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	source  = "example.com/rulebook"
	name    = "example"
	version = "1.2.3"
	tag     = "v" + version
	cache   = "/cache/releases"
	field   = "rulebook.yaml: extends.content_hash"
)

// releaseFiles are the files of the release the tests seed, at the tree's
// root: its bundle names the contract this engine reads.
func releaseFiles() map[string]string {
	return map[string]string{
		release.RulebookTable:  aTable(name, version),
		"changelog.json":       "{\"releases\":[]}\n",
		"rulebook.yaml":        "rulebook: example\n",
		"go/errors/rules.yaml": "rules: []\n",
	}
}

// aTable is a rulebook.json of the contract this engine reads, naming its
// release.
func aTable(rulebook, own string) string {
	return `{"contract":` + major() + `,"name":"` + rulebook + `","version":"` + own + `","licence_rules":"MIT"}` + "\n"
}

// major is the major of this engine's contract.
func major() string {
	m, _, _ := strings.Cut(model.ContractVersion, ".")
	return m
}

// fingerprintOf is the fingerprint the tag's message states of files: the
// tree sum, which the world's Remote.Sum gives the fetched tree.
func fingerprintOf(files map[string]string) string { return porttest.TreeSum(files) }

// world is a world whose releases cache is seeded and whose source holds
// the tag with the tree given, annotated with the message a release's tag
// has, its fingerprint the tree's own.
func world(t *testing.T, tree map[string]string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.SeedAnnotatedRelease(source, tag, name, tree)
	return w
}

// worldTagged is a world whose source holds the tag with the tree given and
// the message given, whatever it states.
func worldTagged(t *testing.T, tree map[string]string, message string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.SeedRelease(source, tag, tree)
	w.SeedTag(source, tag, strings.Repeat("a", 40), message)
	return w
}

func fetch(t *testing.T, w *porttest.World, hash string, withdrawn []byte) (release.Fetched, error) {
	t.Helper()
	return fetchWant(t, w, release.Want{Source: source, Version: version, ContentHash: hash, Field: field}, withdrawn)
}

func fetchWant(t *testing.T, w *porttest.World, want release.Want, withdrawn []byte) (release.Fetched, error) {
	t.Helper()
	p := w.Ports()
	return release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, cache, want, withdrawn)
}

// cached is the world's copy of the release, "" when it holds none.
func cached(t *testing.T, w *porttest.World) model.Root {
	t.Helper()
	root, err := cachedRoot(t.Context(), w.Ports().Medium, source, tag)
	if errors.Is(err, port.ErrNotFetched) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	return root
}

// refusedAs wants err a *release.Refused of cause c whose words hold each
// of words.
func refusedAs(t *testing.T, err error, c release.Cause, words ...string) {
	t.Helper()
	r, ok := errors.AsType[*release.Refused](err)
	if !ok || r.Cause != c {
		t.Fatalf("%v; want it refused as %s", err, c)
	}
	if r.Word() != model.Refused {
		t.Errorf("the refusal ends %q; want %q", r.Word(), model.Refused)
	}
	for _, w := range words {
		if !strings.Contains(r.Msg, w) {
			t.Errorf("%q; want it to name %q", r.Msg, w)
		}
	}
}

// TestAReleaseWithTheHashGivenIsFetchedAndKept: a release whose tree has the
// content hash the maintainer gave is fetched and answered with every file of
// it listed by its digest, the contract of its bundle and the commit of its
// tag; a second fetch holds the cached copy to the same checks and keeps it.
// Planted failure: the hash compared to anything but the tree's sum, a file
// left out of the list, or the cached copy fetched again on every run.
func TestAReleaseWithTheHashGivenIsFetchedAndKept(t *testing.T) {
	t.Parallel()
	w := world(t, releaseFiles())
	hash := fingerprintOf(releaseFiles())
	got, err := fetch(t, w, hash, nil)
	if err != nil {
		t.Fatalf("Fetch = %v; want the release", err)
	}
	if !got.Fresh || got.Hash != hash || len(got.List.Files) != len(releaseFiles()) || got.Root == "" {
		t.Errorf("Fetch = %+v; want it fetched now, with the hash and every file listed", got)
	}
	if got.List.Contract != major()+".0" || len(got.Commit) != 40 || got.Moved != nil {
		t.Errorf("Fetch = %+v; want the bundle's contract and format and the tag's commit, and no moved tag", got)
	}
	if got.WithdrawnChecked || got.Withdrawn != nil || got.Archived != nil {
		t.Errorf("Fetch = %+v; want no withdrawn list checked, since none was given", got)
	}
	again, err := fetch(t, w, hash, nil)
	if err != nil || again.Fresh || again.Hash != hash {
		t.Errorf("a second Fetch = %+v, %v; want the cached copy kept", again, err)
	}
}

// TestAHashInNoFormIsRefusedBeforeAnythingIsFetched: the content hash is the
// maintainer's (S67, S69), and nothing is fetched with one in a form the
// engine does not read: only "t2:" and 64 lowercase hex digits is one.
// Planted failure: a hash of another form, such as the old sha256 one,
// fetched and compared.
func TestAHashInNoFormIsRefusedBeforeAnythingIsFetched(t *testing.T) {
	t.Parallel()
	for name, hash := range map[string]string{
		"the old sha256 form":  "sha256:" + strings.Repeat("a", 64),
		"uppercase hex":        "t2:" + strings.Repeat("AB", 32),
		"short":                "t2:" + strings.Repeat("a", 63),
		"another algorithm":    "md5:" + strings.Repeat("a", 64),
		"no prefix":            strings.Repeat("a", 64),
		"a prefix and nothing": "t2:",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := world(t, releaseFiles())
			_, err := fetch(t, w, hash, nil)
			refusedAs(t, err, release.HashForm, field)
			if cached(t, w) != "" {
				t.Error("the release was fetched; want nothing fetched")
			}
		})
	}
}

// TestTheFingerprintIsReadFromTheTagMessage: with no content hash given, the
// fingerprint the tag's message states holds the release, and it is the hash
// the answer has; a message that states another fingerprint than the tree has
// is refused as a mismatch naming the tag's message. Planted failure: a
// message read with no hash compared, or its line ignored.
func TestTheFingerprintIsReadFromTheTagMessage(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	sum := fingerprintOf(files)
	got, err := fetch(t, world(t, files), "", nil)
	if err != nil || got.Hash != sum {
		t.Fatalf("Fetch with no hash = %+v, %v; want the release, held to the message's %s", got, err, sum)
	}
	other := "t2:" + strings.Repeat("0", 64)
	w := worldTagged(t, files, porttest.TagMessage(name, version, other))
	_, err = fetch(t, w, "", nil)
	refusedAs(t, err, release.HashMismatch, "the tag's message", other, sum, source)
	if cached(t, w) != "" {
		t.Error("the refused copy is kept in the cache; want it removed")
	}
}

// TestATagWithNoFingerprintLineIsRefusedUnlessContentHashIsGiven: a lightweight
// tag, and an annotated one whose message has no fingerprint line, state no
// fingerprint, so each is refused when no content hash is given, and each is
// used when the maintainer's hash is given and the tree has it. Planted
// failure: a tag that states nothing used with no hash, or refused with one.
func TestATagWithNoFingerprintLineIsRefusedUnlessContentHashIsGiven(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	sum := fingerprintOf(files)
	lightweight := func(t *testing.T) *porttest.World {
		t.Helper()
		w := porttest.NewWorld(t)
		w.Seed(cache, nil)
		w.SeedRelease(source, tag, files)
		return w
	}
	for name, c := range map[string]struct {
		world func(t *testing.T) *porttest.World
		cause release.Cause
	}{
		"a lightweight tag": {lightweight, release.TagNotAnnotated},
		"a message with no fingerprint line": {func(t *testing.T) *porttest.World {
			t.Helper()
			return worldTagged(t, files, "release "+name+" "+version+"\n\nwhatever else\n")
		}, release.HashEmpty},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := c.world(t)
			_, err := fetch(t, w, "", nil)
			refusedAs(t, err, c.cause, field, release.MadeFirst, "--content-hash")
			if cached(t, w) != "" {
				t.Error("the refused copy is kept in the cache; want it removed")
			}
			got, err := fetch(t, c.world(t), sum, nil)
			if err != nil || got.Hash != sum {
				t.Errorf("Fetch with the content hash = %+v, %v; want the release", got, err)
			}
			_, err = fetch(t, c.world(t), "t2:"+strings.Repeat("0", 64), nil)
			refusedAs(t, err, release.HashMismatch, field)
		})
	}
}

// TestATreeWithAReleaseFolderIsRefused: a tree that holds a release/ folder is
// the layout of the releases before this one, and is refused as legacy, with
// no fallback to what is in it, even when the tag and the hash are right.
// Planted failure: the folder read as the old layout, or ignored.
func TestATreeWithAReleaseFolderIsRefused(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	files["release/rulebook.json"] = files[release.RulebookTable]
	files["release/digests.txt"] = "gragas-digests 1\n"
	w := world(t, files)
	got, err := fetch(t, w, fingerprintOf(files), nil)
	refusedAs(t, err, release.Legacy, "release entry")
	if got.Root != "" || cached(t, w) != "" {
		t.Errorf("Fetch = %+v; want no release answered and none kept", got)
	}
}

// TestAChangedByteIsRefusedAgainstTheTagMessage: the tag states the
// fingerprint of the tree as it was tagged, so a byte changed in the tree
// fetched is refused as a mismatch naming the message, and the copy is not
// kept. Planted failure: the fingerprint taken from the tree fetched instead
// of compared with the message's.
func TestAChangedByteIsRefusedAgainstTheTagMessage(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	changed := maps.Clone(files)
	changed["rulebook.yaml"] = "rulebook: exampld\n"
	w := worldTagged(t, changed, porttest.TagMessage(name, version, fingerprintOf(files)))
	got, err := fetch(t, w, "", nil)
	refusedAs(t, err, release.HashMismatch, "the tag's message", fingerprintOf(files), fingerprintOf(changed))
	if got.Root != "" || cached(t, w) != "" {
		t.Errorf("Fetch = %+v; want no release answered and none kept", got)
	}
}

// TestAMovedTagWarnsAndTheReleaseIsKept: a tag that now names another commit
// than the lock holds it at is answered with the two commits, and the release
// is used all the same, since its fingerprint holds; a tag at the locked
// commit, and a lock with none, warn of nothing. Planted failure: a moved tag
// refused, or its move not said.
func TestAMovedTagWarnsAndTheReleaseIsKept(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	now, err := fetch(t, world(t, files), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	locked := strings.Repeat("b", 40)
	got, err := fetchWant(t, world(t, files), release.Want{Source: source, Version: version, Field: field, Commit: locked}, nil)
	if err != nil {
		t.Fatalf("Fetch of a moved tag = %v; want the release kept", err)
	}
	if got.Moved == nil || got.Moved.Locked != locked || got.Moved.Now != now.Commit || got.Hash != fingerprintOf(files) {
		t.Errorf("Fetch = %+v; want the move from %s to %s, and the release", got, locked, now.Commit)
	}
	same, err := fetchWant(t, world(t, files), release.Want{Source: source, Version: version, Field: field, Commit: now.Commit}, nil)
	if err != nil || same.Moved != nil {
		t.Errorf("Fetch of a tag at its locked commit = %+v, %v; want no move", same, err)
	}
}

// TestAReleaseIsRefusedAtEachFault: each plant in the fetched tag is refused
// with its own cause, and the refused copy is not kept. Planted failure: any
// one check of verify taken out.
func TestAReleaseIsRefusedAtEachFault(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	sum := fingerprintOf(files)
	noTable := maps.Clone(files)
	delete(noTable, release.RulebookTable)
	badTable := maps.Clone(files)
	badTable[release.RulebookTable] = "not json\n"
	badContract := maps.Clone(files)
	badContract[release.RulebookTable] = `{"contract":"x.1"}` + "\n"
	for name, c := range map[string]struct {
		tree    map[string]string
		message string
		hash    string
		cause   release.Cause
		words   []string
	}{
		"a hash of another release":    {files, porttest.TagMessage(name, version, sum), "t2:" + strings.Repeat("1", 64), release.HashMismatch, []string{field, version, source}},
		"a message of another version": {files, porttest.TagMessage(name, "9.9.9", sum), "", release.TagMessageBad, []string{"9.9.9"}},
		"a message of no release":      {files, "just a tag\n", "", release.TagMessageBad, []string{"just a tag", release.MadeFirst, "--content-hash"}},
		"a fingerprint of no form":     {files, "release " + name + " " + version + "\n\nfingerprint: sha256:" + strings.Repeat("a", 64) + "\n", "", release.TagMessageBad, []string{"fingerprint"}},
		"no rulebook.json":             {noTable, porttest.TagMessage(name, version, fingerprintOf(noTable)), "", release.FileMissing, []string{"the release " + release.NoTable}},
		"a rulebook.json of no JSON":   {badTable, porttest.TagMessage(name, version, fingerprintOf(badTable)), "", release.FileNotPlain, []string{release.RulebookTable}},
		"a contract of no number":      {badContract, porttest.TagMessage(name, version, fingerprintOf(badContract)), "", release.FileNotPlain, []string{"states no contract"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := worldTagged(t, c.tree, c.message)
			got, err := fetch(t, w, c.hash, nil)
			refusedAs(t, err, c.cause, c.words...)
			if got.Root != "" {
				t.Errorf("Fetch = %+v; want no release answered", got)
			}
			if cached(t, w) != "" {
				t.Error("the refused copy is kept in the cache; want it removed")
			}
		})
	}
}

// TestAReleaseOfAContractThisEngineDoesNotReadIsNotReady: a release whose
// rulebook.json names a contract of any other major ends not ready, naming both versions,
// and nothing of it is answered; so does a run with no git. Planted failure: a
// newer contract read as the current one, or refused as malformed.
func TestAReleaseOfAContractThisEngineDoesNotReadIsNotReady(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	mine, err := strconv.Atoi(major())
	if err != nil {
		t.Fatal(err)
	}
	for how, theirs := range map[string]int{
		"a newer contract major":  mine + 1,
		"an older contract major": mine - 1,
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			other := maps.Clone(files)
			other[release.RulebookTable] = strings.Replace(files[release.RulebookTable], major(), strconv.Itoa(theirs), 1)
			got, err := fetch(t, world(t, other), "", nil)
			notReadyAs(t, err, "contract", strconv.Itoa(theirs)+".0", model.ContractVersion)
			if got.Root != "" {
				t.Errorf("Fetch = %+v; want no release answered", got)
			}
		})
	}
	t.Run("no git", func(t *testing.T) {
		t.Parallel()
		w := world(t, files)
		w.RemoteMissing()
		_, err := fetch(t, w, fingerprintOf(files), nil)
		n, ok := errors.AsType[*release.NotReady](err)
		if !ok || !errors.Is(err, port.ErrUnavailable) || n.Word() != model.NotReady {
			t.Fatalf("%v; want not ready, matching port.ErrUnavailable", err)
		}
		for _, way := range []string{"programs.git", "GRAGAS_GIT", "docs/settings.md"} {
			if !strings.Contains(n.Msg, way) {
				t.Errorf("%q; want %s named, so that a new user knows what to set", n.Msg, way)
			}
		}
	})
}

// notReadyAs wants err a *release.NotReady of what, naming theirs and ours.
func notReadyAs(t *testing.T, err error, what, theirs, ours string) {
	t.Helper()
	n, ok := errors.AsType[*release.NotReady](err)
	if !ok || n.What != what || n.Theirs != theirs || n.Ours != ours {
		t.Fatalf("%v (%+v); want not ready on the %s, %s and %s", err, n, what, theirs, ours)
	}
	if n.Word() != model.NotReady {
		t.Errorf("it ends %q; want %q", n.Word(), model.NotReady)
	}
	if !strings.Contains(n.Msg, theirs) || !strings.Contains(n.Msg, ours) {
		t.Errorf("%q; want both versions named, %s and %s", n.Msg, theirs, ours)
	}
}

// TestACachedCopyThatFailsIsFetchedAgainOnce: a byte planted in the cached
// copy changes its fingerprint, so the copy is removed and the release
// fetched afresh, and the fresh copy passes. Planted failure: a cached copy
// that fails refused with no fresh fetch, or kept.
func TestACachedCopyThatFailsIsFetchedAgainOnce(t *testing.T) {
	t.Parallel()
	w := world(t, releaseFiles())
	hash := fingerprintOf(releaseFiles())
	if _, err := fetch(t, w, hash, nil); err != nil {
		t.Fatal(err)
	}
	changed := maps.Clone(releaseFiles())
	changed["rulebook.yaml"] = "rulebook: changed\n"
	w.Seed(string(cached(t, w)), changed)
	got, err := fetch(t, w, hash, nil)
	if err != nil || !got.Fresh {
		t.Fatalf("Fetch = %+v, %v; want the release fetched again", got, err)
	}
	if c, _ := w.File(cached(t, w), "rulebook.yaml"); c != releaseFiles()["rulebook.yaml"] {
		t.Errorf("after Fetch rulebook.yaml is %q; want the release's", c)
	}
}

// TestAReleaseFetchedOutsideTheCacheIsRefusedAndNotRemoved: a folder the
// Remote placed anywhere but below the releases cache is refused, and is
// not removed, since it is not the cache's. Planted failure: confine taken
// out, or the folder discarded.
func TestAReleaseFetchedOutsideTheCacheIsRefusedAndNotRemoved(t *testing.T) {
	t.Parallel()
	w := world(t, releaseFiles())
	w.Seed("/elsewhere", nil)
	p := w.Ports()
	_, err := release.Fetch(t.Context(), port.Readers{Medium: p.Medium, Remote: p.Remote}, p.Tree, "/elsewhere", release.Want{Source: source, Version: version, ContentHash: fingerprintOf(releaseFiles()), Field: field}, nil)
	refusedAs(t, err, release.Outside, "/elsewhere")
	if cached(t, w) == "" {
		t.Error("the folder outside the cache was removed; want it left")
	}
}

// TestTheWithdrawnListWarnsAndNeverRefuses: a release the withdrawn list
// names is answered with its withdrawal, and an archived rulebook with its
// successor; neither refuses the release (S11). A list that breaks its
// format is refused before anything is fetched, and a newer one is not
// ready. Planted failure: a withdrawal that refuses, a withdrawal of
// another release answered, or the list read after the fetch.
func TestTheWithdrawnListWarnsAndNeverRefuses(t *testing.T) {
	t.Parallel()
	hash := fingerprintOf(releaseFiles())
	withdrawn := []byte("format: 1\nwithdrawn:\n  - release: 1.2.2\n    reason: an older fault\n    date: 2026-11-01\n  - release: " + version + "\n    reason: a rule that refuses good code\n    date: 2026-12-01\narchived:\n  successor: example.com/next\n  date: 2026-12-02\n")
	got, err := fetch(t, world(t, releaseFiles()), hash, withdrawn)
	if err != nil {
		t.Fatalf("Fetch = %v; want the release, warned", err)
	}
	if !got.WithdrawnChecked || got.Withdrawn == nil || got.Withdrawn.Release != version || got.Withdrawn.Reason != "a rule that refuses good code" {
		t.Errorf("Fetch = %+v; want the withdrawal of %s", got, version)
	}
	if got.Archived == nil || got.Archived.Successor != "example.com/next" {
		t.Errorf("Fetch = %+v; want the archive and its successor", got)
	}
	other := []byte("format: 1\nwithdrawn:\n  - release: 1.2.2\n    reason: an older fault\n    date: 2026-11-01\n")
	got, err = fetch(t, world(t, releaseFiles()), hash, other)
	if err != nil || !got.WithdrawnChecked || got.Withdrawn != nil || got.Archived != nil {
		t.Errorf("Fetch with another release withdrawn = %+v, %v; want it checked and not withdrawn", got, err)
	}
	w := world(t, releaseFiles())
	_, err = fetch(t, w, hash, []byte("format: 1\nwithdrawn: []\nmirror: example.org\n"))
	refusedAs(t, err, release.WithdrawnMalformed, "mirror")
	if cached(t, w) != "" {
		t.Error("the release was fetched; want the withdrawn list refused first")
	}
	_, err = fetch(t, world(t, releaseFiles()), hash, []byte("format: 2\n"))
	notReadyAs(t, err, "withdrawn list", "2", "1")
}

// TestAReleaseFileIsHeldToItsByteBound: a file of exactly MaxFile
// bytes is read and listed with its digest, and one of a byte more is refused
// unread, its copy removed from the cache. Planted failure: the bound taken
// out, or > made >=.
// boundary: MaxFile
func TestAReleaseFileIsHeldToItsByteBound(t *testing.T) {
	t.Parallel()
	for name, size := range map[string]int{"at": release.MaxFile, "over": release.MaxFile + 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := releaseFiles()
			files["data/big.bin"] = strings.Repeat("a", size)
			w := world(t, files)
			got, err := fetch(t, w, fingerprintOf(files), nil)
			if size <= release.MaxFile {
				if err != nil || len(got.List.Files) != len(files) {
					t.Fatalf("Fetch with a file of %d bytes = %+v, %v; want the release", size, got, err)
				}
				return
			}
			refusedAs(t, err, release.FileNotPlain, "data/big.bin", "over the")
			if root := cached(t, w); root != "" {
				t.Errorf("the refused copy is kept in the cache at %s", root)
			}
		})
	}
}

// TestAReleaseIsHeldToItsCountOfFiles: a tree of exactly MaxEntries files is
// read and listed, and one of a file more is refused, its copy removed from
// the cache. Planted failure: the bound taken out, or > made >=.
// boundary: MaxEntries
func TestAReleaseIsHeldToItsCountOfFiles(t *testing.T) {
	t.Parallel()
	for name, count := range map[string]int{"at": release.MaxEntries, "over": release.MaxEntries + 1} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := releaseFiles()
			for i := 0; len(files) < count; i++ {
				files["data/f"+strconv.Itoa(i)] = "x"
			}
			w := world(t, files)
			got, err := fetch(t, w, fingerprintOf(files), nil)
			if count <= release.MaxEntries {
				if err != nil || len(got.List.Files) != count {
					t.Fatalf("Fetch of %d files = %d files, %v; want the release", count, len(got.List.Files), err)
				}
				return
			}
			refusedAs(t, err, release.FileNotPlain, "more than the", "files a release may")
			if root := cached(t, w); root != "" {
				t.Errorf("the refused copy is kept in the cache at %s", root)
			}
		})
	}
}

// TestATagOfAnotherRulebookIsRefusedWhenTheWantNamesOne: where the want names
// the rulebook, a tag whose message says it is a release of another rulebook
// is refused as a bad message naming both, and one the want names no rulebook
// for is read as before.
// Planted failure: the name in the message not compared with the want's.
func TestATagOfAnotherRulebookIsRefusedWhenTheWantNamesOne(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	w := worldTagged(t, files, porttest.TagMessage("other-book", version, fingerprintOf(files)))
	_, err := fetchWant(t, w, release.Want{Source: source, Version: version, Field: field, Name: name}, nil)
	refusedAs(t, err, release.TagMessageBad, "other-book", name)
	if _, err := fetchWant(t, w, release.Want{Source: source, Version: version, Field: field}, nil); err != nil {
		t.Errorf("Fetch with no name = %v; want the release", err)
	}
}

// TestATagsOwnNameIsQuotedInItsRefusal: the name a tag's message gives is
// another party's text, and a refusal writes it quoted, so a character that
// moves the cursor is read as its escape in every output.
// Planted failure: the name written as it is.
func TestATagsOwnNameIsQuotedInItsRefusal(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	const written, quoted = "other\x1b[2Kbook", `"other\x1b[2Kbook"`
	message := porttest.TagMessage(written, version, fingerprintOf(files))
	_, err := fetchWant(t, worldTagged(t, files, message), release.Want{Source: source, Version: version, Field: field, Name: name}, nil)
	refusedAs(t, err, release.TagMessageBad, quoted, strconv.Quote(name))
	_, err = release.TagStates(model.TagInfo{Annotated: true, Message: message}, name, version)
	refusedAs(t, err, release.TagMessageBad, quoted, strconv.Quote(name))
}

// TestATreeHeldToTheHashGivenWithNoRulebookIsKeptAndRefusedAgain: a tree that
// has the content hash the caller gives and no rulebook.json is refused, and its copy
// stays in the cache, so the next read in the same run finds it and is refused
// for the same reason. With another hash it is removed. Planted failure: the
// copy removed under a run that reads it twice, or a copy of another tree kept.
func TestATreeHeldToTheHashGivenWithNoRulebookIsKeptAndRefusedAgain(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	delete(files, release.RulebookTable)
	w := worldTagged(t, files, "just a tag\n")
	for range 2 {
		_, err := fetch(t, w, fingerprintOf(files), nil)
		refusedAs(t, err, release.FileMissing, release.RulebookTable)
		if cached(t, w) == "" {
			t.Fatal("the copy held to its hash was removed")
		}
	}
	_, err := fetch(t, w, "t2:"+strings.Repeat("1", 64), nil)
	refusedAs(t, err, release.HashMismatch, version)
	if cached(t, w) != "" {
		t.Error("a copy that is not the tree meant is kept in the cache")
	}
}

// TestATagThatDoesNotParseIsRefusedWithAContentHashToo: a typed content hash
// stands in for a tag that states nothing, never for one TagStates refuses.
// Planted failure: a release init and upgrade take and fetch then refuses.
func TestATagThatDoesNotParseIsRefusedWithAContentHashToo(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	sum := fingerprintOf(files)
	first := "release " + name + " " + version + "\n\n"
	for label, message := range map[string]string{
		"a fingerprint that is no tree sum":   first + "fingerprint: t2:abc\n",
		"a fingerprint line with no space":    first + "fingerprint:" + sum + "\n",
		"a fingerprint under no release line": "the next one\n\nfingerprint: " + sum + "\n",
		"a fingerprint stated a second time":  first + "fingerprint: " + sum + "\nfingerprint: " + sum + "\n",
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w := worldTagged(t, files, message)
			_, err := fetch(t, w, sum, nil)
			refusedAs(t, err, release.TagMessageBad)
			if cached(t, w) != "" {
				t.Error("the refused copy is kept in the cache; want it removed")
			}
		})
	}
}
