package release_test

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	source  = "example.com/rulebook"
	version = "1.2.3"
	tag     = "v" + version
	cache   = "/cache/releases"
	field   = "rulebook.yaml: extends.content_hash"
)

// releaseFiles are the files of the release the tests seed, all but its
// digest list.
func releaseFiles() map[string]string {
	return map[string]string{
		"release/bundle.json":    "{}\n",
		"release/changelog.json": "{\"releases\":[]}\n",
		"rulebook.yaml":          "rulebook: example\n",
		"go/errors/rules.yaml":   "rules: []\n",
	}
}

// listOf is the digest list of files as the release writer writes it, in
// the format and contract given.
func listOf(files map[string]string, format int, contract string) []byte {
	l := release.List{Format: format, Contract: contract}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		l.Files = append(l.Files, release.Entry{Path: p, Digest: digest.Hex([]byte(files[p]))})
	}
	return release.MarshalList(l)
}

// current is the digest list of files in this engine's format and contract.
func current(files map[string]string) []byte {
	return listOf(files, model.FormatVersion, model.ContractVersion)
}

// tagged is the tag's tree: files, and list at ListPath.
func tagged(files map[string]string, list []byte) map[string]string {
	out := maps.Clone(files)
	out[release.ListPath] = string(list)
	return out
}

// world is a world whose releases cache is seeded and whose source holds
// the tag with the tree given.
func world(t *testing.T, tree map[string]string) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Seed(cache, nil)
	w.SeedRelease(source, tag, tree)
	return w
}

func fetch(t *testing.T, w *porttest.World, hash string, withdrawn []byte) (release.Fetched, error) {
	t.Helper()
	p := w.Ports()
	return release.Fetch(t.Context(), p.Remote, p.Tree, cache, release.Want{Source: source, Version: version, ContentHash: hash, Field: field}, withdrawn)
}

// cached is the world's copy of the release, "" when it holds none.
func cached(t *testing.T, w *porttest.World) model.Root {
	t.Helper()
	root, err := w.Ports().Remote.Fetched(t.Context(), source, tag)
	if errors.Is(err, port.ErrNotFetched) {
		return ""
	} else if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestAReleaseWithTheHashGivenIsFetchedAndKept: a release whose digest
// list has the content hash the maintainer gave, every file of its tag
// listed with its digest, is fetched and answered with its list; a second
// fetch holds the cached copy to the same checks and keeps it. The tree's
// sum, a project pin's form, is read the same way. Planted failure: the
// hash compared to anything but the list's digest, or the cached copy
// fetched again on every run.
func TestAReleaseWithTheHashGivenIsFetchedAndKept(t *testing.T) {
	t.Parallel()
	list := current(releaseFiles())
	w := world(t, tagged(releaseFiles(), list))
	hash := digest.Prefixed(list)
	got, err := fetch(t, w, hash, nil)
	if err != nil {
		t.Fatalf("Fetch = %v; want the release", err)
	}
	if !got.Fresh || got.Hash != hash || len(got.List.Files) != len(releaseFiles()) || got.Root == "" {
		t.Errorf("Fetch = %+v; want it fetched now, with the hash and every file listed", got)
	}
	if got.WithdrawnChecked || got.Withdrawn != nil || got.Archived != nil {
		t.Errorf("Fetch = %+v; want no withdrawn list checked, since none was given", got)
	}
	again, err := fetch(t, w, hash, nil)
	if err != nil || again.Fresh || again.Hash != hash {
		t.Errorf("a second Fetch = %+v, %v; want the cached copy kept", again, err)
	}

	sumWorld := world(t, tagged(releaseFiles(), list))
	root, err := sumWorld.Ports().Remote.Fetch(t.Context(), source, tag)
	if err != nil {
		t.Fatal(err)
	}
	sum, err := sumWorld.Ports().Remote.Sum(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	byTree := world(t, tagged(releaseFiles(), list))
	if got, err := fetch(t, byTree, sum, nil); err != nil || got.Hash != sum {
		t.Errorf("Fetch by the tree's sum %s = %+v, %v; want the release", sum, got, err)
	}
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

// TestAHashThatIsEmptyOrNoHashIsRefusedBeforeAnythingIsFetched: the content
// hash is the maintainer's (S67, S69), and nothing is fetched without one
// in a form the engine reads. Planted failure: an empty hash taken as "any
// release", or a hash of another form fetched and compared.
func TestAHashThatIsEmptyOrNoHashIsRefusedBeforeAnythingIsFetched(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		hash  string
		cause release.Cause
	}{
		"empty":                {"", release.HashEmpty},
		"uppercase hex":        {"sha256:" + strings.Repeat("AB", 32), release.HashForm},
		"short":                {"sha256:" + strings.Repeat("a", 63), release.HashForm},
		"another algorithm":    {"md5:" + strings.Repeat("a", 64), release.HashForm},
		"no prefix":            {strings.Repeat("a", 64), release.HashForm},
		"a prefix and nothing": {"t2:", release.HashForm},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := world(t, tagged(releaseFiles(), current(releaseFiles())))
			_, err := fetch(t, w, c.hash, nil)
			refusedAs(t, err, c.cause, field)
			if cached(t, w) != "" {
				t.Error("the release was fetched; want nothing fetched")
			}
		})
	}
}

