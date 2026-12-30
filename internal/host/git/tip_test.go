package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	"github.com/birdtable/gragas/internal/repo/nettest"
)

// cacheRepo is the one repository of w's releases cache, the source's.
func (w remoteWorld) cacheRepo(t *testing.T) string {
	t.Helper()
	repos, err := filepath.Glob(filepath.Join(w.rels, "*.git"))
	if err != nil || len(repos) != 1 {
		t.Fatalf("the releases cache holds the repositories %q, %v; want one", repos, err)
	}
	return repos[0]
}

// TestATipReadFetchesHEADAloneAndChecksOutNothing: a tip read runs the
// cache's init, the init of the run's own repository, the tip's fetch into
// it, the landing of what it received, and the three reads of the cache, in
// that order and nothing else but the adapter's version probe and hooks
// setting, and the fetch's last word is the refspec of HEAD
// to refs/gragas/tip. The cache's repository then holds that one ref, no
// tag (v1 is not fetched with it) and no index, and no folder of files is
// placed beside it and its lock: nothing was checked out. Planted: a tag in the source
// that names the tip's commit is not fetched.
func TestATipReadFetchesHEADAloneAndChecksOutNothing(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "{\"withdrawn\": []}\n"}, "list")
	story(t, w.home, w.src, "tag", "-a", "-m", "at the tip", "at-tip")
	g := w.adapter(t)
	got, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	if err != nil || string(got.Bytes) != "{\"withdrawn\": []}\n" || got.Cached {
		t.Fatalf("TipFile = %q, cached %v, %v; want the list, live", got.Bytes, got.Cached, err)
	}
	if want := story(t, w.home, w.src, "rev-parse", "HEAD"); got.Commit != want {
		t.Errorf("TipFile's commit = %s; want the source's HEAD, %s", got.Commit, want)
	}
	// the adapter's own probe of git's version and its hooks setting run
	// around these, as for every run that writes; every other verb is listed
	verbs := slices.DeleteFunc(ran(g), func(v string) bool { return v == "version" || v == "config-hooks" })
	if !slices.Equal(verbs, []string{"init-cache", "init-cache", "fetch-tip", "land-tip", "resolve-commit", "tree-files", "blob"}) {
		t.Errorf("a tip read ran %q (version and config-hooks aside); want init-cache twice, fetch-tip, land-tip, resolve-commit, tree-files, blob", verbs)
	}
	for _, r := range g.Ran() {
		if r.Verb == "fetch-tip" && (len(r.Argv) == 0 || r.Argv[len(r.Argv)-1] != "+HEAD:refs/gragas/tip") {
			t.Errorf("the tip's fetch ran %q; want its last word +HEAD:refs/gragas/tip", r.Argv)
		}
	}
	repo := w.cacheRepo(t)
	if refs := story(t, w.home, repo, "for-each-ref", "--format=%(refname)"); refs != "refs/gragas/tip" {
		t.Errorf("the cache's refs after a tip read = %q; want refs/gragas/tip alone", refs)
	}
	if _, err := os.Lstat(filepath.Join(repo, "index")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the cache's repository holds an index: %v; want none, as nothing is checked out", err)
	}
	entries, err := os.ReadDir(w.rels)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != filepath.Base(repo) && e.Name() != strings.TrimSuffix(filepath.Base(repo), ".git")+".lock" {
			t.Errorf("the releases cache holds %s beside the repository; want nothing placed", e.Name())
		}
	}
}

// TestARefusedSourceIsNeverAnsweredFromTheCache: a read that reached the
// source keeps its tip; the source's folder then holds no git dir, which
// the fetch refuses before it runs, and that refusal is the answer, with
// nothing read from the cache. The same source gone is answered from the
// cache (the suite's offline case), so the refusal is what stands between.
func TestARefusedSourceIsNeverAnsweredFromTheCache(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "{\"withdrawn\": []}\n"}, "list")
	g := w.adapter(t)
	if _, err := g.TipFile(t.Context(), w.src, contracttest.TipList); err != nil {
		t.Fatal(err)
	}
	w.gone(t)
	mkdir(t, w.src)
	got, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	if rf, ok := errors.AsType[*git.Refused](err); !ok || !strings.Contains(rf.Observed(), "is no git dir") || got.Bytes != nil || got.Commit != "" || got.Cached {
		t.Errorf("TipFile of a source with no git dir = %q at %q, cached %v, %v; want the refusal and nothing", got.Bytes, got.Commit, got.Cached, err)
	}
	if err := os.Remove(w.src); err != nil {
		t.Fatal(err)
	}
	if got, err := g.TipFile(t.Context(), w.src, contracttest.TipList); err != nil || !got.Cached {
		t.Errorf("TipFile of the source gone = cached %v, %v; want the kept tip, cached", got.Cached, err)
	}
}

// TestALinkAtTheTipIsNoFile: the list's path held at the tip as a link,
// 120000, is no file: fs.ErrNotExist, and the file it names is not read.
func TestALinkAtTheTipIsNoFile(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	link(t, "rules.yaml", filepath.Join(w.src, contracttest.TipList))
	story(t, w.home, w.src, "add", contracttest.TipList)
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "a link")
	g := w.adapter(t)
	got, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
	if !errors.Is(err, fs.ErrNotExist) || got.Bytes != nil {
		t.Errorf("TipFile of a link = %q, %v; want fs.ErrNotExist and nothing", got.Bytes, err)
	}
	if slices.Contains(ran(g), "blob") {
		t.Errorf("a tip read of a link printed a blob: %s", strings.Join(ran(g), " "))
	}
}

