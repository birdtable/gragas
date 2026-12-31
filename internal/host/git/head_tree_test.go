package git_test

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
)

// standsAt makes a repository of two commits, the second with files beside a .gitignore of *.log, and answers its home,
// its root and what HeadTree is to answer of it.
func standsAt(t *testing.T, files map[string]string) (home string, root model.Root, want model.HeadTree) {
	t.Helper()
	home, root = fixture(t, nil)
	dir := string(root)
	for _, text := range []string{"first\n", "second\n"} {
		all := map[string]string{".gitignore": "*.log\n", "a.txt": text}
		maps.Copy(all, files)
		write(t, dir, all)
		story(t, home, dir, "add", "-A", ".")
		story(t, home, dir, "commit", "-q", "--no-verify", "-m", "one")
	}
	return home, root, model.HeadTree{
		Commit: story(t, home, dir, "rev-parse", "HEAD"), Tree: story(t, home, dir, "rev-parse", "HEAD^{tree}"), Untracked: []string{},
	}
}

// TestHeadTreeSaysWhatStandsBesideACommit: a clean work tree, and each thing that makes it another one.
//
// Risk: a recorded run judged as one of HEAD's tree, when the files beside it were others.
func TestHeadTreeSaysWhatStandsBesideACommit(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		put       map[string]string
		stage     bool
		changes   int
		untracked []string
	}{
		"nothing":                    {nil, false, 0, []string{}},
		"an ignored file":            {map[string]string{"run.log": "x"}, false, 0, []string{}},
		"a changed file":             {map[string]string{"a.txt": "third\n"}, false, 1, []string{}},
		"a staged file":              {map[string]string{"b.txt": "b\n"}, true, 1, []string{}},
		"untracked files in folders": {map[string]string{"z/y.txt": "y", ".gragas/runs/acme/run.json": "{}"}, false, 0, []string{".gragas/runs/acme/run.json", "z/y.txt"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			home, root, want := standsAt(t, nil)
			for p, text := range c.put {
				full := filepath.Join(string(root), filepath.FromSlash(p))
				if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if c.stage {
				story(t, home, string(root), "add", "-A", ".")
			}
			want.Changes, want.Untracked = c.changes, c.untracked
			if got, err := adapter(t, configtest.Git(t), home).HeadTree(t.Context(), root); err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("HeadTree = %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

// TestHeadTreeReadsTheCommitItselfAndNoReplacement: a local replacement of HEAD's commit changes no answer.
//
// Risk: a ref of one clone that answers another tree for the same commit.
func TestHeadTreeReadsTheCommitItselfAndNoReplacement(t *testing.T) {
	t.Parallel()
	home, root, want := standsAt(t, nil)
	story(t, home, string(root), "replace", "HEAD", "HEAD~1")
	if got, err := adapter(t, configtest.Git(t), home).HeadTree(t.Context(), root); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("HeadTree = %+v, %v; want %+v", got, err, want)
	}
}

// TestHeadTreeOfWhatIsNoWholeAnswerIsNotReady: a folder below the top, and a repository with no commit.
func TestHeadTreeOfWhatIsNoWholeAnswerIsNotReady(t *testing.T) {
	t.Parallel()
	home, _, sub := outerWithSub(t)
	got, err := adapter(t, configtest.Git(t), home).HeadTree(t.Context(), sub)
	if _, ok := errors.AsType[*git.NotReady](err); !ok || !reflect.DeepEqual(got, model.HeadTree{}) {
		t.Errorf("below the top: %+v, %v; want not ready and no answer", got, err)
	}
	home, root := fixture(t, nil)
	if got, err := adapter(t, configtest.Git(t), home).HeadTree(t.Context(), root); err == nil || !reflect.DeepEqual(got, model.HeadTree{}) {
		t.Errorf("with no commit: %+v, %v; want an error and no answer", got, err)
	}
}

// TestHeadTreeRefusesAFilterOfTheRepositorysOwn: the setting is named, with the way out, and a filter of the account's
// is git's own to run.
//
// Risk: a program the repository names, run to compare its files.
func TestHeadTreeRefusesAFilterOfTheRepositorysOwn(t *testing.T) {
	t.Parallel()
	clean := strconv.Quote(configtest.Git(t)) + " stripspace --comment-lines"
	home, root, want := standsAt(t, map[string]string{".gitattributes": "b.txt filter=mark\n", "b.txt": "# b\n"})
	g := adapter(t, configtest.Git(t), home)

	// The account's filter makes the committed bytes of these, so git counts no
	// change. The index is given the new size, or git would say "changed" by the
	// size alone, and the file a time of the past, so that git has to read it.
	story(t, home, string(root), "config", "--global", "filter.mark.clean", clean)
	b := filepath.Join(string(root), "b.txt")
	if err := os.WriteFile(b, []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	story(t, home, string(root), "add", "b.txt")
	past := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := os.Chtimes(b, past, past); err != nil {
		t.Fatal(err)
	}
	if got, err := g.HeadTree(t.Context(), root); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("with the account's filter: %+v, %v; want %+v", got, err, want)
	}
	// the same tree under an account with no such filter is changed
	changed := want
	changed.Changes = 1
	if got, err := adapter(t, configtest.Git(t), testenv.TempDir(t)).HeadTree(t.Context(), root); err != nil || !reflect.DeepEqual(got, changed) {
		t.Errorf("without the account's filter: %+v, %v; want %+v", got, err, changed)
	}

	story(t, home, string(root), "config", "filter.mark.clean", clean)
	got, err := g.HeadTree(t.Context(), root)
	nr, ok := errors.AsType[*git.NotReady](err)
	if !ok || !strings.Contains(nr.Observed(), "filter.mark.clean") || !reflect.DeepEqual(got, model.HeadTree{}) {
		t.Errorf("with the repository's own: %+v, %v; want not ready, naming filter.mark.clean, and no answer", got, err)
	}
}

// TestHeadTreeOfAHeadThatMovedIsNotReady: HEAD names another commit after the files were listed.
//
// Risk: one commit's tree answered with what stood beside another.
func TestHeadTreeOfAHeadThatMovedIsNotReady(t *testing.T) {
	t.Parallel()
	home, root, _ := standsAt(t, nil)
	real, dir := configtest.Git(t), testenv.TempDir(t)
	older := story(t, home, string(root), "rev-parse", "HEAD~1")
	moved := git.StandIn(t, dir,
		git.Rule{Has: []string{" --others "}, Answer: git.Answer{Mark: filepath.Join(string(root), "moved.log"), Run: real}},
		git.Rule{Has: []string{" HEAD^{commit} "}, If: "moved.log", Answer: git.Answer{Out: older + "\n"}},
		git.Always(git.Answer{Run: real}))
	got, err := adapter(t, moved, home).HeadTree(t.Context(), root)
	nr, ok := errors.AsType[*git.NotReady](err)
	if !ok || !strings.Contains(nr.Observed(), "HEAD moved") || !reflect.DeepEqual(got, model.HeadTree{}) {
		t.Errorf("got %+v, %v; want not ready, since HEAD moved, and no answer", got, err)
	}
}

// TestHeadTreeCountsAConflict: a merge that stopped on a conflict is no clean tree.
//
// Risk: a run made in the middle of a merge, taken for one of HEAD's tree.
func TestHeadTreeCountsAConflict(t *testing.T) {
	t.Parallel()
	home, root, _ := standsAt(t, nil)
	dir := string(root)
	ours := story(t, home, dir, "rev-parse", "HEAD")
	story(t, home, dir, "checkout", "-q", "--detach", "HEAD~1")
	write(t, dir, map[string]string{"a.txt": "other\n"})
	story(t, home, dir, "commit", "-q", "--no-verify", "-a", "-m", "two")
	theirs := story(t, home, dir, "rev-parse", "HEAD")
	story(t, home, dir, "checkout", "-q", "--detach", ours)
	if _, _, err := storyTry(t, home, dir, "", "merge", "-q", theirs); err == nil {
		t.Fatal("the merge did not stop on a conflict")
	}
	got, err := adapter(t, configtest.Git(t), home).HeadTree(t.Context(), root)
	if err != nil || got.Changes == 0 || got.Commit != ours {
		t.Errorf("HeadTree = %+v, %v; want a change counted at %s", got, err, ours)
	}
}

// TestHeadTreeWithNoListOfUntrackedFilesIsNoAnswer: git fails to list them.
//
// Risk: a list that could not be made, read as nothing untracked.
func TestHeadTreeWithNoListOfUntrackedFilesIsNoAnswer(t *testing.T) {
	t.Parallel()
	home, root, _ := standsAt(t, nil)
	failing := git.StandIn(t, testenv.TempDir(t),
		git.Rule{Has: []string{" --others "}, Answer: git.Answer{Err: "fatal: no\n", Code: 128}},
		git.Always(git.Answer{Run: configtest.Git(t)}))
	if got, err := adapter(t, failing, home).HeadTree(t.Context(), root); err == nil || !reflect.DeepEqual(got, model.HeadTree{}) {
		t.Errorf("got %+v, %v; want an error and no answer", got, err)
	}
}
