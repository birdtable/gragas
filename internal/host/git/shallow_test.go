package git_test

import (
	"github.com/birdtable/gragas/internal/digest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port/contracttest"
	"github.com/birdtable/gragas/internal/repo/nettest"
)

// twoReleases is newRemote's world with TheRelease tagged v1.0.0 and a
// second commit, over it, tagged v2.0.0.
func twoReleases(t *testing.T) remoteWorld {
	t.Helper()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	story(t, w.home, w.src, "tag", "-a", "-m", "first", "v1.0.0")
	commitAll(t, w.home, w.src, releaseWith("two\n"), "v2")
	story(t, w.home, w.src, "tag", "-a", "-m", "second", "v2.0.0")
	return w
}

// releaseWith is TheRelease with added.txt holding text.
func releaseWith(text string) map[string]string {
	want := contracttest.TheRelease()
	want["added.txt"] = text
	return want
}

// held checks that the folder a fetch answered holds want.
func held(t *testing.T, root string, want map[string]string) {
	t.Helper()
	if got := fileSet(t, root); !mapsEqual(got, want) {
		t.Errorf("%s holds %q, want %q", root, got, want)
	}
}

// TestAReleaseIsFetchedWithNoHistory: the cache takes the commit a tag
// names and its tree and no history, and what is written out of it, through
// the repository that borrows the cache's objects, holds that commit's
// files; a second tag, its message and the branch tip are read after it.
// Risk: a fetch brings the whole history of a rulebook, minutes on a slow
// line, or a shallow cache writes out a release short of a file.
func TestAReleaseIsFetchedWithNoHistory(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	g := w.adapter(t)
	second, err := g.Fetch(t.Context(), w.src, "v2.0.0")
	if err != nil {
		t.Fatal(err)
	}
	held(t, string(second), releaseWith("two\n"))
	repo := w.cacheRepo(t)
	if got := story(t, w.home, repo, "rev-list", "--count", "--all"); got != "1" {
		t.Errorf("the cache holds %s commits, want the tag's alone", got)
	}
	first, err := g.Fetch(t.Context(), w.src, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	held(t, string(first), contracttest.TheRelease())
	tag, err := g.Tag(t.Context(), w.src, "1.0.0")
	if err != nil || tag.Message != "first\n" {
		t.Errorf("Tag = %q, %v; want the first release's message", tag.Message, err)
	}
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "withdrawn: []\n"}, "list")
	tip, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	if err != nil || string(tip.Bytes) != "withdrawn: []\n" || tip.Cached {
		t.Errorf("TipFile = %q, cached %v, %v; want the list, live", tip.Bytes, tip.Cached, err)
	}
	if got := story(t, w.home, repo, "rev-list", "--count", "refs/gragas/tip"); got != "1" {
		t.Errorf("the cache holds %s commits of the tip, want the tip alone", got)
	}
}

// TestAFetchWithTheParentDeepensACachedRelease: an adapter made with Parent
// takes the tag's commit and its parent and nothing older, also into a cache
// that holds that release already with no history.
// Risk: pin-place finds no source in a release another command fetched.
func TestAFetchWithTheParentDeepensACachedRelease(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	commitAll(t, w.home, w.src, releaseWith("three\n"), "v3")
	story(t, w.home, w.src, "tag", "-a", "-m", "third", "v3.0.0")
	if _, err := w.adapter(t).Fetch(t.Context(), w.src, "v3.0.0"); err != nil {
		t.Fatal(err)
	}
	g := w.hostAdapter(t, func(c *git.Config) { c.Parent = true })
	if _, err := g.Fetch(t.Context(), w.src, "v3.0.0"); err != nil {
		t.Fatal(err)
	}
	if got := story(t, w.home, w.cacheRepo(t), "rev-list", "--count", "refs/tags/v3.0.0"); got != "2" {
		t.Errorf("the cache holds %s commits of the tag, want it and its parent", got)
	}
}