// held is every object the repositories of w's releases cache hold.
func (w remoteWorld) held(t *testing.T) string {
	t.Helper()
	repos, err := filepath.Glob(filepath.Join(w.rels, "*.git"))
	if err != nil || len(repos) == 0 {
		t.Fatalf("the releases cache holds the repositories %q, %v; want some", repos, err)
	}
	var all strings.Builder
	for _, repo := range repos {
		all.WriteString(story(t, w.home, repo, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)") + "\n")
	}
	return all.String()
}

// TestATipReadBringsTheOneFileAlone: an https host that takes the filter sends
// the list and not the large file beside it, which no repository of the cache
// then holds, and no tip is fetched whole. The list is read again from the kept
// tip once the host is gone.
func TestATipReadBringsTheOneFileAlone(t *testing.T) {
	t.Parallel()
	const list = "{\"withdrawn\": []}\n"
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{
		contracttest.TipList: list, "large.bin": strings.Repeat("x", 1<<20),
	}, "list")
	story(t, w.home, w.src, "config", "uploadpack.allowFilter", "true")
	base, ca, stop := closingHost(t, backend(t, w.base))
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	got, err := g.TipFile(t.Context(), base+"/src", contracttest.TipList)
	if err != nil || string(got.Bytes) != list || got.Cached {
		t.Fatalf("TipFile = %q, cached %v, %v; want the list, live", got.Bytes, got.Cached, err)
	}
	var verbs []string
	for _, r := range g.Ran() {
		if r.Verb != "version" && r.Verb != "config-hooks" {
			verbs = append(verbs, r.Verb)
		}
	}
	want := []string{"init-cache", "init-cache", "fetch-tip-https-filtered", "resolve-commit", "tree-names", "fetch-object-https", "blob"}
	if !slices.Equal(verbs, want) {
		t.Errorf("a tip read ran %q (version and config-hooks aside); want %q", verbs, want)
	}
	held := w.held(t)
	if id := story(t, w.home, w.src, "rev-parse", "HEAD:"+contracttest.TipList); !strings.Contains(held, id) {
		t.Errorf("the cache does not hold the list's object %s", id)
	}
	if id := story(t, w.home, w.src, "rev-parse", "HEAD:large.bin"); strings.Contains(held, id) {
		t.Errorf("the cache holds the large file's object %s; want the list's file alone", id)
	}
	stop()
	kept, err := g.TipFile(t.Context(), base+"/src", contracttest.TipList)
	if err != nil || string(kept.Bytes) != list || !kept.Cached || kept.Commit != got.Commit {
		t.Errorf("TipFile with the host gone = %q at %s, cached %v, %v; want the kept list at %s", kept.Bytes, kept.Commit, kept.Cached, err, got.Commit)
	}
	if _, err := g.TipFile(t.Context(), base+"/src", "large.bin"); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("a file the kept tip never brought: %v, want not fetched", err)
	}
}

// TestATipReadOfAHostThatServesNoOneFile: a host that takes no filter, and one
// of the old protocol, which refuses a fetch by id, still answer the list.
func TestATipReadOfAHostThatServesNoOneFile(t *testing.T) {
	t.Parallel()
	const list = "{\"withdrawn\": []}\n"
	for name, c := range map[string]struct {
		old   bool // the Git-Protocol header never reaches the host
		today bool // today's fetch of the whole tip answers
	}{
		"no filter":    {},
		"old protocol": {old: true, today: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: list}, "list")
			h := backend(t, w.base)
			if c.old {
				h = oldProtocol(h)
			}
			base, ca, _ := closingHost(t, h)
			g := git.WithCA(w.hostAdapter(t, nil), ca)
			got, err := g.TipFile(t.Context(), base+"/src", contracttest.TipList)
			if err != nil || string(got.Bytes) != list || got.Cached {
				t.Fatalf("TipFile = %q, cached %v, %v; want the list, live", got.Bytes, got.Cached, err)
			}
			today := slices.ContainsFunc(g.Ran(), func(r git.Ran) bool { return r.Verb == "fetch-tip-https" })
			if today != c.today {
				t.Errorf("today's fetch ran: %v, want %v", today, c.today)
			}
		})
	}
}

// TestATipReadRefusesAListPastTheCap: a list over 4 MiB, on a host that takes
// the filter, is refused and not cut.
func TestATipReadRefusesAListPastTheCap(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: strings.Repeat("x", 4<<20+1)}, "list")
	story(t, w.home, w.src, "config", "uploadpack.allowFilter", "true")
	base, ca, _ := closingHost(t, backend(t, w.base))
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	got, err := g.TipFile(t.Context(), base+"/src", contracttest.TipList)
	if !errors.Is(err, gitrun.ErrPastCap) || got.Bytes != nil {
		t.Errorf("TipFile = %d bytes, %v; want none and past the cap", len(got.Bytes), err)
	}
}

// oldProtocol is h asked as a client of git's first protocol asks it.
func oldProtocol(h nettest.Handler) nettest.Handler {
	return nettest.HandlerFunc(func(rw nettest.ResponseWriter, r *nettest.Request) {
		r.Header.Del("Git-Protocol")
		h.ServeHTTP(rw, r)
	})
}
