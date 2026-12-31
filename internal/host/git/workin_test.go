package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/proc"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// workFolder is the work folder p lies in, or "".
func workFolder(p string) string {
	for ; p != filepath.Dir(p); p = filepath.Dir(p) {
		if strings.HasPrefix(filepath.Base(p), ".gragas-") {
			return p
		}
	}
	return ""
}

// indexOf is the index the environment of r names, or "".
func indexOf(r git.Ran) string {
	for _, kv := range r.Env {
		if p, ok := strings.CutPrefix(kv, "GIT_INDEX_FILE="); ok {
			return p
		}
	}
	return ""
}

// isGone fails t unless folder, a run's work folder, is no longer there.
func isGone(t *testing.T, folder string) {
	t.Helper()
	if _, err := os.Lstat(folder); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the work folder %s is still there: %v", folder, err)
	}
}

// tempAt sets this process's temp folder to a new folder named name, and
// answers the folder that is made in.
func tempAt(t *testing.T, name string) string {
	t.Helper()
	dir := resolved(t, filestest.Private(t))
	tempIn(t, dir, name)
	return dir
}

// tempIn sets this process's temp folder to a new folder named name in dir.
func tempIn(t *testing.T, dir, name string) {
	t.Helper()
	for _, kv := range proc.HomeEnv(filepath.Join(dir, name)) {
		k, v, _ := strings.Cut(kv, "=")
		t.Setenv(k, v)
	}
	if err := os.MkdirAll(os.TempDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(os.TempDir(), dir) {
		t.Fatalf("the temp folder is %s, not below %s", os.TempDir(), dir)
	}
}

// TestTheMatchAndTheTreeRunInAWorkFolder: each run of a match, and each index
// a folder's tree is written into, lies in a work folder of gragas's, which is
// gone when the call returns. Planted failures: gitrun's own runner used in
// place of the one in the work folder; the work folder not removed.
func TestTheMatchAndTheTreeRunInAWorkFolder(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	t.Run("the match", func(t *testing.T) {
		t.Parallel()
		g := w.adapter(t)
		if _, err := g.Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), true); err != nil {
			t.Fatal(err)
		}
		matches := 0
		for _, r := range g.Ran() {
			if !strings.HasPrefix(r.Verb, "match") {
				continue
			}
			matches++
			folder := workFolder(r.Dir)
			if folder == "" {
				t.Fatalf("%s ran in %s, in no work folder", r.Verb, r.Dir)
			}
			isGone(t, folder)
		}
		if matches == 0 {
			t.Fatalf("no run of a match: %s", git.Shown(g.Ran()))
		}
	})
	t.Run("the tree", func(t *testing.T) {
		t.Parallel()
		g := w.adapter(t)
		if _, err := g.TagFolder(t.Context(), w.root, folderOf(t, releaseFiles()), "v1.0.0", "release"); err != nil {
			t.Fatal(err)
		}
		indexes := 0
		for _, r := range g.Ran() {
			index := indexOf(r)
			if index == "" {
				continue
			}
			indexes++
			folder := workFolder(index)
			if folder == "" {
				t.Fatalf("%s wrote the index %s, in no work folder", r.Verb, index)
			}
			isGone(t, folder)
		}
		if indexes == 0 {
			t.Fatalf("no run wrote an index of its own: %s", git.Shown(g.Ran()))
		}
	})
}

// TestATempFolderThatPartsAListIsRefusedInPlainWords: with a temp folder whose
// path holds the character that parts a list of paths, a match and a tagged
// folder are not ready, the words name the temp folder and the way out, and no
// tag is made and no work folder left. It sets the temp folder, so it cannot
// be parallel. Planted failure: gitrun's own error handed on.
func TestATempFolderThatPartsAListIsRefusedInPlainWords(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	folder := folderOf(t, releaseFiles())
	g := w.adapter(t)
	dir := tempAt(t, "a"+string(os.PathListSeparator)+"b")
	_, matched := g.Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), false)
	_, tagged := g.TagFolder(t.Context(), w.root, folder, "v1.0.0", "release")
	for name, err := range map[string]error{"Excluded": matched, "TagFolder": tagged} {
		not, ok := errors.AsType[*git.NotReady](err)
		if !ok {
			t.Errorf("%s = %v; want not ready", name, err)
			continue
		}
		const seen, fix = "the path of the temp folder holds", "set the temp folder (TMPDIR, or TMP on Windows)"
		if !strings.Contains(not.Observed(), seen) || !strings.Contains(not.Hint(), fix) {
			t.Errorf("%s says %q, and to do %q; want %q in the first and %q in the second",
				name, not.Observed(), not.Hint(), seen, fix)
		}
	}
	if got := story(t, w.home, string(w.root), "tag", "-l"); got != "" {
		t.Errorf("the tags are %q, want none", got)
	}
	if left := foldersNamed(t, dir, ".gragas-"); len(left) != 0 {
		t.Errorf("the refusals left %q", left)
	}
}

