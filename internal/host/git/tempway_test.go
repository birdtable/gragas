package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"

	"github.com/birdtable/gragas/internal/host/git"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// tempAsker is one call that needs a work folder in the temp folder.
type tempAsker struct {
	name string
	ask  func(g *git.Git) error
}

// tempAskers is each call of the adapter that needs a work folder in the temp
// folder, over the work tree and the source of w and the release folder.
func tempAskers(t *testing.T, w remoteWorld, release string) []tempAsker {
	t.Helper()
	return []tempAsker{
		{"the commit", func(g *git.Git) error {
			_, err := g.Commit(t.Context(), w.root, []string{"rules.yaml"}, "release two")
			return err
		}},
		{"the reading of a tag", func(g *git.Git) error {
			_, err := g.Tag(t.Context(), w.src, "1.0.0")
			return err
		}},
		{"the fetch of a release", func(g *git.Git) error {
			_, err := g.Fetch(t.Context(), w.src, "v1")
			return err
		}},
		{"the tip of a source, none kept", func(g *git.Git) error {
			_, err := g.TipFile(t.Context(), w.src, contracttest.TipList)
			return err
		}},
		{"a match", func(g *git.Git) error {
			_, err := g.Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), false)
			return err
		}},
		{"a tagged folder", func(g *git.Git) error {
			_, err := g.TagFolder(t.Context(), w.root, release, "v1.0.0", "release")
			return err
		}},
	}
}

// TestEveryCallThatNeedsTheTempFolderSaysTheWayOut: with a temp folder its
// group can write, each call that makes a work folder there is still refused,
// as not ready, in words that name the folder and with the trust walk's fix as
// the step, and it leaves no commit, no tag and no folder behind. It sets the
// temp folder, so it cannot be parallel. Planted failures: tempRefused left out
// of the commit, of the reading of a tag, and of what a fetch is received in.
func TestEveryCallThatNeedsTheTempFolderSaysTheWayOut(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	release := folderOf(t, releaseFiles())
	story(t, w.home, w.src, "tag", "-a", "-m", "the first", "v1.0.0")
	head := story(t, w.home, string(w.root), "rev-parse", "HEAD")
	writeFile(t, filepath.Join(string(w.root), "rules.yaml"), "two\n")
	dir := tempAt(t, "tmp")
	loose := os.TempDir()
	trusttest.Loosen(t, loose, trusttest.GroupWrites)
	for _, a := range tempAskers(t, w, release) {
		err := a.ask(w.adapter(t))
		not, ok := errors.AsType[*git.NotReady](err)
		if !ok {
			t.Errorf("%s = %v; want not ready", a.name, err)
			continue
		}
		if !strings.Contains(not.Observed(), loose) || len(not.Steps()) == 0 || !strings.Contains(not.Hint(), loose) {
			t.Errorf("%s says %q, with the steps %q; want both to name %s", a.name, not.Observed(), not.Steps(), loose)
		}
	}
	if got := story(t, w.home, string(w.root), "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved to %s", got)
	}
	if got := story(t, w.home, string(w.root), "tag", "-l"); got != "" {
		t.Errorf("the tags are %q, want none", got)
	}
	if left := foldersNamed(t, dir, ".gragas-"); len(left) != 0 {
		t.Errorf("the refusals left %q", left)
	}
}

