package journeys

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// gitObject is a git object's full name, which a commit's time and author
// make new on each run.
var gitObject = regexp.MustCompile(`\b[0-9a-f]{40}\b`)

// tagShown is a release tag run as its golden holds it: releaseShown's, with
// the commit's object name masked. The run names the repository and the
// folder by the paths they open at, links followed, so dir's own form with
// its links followed is masked as dir is.
func tagShown(t *testing.T, args []string, r result, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	r.stdout, r.stderr = strings.ReplaceAll(r.stdout, real, dir), strings.ReplaceAll(r.stderr, real, dir)
	return gitObject.ReplaceAllString(releaseShown(args, r, dir), "<object>")
}

// failingHooks installs, in repo's own hooks folder, every hook a ref
// written, a commit made or a push started would run, each failing and
// writing its name to mark, and proves the hooks live: a plain git tag
// through them fails and leaves the mark, which is then cleared. A journey
// that sees no mark after gragas ran knows the hooks could fire, and did not.
func failingHooks(t *testing.T, repo, mark string, env map[string]string) {
	t.Helper()
	folder := filepath.Join(repo, ".git", "hooks")
	hooks := []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "reference-transaction", "pre-push", "post-rewrite"}
	for _, h := range hooks {
		fake.Program(t, folder, h, fake.AppendFile(mark, h+"\n"), fake.Exit(1))
	}
	if out, errOut, code, err := configtest.GitRun(t, repo, gitEnv(env), "tag", "-a", "-m", "a tag the hooks refuse", "hooked"); err == nil && code == 0 {
		t.Fatalf("a plain git tag through the failing hooks was made: %s", append(out, errOut...))
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("a plain git tag left no hook's mark, so the hooks are not live: %v", err)
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
}

// repoState is what a tag run must leave as it was, apart from the one tag:
// every ref and where it points, HEAD, and the work tree's status.
func repoState(t *testing.T, repo string, env map[string]string) (refs map[string]string, head, status string) {
	t.Helper()
	refs = map[string]string{}
	for line := range strings.Lines(gitIn(t, repo, env, "for-each-ref", "--format=%(refname) %(objectname)")) {
		name, sum, _ := strings.Cut(strings.TrimSpace(line), " ")
		refs[name] = sum
	}
	return refs, gitIn(t, repo, env, "symbolic-ref", "HEAD") + gitIn(t, repo, env, "rev-parse", "HEAD"),
		gitIn(t, repo, env, "status", "--porcelain", "--untracked-files=all")
}