// TestATempFolderInTheRepositoryIsRefusedWithItsWayOut: with the temp folder
// inside the repository, a match and a tagged folder are not ready, in words
// that name the temp folder and the work tree, with the trust walk's fix as the
// step to take, and no tag is made. It sets the temp folder, so it cannot be
// parallel. Planted failures: treeOf hands runnerIn no folder to stay apart
// from; tempRefused left out of runnerIn (a failure, whose words leave the fix
// out).
func TestATempFolderInTheRepositoryIsRefusedWithItsWayOut(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	folder := folderOf(t, releaseFiles())
	g := w.adapter(t)
	tempIn(t, filepath.FromSlash(string(w.root)), "tmp")
	_, matched := g.Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), false)
	_, tagged := g.TagFolder(t.Context(), w.root, folder, "v1.0.0", "release")
	for name, err := range map[string]error{"Excluded": matched, "TagFolder": tagged} {
		not, ok := errors.AsType[*git.NotReady](err)
		if !ok {
			t.Errorf("%s = %v; want not ready", name, err)
			continue
		}
		const seen = "the temp folder is, or is inside, or holds, the work tree"
		fix := []string{"set the temp folder (TMPDIR, or TMP on Windows) to a folder outside the work tree " + hosttrust.Quote(filepath.FromSlash(string(w.root)))}
		if name == "TagFolder" {
			fix[0] += " and the release folder " + hosttrust.Quote(folder)
		}
		if !strings.Contains(not.Observed(), seen) || !slices.Equal(not.Steps(), fix) {
			t.Errorf("%s says %q, with the steps %q; want %q in the first, and the steps %q",
				name, not.Observed(), not.Steps(), seen, fix)
		}
	}
	if got := story(t, w.home, string(w.root), "tag", "-l"); got != "" {
		t.Errorf("the tags are %q, want none", got)
	}
}

// TestATempFolderInTheReleaseFolderIsRefused: with the temp folder inside the
// release folder, which lies outside the repository, a tagged folder is not
// ready, in words that name the temp folder, and no tag is made. It sets the
// temp folder, so it cannot be parallel. Planted failure: treeOf hands runnerIn
// the repository alone to stay apart from.
func TestATempFolderInTheReleaseFolderIsRefused(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	folder := resolved(t, filestest.Private(t))
	write(t, folder, releaseFiles())
	g := w.adapter(t)
	tempIn(t, folder, "tmp")
	_, err := g.TagFolder(t.Context(), w.root, folder, "v1.0.0", "release")
	const seen = "the temp folder is, or is inside, or holds,"
	if not, ok := errors.AsType[*git.NotReady](err); !ok {
		t.Errorf("TagFolder = %v; want not ready", err)
	} else if !strings.Contains(not.Observed(), seen) {
		t.Errorf("TagFolder says %q; want %q in it", not.Observed(), seen)
	}
	if got := story(t, w.home, string(w.root), "tag", "-l"); got != "" {
		t.Errorf("the tags are %q, want none", got)
	}
}

// TestATempFolderRefusedWithNoFixSaysToSetAnother: a file where gragas's own
// folder of the temp folder goes is refused by the trust walk with no fix, so
// the match is not ready, says what is there, and its step is to set another
// temp folder. It sets the temp folder, so it cannot be parallel. Planted
// failure: tempRefused's step for a refusal with no fix left out, so that
// model.NewRefusal takes none.
func TestATempFolderRefusedWithNoFixSaysToSetAnother(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	g := w.adapter(t)
	dir := tempAt(t, "tmp")
	match := func() error {
		_, err := g.Excluded(t.Context(), w.root, "", []byte("rules.yaml\n"), false)
		return err
	}
	if err := match(); err != nil {
		t.Fatal(err)
	}
	own := foldersNamed(t, dir, "gragas-work")
	if len(own) != 1 {
		t.Fatalf("gragas's own folders of the temp folder are %q, want one", own)
	}
	if err := os.Rename(own[0], filepath.Join(dir, "moved")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, own[0], "a file\n")
	err := match()
	not, ok := errors.AsType[*git.NotReady](err)
	if !ok {
		t.Fatalf("Excluded with a file at %s = %v; want not ready", own[0], err)
	}
	fix := []string{"set the temp folder (TMPDIR, or TMP on Windows) to a folder of your own"}
	if !strings.Contains(not.Observed(), "is a regular file, not a folder") || !slices.Equal(not.Steps(), fix) {
		t.Errorf("Excluded with a file at %s says %q, with the steps %q; want what is there, and the steps %q",
			own[0], not.Observed(), not.Steps(), fix)
	}
}

