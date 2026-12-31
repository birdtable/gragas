package git_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// releaseFiles is a release folder as the step tags it: a bundle, a nested
// rule file and a file whose bytes a conversion would change.
func releaseFiles() map[string]string {
	return map[string]string{
		"bundle.json":       "{\"contract\": \"3.0\"}\n",
		"rules/std/a.yaml":  "id: std.a\n",
		"notes/crlf.txt":    "one\r\ntwo\r\n",
		"proof/grid.json":   "{}\n",
		"plugins/x/run.txt": "x\n",
	}
}

// failingHooks installs, in the repository whose git folder is gitDir, every
// hook a commit, a tag, an index write, a ref update or a push can run, each
// writing its name to the mark it answers and then failing. The mark is
// proved writable first, so a test that finds none is not vacuous.
func failingHooks(t *testing.T, gitDir string) string {
	t.Helper()
	mark := filepath.Join(testenv.TempDir(t), "hook-ran")
	hooks := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit",
		"reference-transaction", "post-index-change", "post-checkout", "pre-push", "pre-auto-gc", "post-rewrite"} {
		fake.Program(t, hooks, h, fake.AppendFile(mark, h+"\n"), fake.Exit(1))
	}
	if err := runs(t, filepath.Join(hooks, "reference-transaction")); err == nil {
		t.Fatal("the planted hook did not fail as planned")
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("the planted hook left no mark: %v", err)
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	return mark
}