// folderFiles is every file below dir, by its slash path, with its bytes.
func folderFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		files[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// TestAReleaseFolderIsTaggedOnceWithNoHookAndInitPinsTheTag: a release
// written by release --apply, outside the rulebook, is tagged in the
// rulebook's repository. Without --apply the run changes nothing and ends
// on the line to apply it. With no identity it is not ready and names what
// is missing. With --apply it makes the one tag v<version>, on one commit
// whose tree is the folder, its message stating the fingerprint taken
// again of the folder; no hook fires, though every one is installed to
// fail, and the work tree, HEAD, branches and remote are as they were. A
// second run is refused and moves nothing. Once the owner has the tag in
// the source, gragas init pins it. Risk: a tag run that commits on a
// branch, runs a hook, pushes, moves a tag, or states a fingerprint that
// is not the folder's, so a pin later trusts the wrong bytes.
func TestAReleaseFolderIsTaggedOnceWithNoHookAndInitPinsTheTag(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	env["COLUMNS"] = "80"
	shortFolders(t, env)
	dir := t.TempDir()
	book := filepath.Join(dir, "book")
	put(t, book, releasable(t))
	gitIn(t, book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, env)
	source := filepath.Join(t.TempDir(), "book.git")
	gitIn(t, book, env, "clone", "-q", "--bare", book, source)
	gittest.SetConfig(t, source, "gc.auto", "0")
	gittest.SetConfig(t, source, "maintenance.auto", "false")
	gitIn(t, book, env, "remote", "add", "origin", source)
	mark := filepath.Join(dir, "hook-fired")
	failingHooks(t, book, mark, env)

	put(t, filepath.Join(dir, "owner"), map[string]string{"rulebook.pkg": "the owner's package\n"})
	out := filepath.Join(dir, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	r := run(t, book, env, "release", "--releases", out, "--package", filepath.Join(dir, "owner", "rulebook.pkg"), "--apply")
	ends(t, "release --apply", r, 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	files := folderFiles(t, folder)
	var bundle struct {
		Identity struct{ Name, Version string }
	}
	if err := json.Unmarshal([]byte(files["bundle.json"]), &bundle); err != nil || bundle.Identity.Name == "" {
		t.Fatalf("the release's bundle.json names no release: %v", err)
	}
	name, version, tag := bundle.Identity.Name, bundle.Identity.Version, "v"+bundle.Identity.Version
	fingerprint := fingerprintOf(t, files)

	refs, head, status := repoState(t, book, env)
	remote := gitIn(t, source, env, "for-each-ref", "--format=%(refname) %(objectname)")

	plan := []string{"release", "tag", folder}
	r = run(t, book, env, plan...)
	uitest.Golden(t, "release-tag-plan-80", tagShown(t, plan, r, dir))
	ends(t, "release tag without --apply", r, 6, tag+", annotated", "fingerprint: "+fingerprint, "nothing was changed")
	if applies := "gragas release tag " + folder + " --apply"; !strings.HasSuffix(flat(r.stdout), applies) {
		t.Errorf("the plan does not end on %q\n%s%s", applies, r.stdout, r.stderr)
	}
	if got, gotHead, gotStatus := repoState(t, book, env); !maps.Equal(got, refs) || gotHead != head || gotStatus != status {
		t.Fatalf("the plan changed the repository: refs %v, want %v", got, refs)
	}

	bare := maps.Clone(env)
	bare[homeKey] = filestest.Private(t)
	r = run(t, book, bare, "release", "tag", folder, "--apply")
	ends(t, "release tag with no identity", r, 4, "user.name and user.email")
	for _, step := range []string{`git config --global user.name "Your Name"`, "git config --global user.email you@example.com"} {
		if !slices.ContainsFunc(strings.Split(r.stdout+r.stderr, "\n"), func(l string) bool { return strings.TrimSpace(l) == step }) {
			t.Errorf("release tag with no identity: no line is %q alone:\n%s%s", step, r.stdout, r.stderr)
		}
	}
	if got, _, _ := repoState(t, book, env); !maps.Equal(got, refs) {
		t.Fatalf("a run with no identity changed the refs: %v, want %v", got, refs)
	}

	apply := []string{"release", "tag", folder, "--apply"}
	r = run(t, book, env, apply...)
	uitest.Golden(t, "release-tag-apply-80", tagShown(t, apply, r, dir))
	ends(t, "release tag --apply", r, 0, "done", tag)
	if b, err := os.ReadFile(mark); err == nil {
		t.Errorf("the tag run fired the hooks %q", b)
	}
	got, gotHead, gotStatus := repoState(t, book, env)
	made := got["refs/tags/"+tag]
	delete(got, "refs/tags/"+tag)
	if made == "" || !maps.Equal(got, refs) || gotHead != head || gotStatus != status {
		t.Errorf("after the tag, refs %v (tag %q), HEAD %q, status %q; want only the tag added", got, made, gotHead, gotStatus)
	}
	if now := gitIn(t, source, env, "for-each-ref", "--format=%(refname) %(objectname)"); now != remote {
		t.Errorf("the remote's refs moved:\n%s\nwant\n%s", now, remote)
	}
	if kind := strings.TrimSpace(gitIn(t, book, env, "cat-file", "-t", tag)); kind != "tag" {
		t.Errorf("%s is a %s; want an annotated tag", tag, kind)
	}
	message := gitIn(t, book, env, "tag", "-l", "--format=%(contents)", tag)
	if !strings.HasPrefix(message, "release "+name+" "+version+"\n") || !strings.Contains(message, "fingerprint: "+fingerprint+"\n") {
		t.Errorf("the tag states %q; want release %s %s and the fingerprint %s", message, name, version, fingerprint)
	}
	tree := map[string]string{}
	for line := range strings.Lines(gitIn(t, book, env, "ls-tree", "-r", tag+"^{tree}")) {
		meta, path, _ := strings.Cut(strings.TrimSpace(line), "\t")
		fields := strings.Fields(meta)
		tree[path] = fields[len(fields)-1]
	}
	if len(tree) != len(files) {
		t.Errorf("the tag's tree holds %d files; the folder %d", len(tree), len(files))
	}
	for path := range files {
		if sum := strings.TrimSpace(gitIn(t, book, env, "hash-object", filepath.Join(folder, filepath.FromSlash(path)))); tree[path] != sum {
			t.Errorf("the tag's tree holds %s at %q; the folder at %s", path, tree[path], sum)
		}
	}

	r = run(t, book, env, "release", "tag", folder, "--apply")
	ends(t, "release tag again", r, 5, "already there")
	if again := strings.TrimSpace(gitIn(t, book, env, "rev-parse", "refs/tags/"+tag)); again != made {
		t.Errorf("a second run moved %s from %s to %s", tag, made, again)
	}

	// The owner pushes the tag; the source fetches it here, with no hook of the book's.
	gitIn(t, source, env, "fetch", "-q", book, "refs/tags/"+tag+":refs/tags/"+tag)
	project := newFolder(t)
	r = run(t, project, env, "init", "--kind", "project", "--rulebook", name, "--from", filepath.ToSlash(source),
		"--version", version, "--parts", "base", "--apply")
	ends(t, "init from the tag", r, 0, "done")
	pin := read(t, project, filepath.Join(".gragas", "pin.json"))
	if !strings.Contains(pin, `"version":"`+version+`"`) || !strings.Contains(pin, fingerprint) {
		t.Errorf("the pin is\n%s\nwant release %s at %s", pin, version, fingerprint)
	}
}