// foldersNamed is each folder below dir whose name starts with prefix.
func foldersNamed(t *testing.T, dir, prefix string) []string {
	t.Helper()
	var out []string
	for _, e := range repotest.ListOrNone(t, dir, "") {
		if e.Dir && strings.HasPrefix(path.Base(e.Path), prefix) {
			out = append(out, filepath.Join(dir, filepath.FromSlash(e.Path)))
		}
	}
	return out
}

// tagAndBeKilled is the mode of the helper that is killed while it writes a
// folder's tree.
const tagAndBeKilled = "tag-and-be-killed"

// killsItself is the line the helper prints just before the kill, and tagEnded
// begins what it says when TagFolder returned: a child that was killed printed
// the first and not the second. A code cannot tell the two apart, as Windows
// gives a killed process the code 1.
const (
	killsItself = "the tagging run kills itself now"
	tagEnded    = "TagFolder = "
)

// TestTheHelperRunsOnlyWhenRerun is a second gragas, run only as a child of
// configtest.Rerun: it tags a folder, and once git has read the copies of the
// folder's files it is ended by the system's kill, which nothing catches. No
// git runs then. In a run of the tests it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	args, ok := configtest.Helper()
	if !ok {
		return
	}
	if len(args) != 5 || args[0] != tagAndBeKilled {
		t.Fatalf("the helper was given %q", args)
	}
	dir, home, root, folder := args[1], args[2], args[3], args[4]
	tempIn(t, dir, "tmp")
	g := git.AfterEachRun(t, adapter(t, configtest.Git(t), home), func(verb string) {
		if verb != "tree-blobs" {
			return
		}
		self, err := os.FindProcess(os.Getpid())
		if err != nil {
			t.Error(err)
			return
		}
		if _, err := os.Stdout.WriteString(killsItself + "\n"); err != nil {
			t.Error(err)
			return
		}
		if err := self.Kill(); err != nil {
			t.Error(err)
			return
		}
		<-t.Context().Done() // the kill ends the process here
	})
	made, err := g.TagFolder(t.Context(), model.Root(root), folder, "v1.0.0", "release")
	t.Fatalf(tagEnded+"%+v, %v; want this process killed in it", made, err)
}

// TestWhatAKilledTagLeftIsTakenAwayByTheNext: a run killed while it writes a
// folder's tree leaves its copies of the folder's files in its work folder and
// makes no tag, and the next run takes them away and makes the tag. The killed
// run sets its temp folder itself, and this process sets the same one after it:
// a child is given a home only while HOME is the one the isolation made. It
// sets the temp folder, so it cannot be parallel. Planted failure: gitrun's own
// runner used for the tree, whose copies no run takes away.
func TestWhatAKilledTagLeftIsTakenAwayByTheNext(t *testing.T) {
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	root, folder := string(w.root), folderOf(t, releaseFiles())
	g := w.adapter(t)
	dir := resolved(t, filestest.Private(t))
	code, out, err := configtest.Rerun(t.Context(), tagAndBeKilled, dir, w.home, root, folder)
	if said := string(out); !strings.Contains(said, killsItself) || strings.Contains(said, tagEnded) {
		t.Fatalf("the tagging run was not killed: exit %d, %v\n%s", code, err, said)
	}
	tempIn(t, dir, "tmp")
	left := foldersNamed(t, dir, "gitrun-tree-")
	if len(left) != 1 || workFolder(left[0]) == "" {
		t.Fatalf("the killed run left the copies' folders %q; want one, in a work folder", left)
	}
	copies, err := os.ReadDir(left[0])
	if err != nil || !slices.ContainsFunc(copies, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), "blob") }) {
		t.Fatalf("the killed run's folder holds %v, %v; want the copies of the files", copies, err)
	}
	if got := story(t, w.home, root, "tag", "-l"); got != "" {
		t.Errorf("the killed run made the tags %q, want none", got)
	}
	if _, err := g.TagFolder(t.Context(), w.root, folder, "v1.0.0", "release"); err != nil {
		t.Fatal(err)
	}
	if left := foldersNamed(t, dir, ".gragas-"); len(left) != 0 {
		t.Errorf("after the next run %q are still there", left)
	}
}