// TestATempFolderInAFolderKeptApartIsRefusedByThatFoldersName: with the temp
// folder inside each folder a call keeps its work folder apart from, the call
// is not ready, in words that name that folder and what it is, and its one step
// names every folder the call keeps apart; with the temp folder set as the step
// says, the call is made. Only of the work tree is it said that a head can
// commit a file there. It sets the temp folder, so it cannot be parallel.
// Planted failures: the work tree named for each; the first folder named for
// each; the step naming the refused folder alone.
func TestATempFolderInAFolderKeptApartIsRefusedByThatFoldersName(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	story(t, w.home, w.src, "tag", "-a", "-m", "the first", "v1.0.0")
	mkdir(t, w.rels)
	release := resolved(t, filestest.Private(t))
	write(t, release, releaseFiles())
	writeFile(t, filepath.Join(string(w.root), "rules.yaml"), "two\n")
	outside := resolved(t, filestest.Private(t)) // made while the temp folder is still there
	asks := map[string]func(*git.Git) error{}
	for _, a := range tempAskers(t, w, release) {
		asks[a.name] = a.ask
	}
	root := "the work tree " + hosttrust.Quote(filepath.FromSlash(string(w.root)))
	rels, src := "the releases cache "+hosttrust.Quote(w.rels), "the source folder "+hosttrust.Quote(w.src)
	folder := "the release folder " + hosttrust.Quote(release)
	for _, c := range []struct{ call, in, named, outside string }{
		{"the commit", string(w.root), root, root},
		{"the reading of a tag", w.rels, rels, rels + " and " + src},
		{"the reading of a tag", w.src, src, rels + " and " + src},
		{"the fetch of a release", w.rels, rels, rels + " and " + src},
		{"the fetch of a release", w.src, src, rels + " and " + src},
		{"a match", string(w.root), root, root},
		{"a tagged folder", string(w.root), root, root + " and " + folder},
		{"a tagged folder", release, folder, root + " and " + folder},
	} {
		// The temp folder is made in the folder for this row alone, so no later
		// row finds it in a tree it reads.
		in := filepath.Join(filepath.FromSlash(c.in), "tmp")
		tempIn(t, filepath.FromSlash(c.in), "tmp")
		err := asks[c.call](w.adapter(t))
		if rerr := os.RemoveAll(in); rerr != nil {
			t.Fatal(rerr)
		}
		not, ok := errors.AsType[*git.NotReady](err)
		if !ok {
			t.Errorf("%s, with the temp folder in %s = %v; want not ready", c.call, c.in, err)
			continue
		}
		seen := "the temp folder is, or is inside, or holds, " + c.named
		steps := []string{"set the temp folder (TMPDIR, or TMP on Windows) to a folder outside " + c.outside}
		if !strings.HasPrefix(not.Observed(), seen) || !slices.Equal(not.Steps(), steps) {
			t.Errorf("%s, with the temp folder in %s, says %q, with the steps %q; want it to begin %q, and the steps %q",
				c.call, c.in, not.Observed(), not.Steps(), seen, steps)
		}
		if said := strings.Contains(not.Observed(), "a head can commit"); said != (c.named == root) {
			t.Errorf("%s, with the temp folder in %s, says %q: that a head can commit there = %t", c.call, c.in, not.Observed(), said)
		}
	}
	tempIn(t, outside, "tmp")
	for _, call := range []string{"the commit", "the reading of a tag", "the fetch of a release", "a match", "a tagged folder"} {
		if err := asks[call](w.adapter(t)); err != nil {
			t.Errorf("%s, with the temp folder set as the step says = %v; want it made", call, err)
		}
	}
}

// TestAKeptTipSaysWhyTheSourceWasNotAsked: with a temp folder its group can
// write no source is asked, so the tip the cache kept answers, marked as from
// the cache, and its words say that the source was not asked, what was seen and
// the fix, never that the source could not be reached. With no tip kept the
// answer is not ready and matches port.ErrNotFetched. It sets the temp folder,
// so it cannot be parallel. Planted failures: notAsked taken for a refusal of
// the source, so that no kept tip answers; its words left out of reachWords.
func TestAKeptTipSaysWhyTheSourceWasNotAsked(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	commitAll(t, w.home, w.src, map[string]string{contracttest.TipList: "{\"withdrawn\": []}\n"}, "list")
	live, err := w.adapter(t).TipFile(t.Context(), w.src, contracttest.TipList)
	if err != nil || live.Cached {
		t.Fatalf("TipFile = cached %v, %v; want a live read", live.Cached, err)
	}
	tempAt(t, "tmp")
	loose := os.TempDir()
	trusttest.Loosen(t, loose, trusttest.GroupWrites)
	got, err := w.adapter(t).TipFile(t.Context(), w.src, contracttest.TipList)
	if err != nil || !got.Cached || got.Commit != live.Commit {
		t.Fatalf("TipFile with the temp folder refused = %q, cached %v, %v; want the kept tip %q, cached", got.Commit, got.Cached, err, live.Commit)
	}
	_, refused := w.adapter(t).Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), false)
	not, ok := errors.AsType[*git.NotReady](refused)
	if !ok {
		t.Fatalf("a match with the temp folder refused = %v; want not ready", refused)
	}
	if want := "was not asked: " + not.Observed() + "; to mend it: " + strings.Join(not.Steps(), "; "); got.Unread != want {
		t.Errorf("the kept tip says the source %q; want %q", got.Unread, want)
	}
	w.rels = filepath.Join(w.base, "empty")
	none, err := w.adapter(t).TipFile(t.Context(), w.src, contracttest.TipList)
	if _, ok := errors.AsType[*git.NotReady](err); !ok || !errors.Is(err, port.ErrNotFetched) || none.Commit != "" {
		t.Errorf("TipFile with the temp folder refused and no tip kept = %q, %v; want not ready, matching port.ErrNotFetched", none.Commit, err)
	}
}
