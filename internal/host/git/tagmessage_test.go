package git_test

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// tagged is newRemote whose source has the annotated tag v1.0.0, at the commit
// answered.
func tagged(t *testing.T) (w remoteWorld, commit string) {
	t.Helper()
	w = newRemote(t, map[string]string{"rules.yaml": "one\n"})
	story(t, w.home, w.src, "tag", "-a", "-m", contracttest.TheTagMessage, "v1.0.0")
	return w, strings.TrimSpace(story(t, w.home, w.src, "rev-parse", "v1.0.0^{commit}"))
}

// saysTheRelease fails t unless info is the annotated tag of tagged at commit.
func saysTheRelease(t *testing.T, info model.TagInfo, err error, commit string) {
	t.Helper()
	if err != nil || !info.Annotated || info.Folder || info.Commit != commit ||
		strings.TrimSpace(info.Message) != strings.TrimSpace(contracttest.TheTagMessage) {
		t.Errorf("Tag = %+v, %v; want the annotated tag's message at the commit %s", info, err, commit)
	}
}

// kept is each path below dir with its mode, its time and a file's digest.
func kept(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = fmt.Sprint(info.Mode(), info.ModTime().UnixNano())
		if info.Mode().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			out[p] += " " + digest.Hex(data)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// tagFolders is each repository a run of g fetched a tag's message into.
func tagFolders(g *git.Git) map[string]bool {
	out := map[string]bool{}
	for _, r := range g.Ran() {
		for _, a := range append([]string{r.Dir}, r.Argv...) {
			if _, p, ok := strings.Cut(a, "="); ok {
				a = p
			}
			if filepath.Base(a) == "tag.git" {
				out[a] = true
			}
		}
	}
	return out
}

// leftNone fails t unless g made a folder for a tag and it is gone.
func leftNone(t *testing.T, g *git.Git) {
	t.Helper()
	folders := tagFolders(g)
	if len(folders) == 0 {
		t.Fatalf("no run was made in a tag's own repository: %s", git.Shown(g.Ran()))
	}
	for f := range folders {
		if _, err := os.Lstat(filepath.Dir(f)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the work folder of %s is still there: %v", f, err)
		}
	}
}

// TestATagsMessageLeavesTheCacheAsItWas: Tag makes no releases cache where
// there is none, and changes no file of one that holds the release, even when
// the source's tag has moved: it answers what the source says now, and Held
// what was fetched. Planted: Tag fetching into the cache's own repository.
func TestATagsMessageLeavesTheCacheAsItWas(t *testing.T) {
	t.Parallel()
	w, commit := tagged(t)
	g := w.adapter(t)
	info, err := g.Tag(t.Context(), w.src, "1.0.0")
	saysTheRelease(t, info, err, commit)
	if _, err := os.Lstat(w.rels); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the releases cache after Tag: %v; want none made", err)
	}
	if _, err := g.Release(t.Context(), w.src, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	was := kept(t, w.rels)
	commitAll(t, w.home, w.src, map[string]string{"rules.yaml": "r: 2\n"}, "v2")
	story(t, w.home, w.src, "tag", "-f", "-a", "-m", contracttest.TheTagMessage, "v1.0.0")
	moved := strings.TrimSpace(story(t, w.home, w.src, "rev-parse", "v1.0.0^{commit}"))
	info, err = g.Tag(t.Context(), w.src, "1.0.0")
	saysTheRelease(t, info, err, moved)
	if now := kept(t, w.rels); !maps.Equal(was, now) {
		t.Errorf("the releases cache changed:\n%v\nwas\n%v", now, was)
	}
	held, err := g.Held(t.Context(), w.src, "1.0.0")
	if err != nil || held.Info.Commit != commit || moved == commit {
		t.Errorf("Held = %+v, %v; want the commit fetched, %s", held, err, commit)
	}
}

// TestATagsMessageLeavesNoFolderBehind: the folder Tag fetches into is gone
// when it answers, when the source holds no such tag, and when the fetch is
// ended at its deadline. Planted: the work folder not removed on an error.
func TestATagsMessageLeavesNoFolderBehind(t *testing.T) {
	t.Parallel()
	t.Run("an answer and a refusal", func(t *testing.T) {
		t.Parallel()
		w, commit := tagged(t)
		g := w.adapter(t)
		info, err := g.Tag(t.Context(), w.src, "1.0.0")
		saysTheRelease(t, info, err, commit)
		leftNone(t, g)
		g = w.adapter(t)
		if info, err := g.Tag(t.Context(), w.src, "9.0.0"); err == nil || info != (model.TagInfo{}) {
			t.Errorf("Tag of a version the source does not hold = %+v, %v; want an error and no answer", info, err)
		}
		leftNone(t, g)
	})
	t.Run("the deadline", func(t *testing.T) {
		t.Parallel()
		ssh := program(t, "ssh")
		// as TestAFetchAtItsDeadlineEndsItsSSH: a try whose ssh was not
		// reached in time says nothing, and the wait is doubled
		for wait := time.Second; ; wait *= 2 {
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			s, reached, _ := serveHanging(t)
			writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), s.known())
			g := git.WithWait(w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }), wait)
			info, err := g.Tag(t.Context(), "ssh://127.0.0.1:"+s.port+sourcePath, "1.0.0")
			if !errors.Is(err, git.ErrDeadline) || info != (model.TagInfo{}) {
				t.Fatalf("Tag = %+v, %v; want failed at the deadline and no answer", info, err)
			}
			select {
			case <-reached:
				leftNone(t, g)
				return
			default:
				if wait >= 8*time.Second {
					t.Fatalf("the ssh never reached the server, even given a wait of %s", wait)
				}
			}
		}
	})
}