// TestAReleaseHeldToItsDigestsIsRefusedAtEachFault: each plant in the
// fetched tag is refused with its own cause, and the refused copy is not
// kept. Each plant but the first has the hash the maintainer would have
// given its digest list, so the check after the hash is the one that
// refuses. Planted failure: any one check of holds or readList taken out.
func TestAReleaseHeldToItsDigestsIsRefusedAtEachFault(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	flipped := maps.Clone(files)
	flipped["rulebook.yaml"] = "rulebook: exampld\n"
	fewer := maps.Clone(files)
	delete(fewer, "go/errors/rules.yaml")
	extra := maps.Clone(files)
	extra["go/errors/extra.yaml"] = "rules: [x]\n"
	twice := []byte(strings.Replace(string(current(files)), "  rulebook.yaml\n", "  rulebook.yaml\n"+digest.Hex([]byte(files["rulebook.yaml"]))+"  rulebook.yaml\n", 1))
	for name, c := range map[string]struct {
		tree  map[string]string
		hash  string // "" is the digest of the tree's list
		cause release.Cause
		words []string
	}{
		"a hash of another release": {tree: tagged(files, current(files)), hash: digest.Prefixed([]byte("another list\n")), cause: release.HashMismatch, words: []string{field, version}},
		"a flipped byte":            {tree: tagged(flipped, current(files)), cause: release.FileChanged, words: []string{"rulebook.yaml"}},
		"a missing digest line":     {tree: tagged(files, current(fewer)), cause: release.FileUnlisted, words: []string{"go/errors/rules.yaml"}},
		"an extra unlisted file":    {tree: tagged(extra, current(files)), cause: release.FileUnlisted, words: []string{"go/errors/extra.yaml"}},
		"a listed file missing":     {tree: tagged(fewer, current(files)), cause: release.FileMissing, words: []string{"go/errors/rules.yaml"}},
		"no digest list":            {tree: files, hash: digest.Prefixed(current(files)), cause: release.ListMissing, words: []string{release.ListPath}},
		"a path named twice":        {tree: tagged(files, twice), cause: release.ListMalformed, words: []string{"rulebook.yaml", "named twice"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := world(t, c.tree)
			hash := c.hash
			if hash == "" {
				hash = digest.Prefixed([]byte(c.tree[release.ListPath]))
			}
			got, err := fetch(t, w, hash, nil)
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

// TestAReleaseOfAVersionThisEngineDoesNotReadIsNotReady: a release written
// in a newer or older format, a newer contract major, or a newer digest
// list ends not ready, naming both versions, and nothing of it is read; so
// does a run with no git. Planted failure: a newer version read as the
// current one, or refused as malformed.
func TestAReleaseOfAVersionThisEngineDoesNotReadIsNotReady(t *testing.T) {
	t.Parallel()
	files := releaseFiles()
	ours := model.FormatVersion
	mine, _, _ := strings.Cut(model.ContractVersion, ".")
	major, err := strconv.Atoi(mine)
	if err != nil {
		t.Fatal(err)
	}
	newerContract := strconv.Itoa(major+1) + ".0"
	newerList := []byte(strings.Replace(string(current(files)), "gragas-digests 1\n", "gragas-digests 2\n", 1))
	for name, c := range map[string]struct {
		list               []byte
		what, theirs, mine string
	}{
		"a newer format":         {listOf(files, ours+1, model.ContractVersion), "format", strconv.Itoa(ours + 1), strconv.Itoa(ours)},
		"an older format":        {listOf(files, ours-2, model.ContractVersion), "format", strconv.Itoa(ours - 2), strconv.Itoa(ours)},
		"a newer contract major": {listOf(files, ours, newerContract), "contract", newerContract, model.ContractVersion},
		"a newer digest list":    {newerList, "digest list", "2", "1"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := world(t, tagged(files, c.list))
			got, err := fetch(t, w, digest.Prefixed(c.list), nil)
			notReadyAs(t, err, c.what, c.theirs, c.mine)
			if got.Root != "" {
				t.Errorf("Fetch = %+v; want no release answered", got)
			}
		})
	}
	t.Run("the format before this engine's is read", func(t *testing.T) {
		t.Parallel()
		list := listOf(files, ours-1, model.ContractVersion)
		if _, err := fetch(t, world(t, tagged(files, list)), digest.Prefixed(list), nil); err != nil {
			t.Errorf("Fetch of format %d = %v; want it read", ours-1, err)
		}
	})
	t.Run("no git", func(t *testing.T) {
		t.Parallel()
		w := world(t, tagged(files, current(files)))
		w.RemoteMissing()
		_, err := fetch(t, w, digest.Prefixed(current(files)), nil)
		n, ok := errors.AsType[*release.NotReady](err)
		if !ok || !errors.Is(err, port.ErrUnavailable) || n.Word() != model.NotReady {
			t.Errorf("%v; want not ready, matching port.ErrUnavailable", err)
		}
	})
}

// TestACachedCopyThatFailsIsFetchedAgainOnce: a byte planted in the cached
// copy fails its digest, so the copy is removed and the release fetched
// afresh, and the fresh copy passes. Planted failure: a cached copy that
// fails refused with no fresh fetch, or kept.
func TestACachedCopyThatFailsIsFetchedAgainOnce(t *testing.T) {
	t.Parallel()
	list := current(releaseFiles())
	w := world(t, tagged(releaseFiles(), list))
	hash := digest.Prefixed(list)
	if _, err := fetch(t, w, hash, nil); err != nil {
		t.Fatal(err)
	}
	changed := tagged(releaseFiles(), list)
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
	list := current(releaseFiles())
	w := world(t, tagged(releaseFiles(), list))
	w.Seed("/elsewhere", nil)
	p := w.Ports()
	_, err := release.Fetch(t.Context(), p.Remote, p.Tree, "/elsewhere", release.Want{Source: source, Version: version, ContentHash: digest.Prefixed(list), Field: field}, nil)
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
	list := current(releaseFiles())
	hash := digest.Prefixed(list)
	withdrawn := []byte("format: 1\nwithdrawn:\n  - release: 1.2.2\n    reason: an older fault\n    date: 2026-11-01\n  - release: " + version + "\n    reason: a rule that refuses good code\n    date: 2026-12-01\narchived:\n  successor: example.com/next\n  date: 2026-12-02\n")
	got, err := fetch(t, world(t, tagged(releaseFiles(), list)), hash, withdrawn)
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
	got, err = fetch(t, world(t, tagged(releaseFiles(), list)), hash, other)
	if err != nil || !got.WithdrawnChecked || got.Withdrawn != nil || got.Archived != nil {
		t.Errorf("Fetch with another release withdrawn = %+v, %v; want it checked and not withdrawn", got, err)
	}
	w := world(t, tagged(releaseFiles(), list))
	_, err = fetch(t, w, hash, []byte("format: 1\nwithdrawn: []\nmirror: example.org\n"))
	refusedAs(t, err, release.WithdrawnMalformed, "mirror")
	if cached(t, w) != "" {
		t.Error("the release was fetched; want the withdrawn list refused first")
	}
	_, err = fetch(t, world(t, tagged(releaseFiles(), list)), hash, []byte("format: 2\n"))
	notReadyAs(t, err, "withdrawn list", "2", "1")
}

// TestAReleaseFileIsHeldToItsByteBound: a listed file of exactly MaxFile
// bytes is read and held to its digest, and one of a byte more is refused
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
			list := current(files)
			w := world(t, tagged(files, list))
			got, err := fetch(t, w, digest.Prefixed(list), nil)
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