// repoState is everything of the repository at dir a tag step must leave as
// it was, but the tags: every ref but refs/tags/ with its object, HEAD as a
// name and as a commit, the index's bytes, the work tree's status and the
// remote's own refs. A tag step that writes any of it moves the state.
func repoState(t *testing.T, home, dir, remote string) string {
	t.Helper()
	index, err := os.ReadFile(filepath.Join(dir, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for l := range strings.SplitSeq(story(t, home, dir, "for-each-ref", "--format=%(refname) %(objectname)"), "\n") {
		if !strings.HasPrefix(l, "refs/tags/") {
			refs = append(refs, l)
		}
	}
	return strings.Join([]string{
		"refs: " + strings.Join(refs, ";"),
		"HEAD: " + story(t, home, dir, "symbolic-ref", "HEAD") + " " + story(t, home, dir, "rev-parse", "HEAD"),
		"index: " + string(index),
		"status: " + story(t, home, dir, "status", "--porcelain=v1", "--untracked-files=all"),
		"remote: " + story(t, home, remote, "for-each-ref", "--format=%(refname) %(objectname)"),
	}, "\n")
}

// TestATaggedFolderIsOneCommitAndOneTagAndNothingElse: over a repository
// with a remote, a failing hook of every kind installed and the config
// asking for every tag and commit signed, TagFolder makes the tag v1.0.0,
// annotated and unsigned, on one commit whose tree holds exactly the
// folder's files at their bytes, whose one parent is HEAD's commit and
// whose message is the tag's; every branch, HEAD, the index, the work tree
// and the remote are as they were, and no hook ran. Planted failures: the
// commit made on no parent; TagFolder's tree taken from HEAD in place of
// the folder; a hook run (the update-ref of the tag given the repository's
// hooks); the commit made by a verb that moves HEAD.
func TestATaggedFolderIsOneCommitAndOneTagAndNothingElse(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	dir := string(w.root)
	story(t, w.home, dir, "remote", "add", "origin", w.src)
	story(t, w.home, dir, "fetch", "-q", "--no-tags", "origin")
	for _, kv := range [][2]string{{"tag.gpgSign", "true"}, {"commit.gpgSign", "true"}, {"tag.forceSignAnnotated", "true"}} {
		story(t, w.home, dir, "config", "--local", kv[0], kv[1])
	}
	writeFile(t, filepath.Join(dir, "rules.yaml"), "changed, not staged\n")
	head := story(t, w.home, dir, "rev-parse", "HEAD")
	before := repoState(t, w.home, dir, w.src)
	mark := failingHooks(t, filepath.Join(dir, ".git"))
	files := releaseFiles()
	folder := folderOf(t, files)
	const message = "release example 1.0.0\n\nfingerprint: t2:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n"

	made, err := w.adapter(t).TagFolder(t.Context(), w.root, folder, "v1.0.0", message)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(mark); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a hook ran: %q, %v", b, err)
	}
	if after := repoState(t, w.home, dir, w.src); after != before {
		t.Errorf("the repository moved:\nbefore %s\nafter  %s", before, after)
	}
	if got := story(t, w.home, dir, "tag", "-l"); got != "v1.0.0" {
		t.Errorf("the tags are %q, want v1.0.0 alone", got)
	}
	if got := story(t, w.home, dir, "cat-file", "-t", "v1.0.0"); got != "tag" {
		t.Errorf("v1.0.0 is a %s, want an annotated tag", got)
	}
	tag := story(t, w.home, dir, "cat-file", "tag", "v1.0.0")
	// story trims what git prints, so the message is looked for trimmed
	body := strings.TrimSpace(message)
	if !strings.Contains(tag, "object "+made.Commit+"\ntype commit\ntag v1.0.0\n") || !strings.HasSuffix(tag, "\n\n"+body) || strings.Contains(tag, "-----BEGIN") {
		t.Errorf("the tag object is %q; want the commit %s, the message and no signature", tag, made.Commit)
	}
	if got := story(t, w.home, dir, "rev-parse", "v1.0.0"); got != made.Object {
		t.Errorf("v1.0.0 names %s, TagFolder answered %s", got, made.Object)
	}
	commit := story(t, w.home, dir, "cat-file", "commit", made.Commit)
	who := contracttest.FixtureWho()
	for _, want := range []string{"tree " + made.Tree + "\n", "parent " + head + "\n", "author " + who.Name + " <" + who.Email + ">", "\n\n" + body} {
		if !strings.Contains(commit, want) {
			t.Errorf("the commit is %q; want %q in it", commit, want)
		}
	}
	if strings.Count(commit, "\nparent ") != 1 || strings.Contains(commit, "gpgsig") {
		t.Errorf("the commit is %q; want one parent and no signature", commit)
	}
	if made.Parent != head || made.Tag != "v1.0.0" {
		t.Errorf("TagFolder answered %+v; want the tag v1.0.0 on HEAD %s", made, head)
	}
	if got := story(t, w.home, dir, "rev-parse", "v1.0.0^{tree}"); got != made.Tree {
		t.Errorf("the tag's tree is %s, TagFolder answered %s", got, made.Tree)
	}
	listed := strings.Split(story(t, w.home, dir, "ls-tree", "-r", "--name-only", "v1.0.0"), "\n")
	want := slices.Sorted(func(yield func(string) bool) {
		for p := range files {
			if !yield(p) {
				return
			}
		}
	})
	if !slices.Equal(listed, want) {
		t.Errorf("the tag's tree lists %q; want the folder's files %q", listed, want)
	}
	for p, c := range files {
		got, _, err := storyTry(t, w.home, dir, "", "cat-file", "blob", "v1.0.0:"+p)
		// story trims the output, so the bytes are compared trimmed alike
		if err != nil || got != strings.TrimSpace(c) {
			t.Errorf("the tag's %s holds %q, %v; want the folder's bytes %q", p, got, err, c)
		}
	}
	if got := story(t, w.home, dir, "cat-file", "-s", "v1.0.0:notes/crlf.txt"); got != "10" {
		t.Errorf("the tag's notes/crlf.txt is %s bytes, want the folder's 10, no line ending converted", got)
	}
}

// TestAFolderTaggedInARepositoryWithNoCommitHasNoParent: in a repository
// whose HEAD names no commit yet, the commit has no parent, and HEAD still
// names no commit. Planted failure: the missing HEAD answered as an error.
func TestAFolderTaggedInARepositoryWithNoCommitHasNoParent(t *testing.T) {
	t.Parallel()
	who := contracttest.FixtureWho()
	home, root := fixture(t, &who)
	dir := resolved(t, string(root))
	g := adapter(t, configtest.Git(t), home)
	made, err := g.TagFolder(t.Context(), model.Root(dir), folderOf(t, releaseFiles()), "v1.0.0", "release example 1.0.0\n")
	if err != nil {
		t.Fatal(err)
	}
	if made.Parent != "" {
		t.Errorf("TagFolder answered the parent %q; want none", made.Parent)
	}
	if commit := story(t, home, dir, "cat-file", "commit", made.Commit); strings.Contains(commit, "\nparent ") {
		t.Errorf("the commit is %q; want no parent", commit)
	}
	if _, _, err := storyTry(t, home, dir, "", "rev-parse", "--verify", "-q", "HEAD"); err == nil {
		t.Error("HEAD names a commit after the tag; want none, as before")
	}
}

// TestAFolderTheTreeLacksAFileOfIsNotTagged: git leaves a path it does not
// take out of an index with exit 0, so the tree it writes can lack a file of
// the folder. Here the file is put in the folder after git has read the
// others, so the tree lacks it on every system. TagFolder is an error that
// names it, and makes no commit and no tag. Planted failure: treeOf answers the tree without asking holdsAll.
func TestAFolderTheTreeLacksAFileOfIsNotTagged(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	dir := string(w.root)
	head := story(t, w.home, dir, "rev-parse", "HEAD")
	folder := folderOf(t, releaseFiles())
	var verbs []string
	g := git.AfterEachRun(t, w.adapter(t), func(verb string) {
		verbs = append(verbs, verb)
		if verb == "tree-blobs" {
			writeFile(t, filepath.Join(folder, "rules", "std", "left-out.yaml"), "id: std.left-out\n")
		}
	})
	made, err := g.TagFolder(t.Context(), w.root, folder, "v1.0.0", "release")
	if err == nil || !strings.Contains(err.Error(), "lacks 1 of its files") || !strings.Contains(err.Error(), `"rules/std/left-out.yaml"`) {
		t.Errorf("TagFolder = %+v, %v; want an error that names rules/std/left-out.yaml", made, err)
	}
	if !slices.Contains(verbs, "tree-blobs") {
		t.Fatalf("git ran %q; want tree-blobs among them, or no file was left out", verbs)
	}
	if got := story(t, w.home, dir, "tag", "-l"); got != "" {
		t.Errorf("the tags are %q, want none", got)
	}
	if got := story(t, w.home, dir, "rev-parse", "HEAD"); got != head {
		t.Errorf("HEAD moved from %s to %s", head, got)
	}
	if got := story(t, w.home, dir, "cat-file", "--batch-all-objects", "--batch-check=%(objecttype)"); strings.Count(got, "commit") != 1 {
		t.Errorf("the objects are %q; want the first commit alone", got)
	}
}

// TestATagFolderRefusalMakesNothing: each of these is an error that writes
// no object and no ref: a name that is no tag's, a folder that is relative
// or not clean, an empty message or one holding a control character, a tag
// of the name already there (an error matching fs.ErrExist, the tag not
// moved), and no identity set (naming what is missing). Planted failures:
// each check taken out in turn; the identity read after the tree is
// written; the existing tag found only by MakeTag, after the commit.
func TestATagFolderRefusalMakesNothing(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, tag, folder, message string
		noIdentity                 bool
		kind                       func(error) bool
		says                       string
	}{
		{name: "HEAD as a name", tag: "HEAD"},
		{name: "a ref as a name", tag: "refs/heads/v2"},
		{name: "an option as a name", tag: "-f"},
		{name: "a relative folder", folder: "out/1.0.0"},
		{name: "a folder not clean", folder: "/out/../out/1.0.0"},
		{name: "an empty message", message: "-"},
		{name: "an escape in the message", message: "\x1b[2Jgone"},
		{name: "a tag already there", tag: "v1", kind: func(err error) bool { return errors.Is(err, fs.ErrExist) }},
		{name: "no identity", noIdentity: true, says: "user.name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			dir := string(w.root)
			story(t, w.home, dir, "tag", "-a", "-m", "v1", "v1")
			v1 := story(t, w.home, dir, "rev-parse", "v1")
			if c.noIdentity {
				story(t, w.home, dir, "config", "--local", "--unset", "user.name")
				story(t, w.home, dir, "config", "--local", "--unset", "user.email")
			}
			objects := story(t, w.home, dir, "count-objects", "-v")
			folder := folderOf(t, releaseFiles())
			if c.folder != "" {
				folder = c.folder
			}
			message := "release"
			switch c.message {
			case "":
			case "-":
				message = ""
			default:
				message = c.message
			}
			tag := "v2"
			if c.tag != "" {
				tag = c.tag
			}
			made, err := w.adapter(t).TagFolder(t.Context(), w.root, folder, tag, message)
			if err == nil || c.kind != nil && !c.kind(err) {
				t.Fatalf("TagFolder = %+v, %v; want an error of its kind", made, err)
			}
			if c.says != "" && !strings.Contains(err.Error(), c.says) {
				t.Errorf("TagFolder: %v; want it to name %s", err, c.says)
			}
			if c.noIdentity && !isNotReady(err) {
				t.Errorf("TagFolder with no identity: %v; want not ready", err)
			}
			if got := story(t, w.home, dir, "tag", "-l"); got != "v1" {
				t.Errorf("the tags are %q, want v1 alone", got)
			}
			if got := story(t, w.home, dir, "rev-parse", "v1"); got != v1 {
				t.Errorf("v1 moved to %s", got)
			}
			if got := story(t, w.home, dir, "count-objects", "-v"); got != objects {
				t.Errorf("the refusal wrote objects:\nbefore %s\nafter  %s", objects, got)
			}
		})
	}
}