// TestAServerWithNoFilterGivesTheSameAnswer: a host that takes a filter, one
// that takes none, git's default, and a path, whatever it takes, answer alike.
// That the first one sent no file is shown by a file its repository has lost:
// the tag is still answered there, with every object that came checked, and it
// is not where the whole tag is sent. Planted: tagOnly without its filter.
func TestAServerWithNoFilterGivesTheSameAnswer(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name, filter string
		ssh, alone   bool
	}{
		{"a host that takes none", "false", true, false},
		{"a host that takes one", "true", true, true},
		{"a path that takes none", "false", false, false},
		{"a path that takes one", "true", false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w, commit := tagged(t)
			gittest.SetConfig(t, w.src, "uploadpack.allowFilter", tt.filter)
			from, set := w.src, func(*git.Config) {}
			if tt.ssh {
				s := serveSSH(t, w.src, nil)
				writeFile(t, filepath.Join(w.home, ".ssh", "known_hosts"), s.known())
				ssh := program(t, "ssh")
				from, set = "ssh://127.0.0.1:"+s.port+sourcePath, func(cfg *git.Config) { cfg.SSH = ssh }
			}
			info, err := w.hostAdapter(t, set).Tag(t.Context(), from, "1.0.0")
			saysTheRelease(t, info, err, commit)

			blob := strings.TrimSpace(story(t, w.home, w.src, "rev-parse", "v1.0.0:rules.yaml"))
			if err := os.Remove(filepath.Join(w.src, ".git", "objects", blob[:2], blob[2:])); err != nil {
				t.Fatal(err)
			}
			info, err = w.hostAdapter(t, set).Tag(t.Context(), from, "1.0.0")
			if tt.alone {
				saysTheRelease(t, info, err, commit)
			} else if err == nil {
				t.Errorf("Tag of a source that lost a file and sends the whole tag = %+v; want an error", info)
			}
		})
	}
}

// TestATagsMessageOfALightweightTagAndAFolder: a lightweight tag answers its
// commit alone; a versions folder answers Folder alone, for a version it
// holds, and runs no git; a version it does not hold is an error.
func TestATagsMessageOfALightweightTagAndAFolder(t *testing.T) {
	t.Parallel()
	w, commit := tagged(t)
	story(t, w.home, w.src, "tag", "v1.1.0")
	g := w.adapter(t)
	if info, err := g.Tag(t.Context(), w.src, "1.1.0"); err != nil || info != (model.TagInfo{Commit: commit}) {
		t.Errorf("Tag of a lightweight tag = %+v, %v; want the commit %s alone", info, err, commit)
	}
	folder := filepath.Join(w.base, "versions")
	mkdir(t, folder)
	mkdir(t, filepath.Join(folder, "1.0.0"))
	g = w.adapter(t)
	if info, err := g.Tag(t.Context(), folder, "1.0.0"); err != nil || info != (model.TagInfo{Folder: true}) {
		t.Errorf("Tag of a versions folder = %+v, %v; want Folder alone", info, err)
	}
	if info, err := g.Tag(t.Context(), folder, "2.0.0"); err == nil || info != (model.TagInfo{}) {
		t.Errorf("Tag of a version the folder does not hold = %+v, %v; want an error", info, err)
	}
	if len(g.Ran()) != 0 {
		t.Errorf("a versions folder ran git: %s", git.Shown(g.Ran()))
	}
}