// TestANewTagIsFetchedIntoACacheOfWholeHistory: a cache filled with whole
// history, as one already on a machine is, takes a later tag, and the new
// release and an older one are whole.
// Risk: a cache already on a machine stops working.
func TestANewTagIsFetchedIntoACacheOfWholeHistory(t *testing.T) {
	t.Parallel()
	w := twoReleases(t)
	g := w.adapter(t)
	if _, err := g.Fetch(t.Context(), w.src, "v2.0.0"); err != nil {
		t.Fatal(err)
	}
	repo := w.cacheRepo(t)
	story(t, w.home, repo, "fetch", "-q", "--unshallow", "--no-tags", w.src, "HEAD")
	if _, err := os.Lstat(filepath.Join(repo, "shallow")); err == nil {
		t.Fatal("the planted cache is still shallow")
	}
	commitAll(t, w.home, w.src, releaseWith("three\n"), "v3")
	story(t, w.home, w.src, "tag", "-a", "-m", "third", "v3.0.0")
	third, err := g.Fetch(t.Context(), w.src, "v3.0.0")
	if err != nil {
		t.Fatal(err)
	}
	held(t, string(third), releaseWith("three\n"))
	first, err := g.Fetch(t.Context(), w.src, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	held(t, string(first), contracttest.TheRelease())
}

// staticHost serves dir's files at /src over https and nothing of git's
// smart protocol, as a plain web server over a repository does.
func staticHost(t *testing.T, dir string) (base, ca string) {
	t.Helper()
	return hostOn(t, nettest.HandlerFunc(func(rw nettest.ResponseWriter, r *nettest.Request) {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(r.URL.Path, "/src"))))
		if err != nil {
			nettest.Error(rw, "not found", 404)
			return
		}
		_, _ = rw.Write(b)
	}))
}

// TestAFetchFromAHostWithoutTheSmartProtocolSaysWhatToDo: a plain web
// server over a repository cannot serve a fetch with no history, and the
// error says so and names the step, leaving no file of the release.
// Risk: git's own line alone tells the reader nothing to do.
func TestAFetchFromAHostWithoutTheSmartProtocolSaysWhatToDo(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	story(t, w.home, w.src, "update-server-info")
	base, ca := staticHost(t, filepath.Join(w.src, ".git"))
	_, err := git.WithCA(w.hostAdapter(t, nil), ca).Fetch(t.Context(), base+"/src", "v1")
	if err == nil || !strings.Contains(err.Error(), "does not serve git's smart protocol, which gragas needs; use an address of it that does") {
		t.Errorf("Fetch from a static host = %v; want the step", err)
	}
}

// TestAKeptTipFromAHostThatNowServesOnlyFilesSaysWhy: a tip read from a host
// without the smart protocol, after one was kept, answers the kept tip and
// names that reason, not a source that could not be reached.
func TestAKeptTipFromAHostThatNowServesOnlyFilesSaysWhy(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "withdrawn: []\n"}, "list")
	story(t, w.home, w.src, "update-server-info")
	base, ca := staticHost(t, filepath.Join(w.src, ".git"))
	url := base + "/src"
	if _, err := w.adapter(t).TipFile(t.Context(), w.src, contracttest.TipList); err != nil {
		t.Fatal(err)
	}
	// the tip the path source's cache repository kept is made the host's, by
	// the name a source's repository has
	if err := os.Rename(w.cacheRepo(t), filepath.Join(w.rels, digest.Hex([]byte(url))[:32]+".git")); err != nil {
		t.Fatal(err)
	}
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	got, err := g.TipFile(t.Context(), url, contracttest.TipList)
	if err != nil || !got.Cached || got.Unread != "does not serve git's smart protocol, which gragas needs" {
		t.Errorf("TipFile = %+v, %v; want the kept tip and why the source was not read", got, err)
	}
}
