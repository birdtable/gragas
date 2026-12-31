package git_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-files/trust/trusttest"
	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// remoteWorld is a repository with one commit, a source repository with
// the tag v1 and a releases cache, each at its resolved path.
type remoteWorld struct {
	home, base string
	root       model.Root
	src, rels  string
}

// newRemote makes a remoteWorld whose repository holds files at its one
// commit and whose source's v1 holds TheRelease.
func newRemote(t *testing.T, files map[string]string) remoteWorld {
	t.Helper()
	who := contracttest.FixtureWho()
	home, root := fixture(t, &who)
	w := remoteWorld{home: home, root: model.Root(resolved(t, string(root))), base: resolved(t, filestest.Private(t))}
	commitAll(t, w.home, string(w.root), files, "one")
	w.src = filepath.Join(w.base, "src")
	mkdir(t, w.src)
	gitIn(t, home, w.src, "init", "-q")
	gittest.SetConfig(t, w.src, "gc.auto", "0")
	gittest.SetConfig(t, w.src, "maintenance.auto", "false")
	commitAll(t, w.home, w.src, contracttest.TheRelease(), "v1")
	story(t, home, w.src, "tag", "-a", "-m", contracttest.TheTagMessage, "v1")
	story(t, home, w.src, "tag", "light")
	w.rels = filepath.Join(w.base, "releases")
	return w
}

// commitAll makes the work tree of dir hold exactly files and commits them.
func commitAll(t *testing.T, home, dir string, files map[string]string, msg string) {
	t.Helper()
	write(t, dir, files)
	story(t, home, dir, "add", "-A", ".")
	story(t, home, dir, "commit", "-q", "--no-verify", "-m", msg)
}

// adapter is the adapter of w, with the groups on the way to git holding
// root and this account alone, as adapterOf.
func (w remoteWorld) adapter(t *testing.T) *git.Git {
	t.Helper()
	return w.adapterUsing(t, configtest.Git(t))
}

// adapterUsing is the adapter of w that runs the git at gitPath.
func (w remoteWorld) adapterUsing(t *testing.T, gitPath string) *git.Git {
	t.Helper()
	g, err := git.New(git.Config{Git: gitPath, Releases: w.rels, Home: w.home, Run: "run-1"})
	if err != nil {
		t.Fatal(err)
	}
	return g
}

// hooked plants a hook of each name in dir's hooks folder that leaves a
// mark, and answers the mark's path.
func hooked(t *testing.T, gitDir string) string {
	t.Helper()
	mark := filepath.Join(filepath.Dir(gitDir), "hook-ran")
	hooks := filepath.Join(gitDir, "hooks")
	if err := os.MkdirAll(hooks, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, h := range []string{"pre-commit", "post-commit", "reference-transaction", "post-index-change", "pre-auto-gc", "post-checkout"} {
		fake.Program(t, hooks, h, fake.AppendFile(mark, h+"\n"))
	}
	provesMark(t, filepath.Join(hooks, "pre-commit"), mark)
	return mark
}

// runs starts the planted program at p and answers how it ended.
func runs(t *testing.T, p string) error {
	t.Helper()
	if err := exec.CommandContext(t.Context(), p).Run(); err != nil {
		return fmt.Errorf("run %s: %w", p, err)
	}
	return nil
}

// provesMark runs the planted program at p once and requires the mark it writes,
// then removes the mark: a test that asserts the mark was not written is vacuous
// when the program cannot write it.
func provesMark(t *testing.T, p, mark string) {
	t.Helper()
	c := exec.CommandContext(t.Context(), p)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("the planted program %s did not run: %v %s", p, err, out)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("the planted program %s left no mark: %v", p, err)
	}
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
}

// noMark fails t when a planted hook ran.
func noMark(t *testing.T, mark string) {
	t.Helper()
	if b, err := os.ReadFile(mark); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a hook ran: %q, %v", b, err)
	}
}

// ran is the verbs g ran, in order.
func ran(g *git.Git) []string {
	var out []string
	for _, r := range g.Ran() {
		out = append(out, r.Verb)
	}
	return out
}

func TestTheGitAdapterPassesTheRemoteSuite(t *testing.T) {
	t.Parallel()
	contracttest.Remote(t, func(t *testing.T) contracttest.RemoteSetup {
		t.Helper()
		w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
		g := w.adapter(t)
		return contracttest.RemoteSetup{
			R: g, Root: w.root, From: w.src,
			Fetch:   func(from, tag string) (model.Root, error) { return g.Fetch(t.Context(), from, tag) },
			Fetched: func(from, tag string) (model.Root, error) { return g.Fetched(t.Context(), from, tag) },
			TagInfo: func(from, tag string) (model.TagInfo, error) { return g.TagInfo(t.Context(), from, tag) },
			Versions: func(from string) error {
				_, _, err := g.Versions(t.Context(), from)
				return err
			},
			Plant: func(r model.Root, p, c string) { writeFile(t, filepath.Join(string(r), filepath.FromSlash(p)), c) },
			Read: func(r model.Root, p string) (string, error) {
				b, err := os.ReadFile(filepath.Join(string(r), filepath.FromSlash(p)))
				return string(b), err
			},
			// the source's branch, at v1, takes a commit of the one file;
			// the source moved away is a path where nothing is
			Tip: func(p, c string) {
				writeFile(t, filepath.Join(w.src, filepath.FromSlash(p)), c)
				story(t, w.home, w.src, "add", "--", p)
				story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "tip")
			},
			Offline: func() { w.gone(t) },
			Folder:  func(files map[string]string) string { return folderOf(t, files) },
		}
	})
}

// folderOf is a fresh folder outside every repository holding files, by
// slash path, as a release step writes one.
func folderOf(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	for p, c := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, full, c)
	}
	return dir
}

// gone moves w's source away, so its path holds nothing, as a source on a
// drive not mounted is.
func (w remoteWorld) gone(t *testing.T) {
	t.Helper()
	if err := os.Rename(w.src, w.src+".gone"); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, c string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(c), 0o600); err != nil {
		t.Fatal(err)
	}
}

// fileSet is every file under root, by slash path, with its content and
// whether it is executable; a link or a folder that is not on the way to a
// file is listed as such.
func fileSet(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == root {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", p, err)
		}
		switch {
		case info.Mode().Type() == fs.ModeSymlink:
			out[rel] = "a link"
		case info.IsDir():
		default:
			b, err := os.ReadFile(p)
			if err != nil {
				return fmt.Errorf("read %s: %w", p, err)
			}
			// the mode git would commit for it as a new path, by gitenv's rule
			mode, err := gitenv.CommitMode(info, true, "")
			if err != nil {
				return fmt.Errorf("commit mode of %s: %w", p, err)
			}
			out[rel] = string(b) + map[bool]string{true: " (exec)", false: ""}[mode == "100755"]
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestAFetchIsTheTagsFilesAloneFromAPathOrAMirror: the tag fetched from a
// repository and from a bare mirror of it is the same files, an executable
// still one, with no submodule and no .git; the cache holds no
// folder of a fetch in progress; no hook of the cache runs; and each fetch
// runs with every protocol but file refused, no credential helper and
// every object checked: the configuration's leave never, and file alone
// in GIT_ALLOW_PROTOCOL, which git reads over every protocol key. Planted
// failures: the mode dropped; a pin taken out of the
// fetch's row; the fetch's transport not file; holdPlaced taken out of placeFiles.
func TestAFetchIsTheTagsFilesAloneFromAPathOrAMirror(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	writeFile(t, filepath.Join(w.src, "bin", "run.sh"), "run\n")
	if err := os.Chmod(filepath.Join(w.src, "bin", "run.sh"), 0o700); err != nil {
		t.Fatal(err)
	}
	story(t, w.home, w.src, "add", "-A", ".")
	blob := story(t, w.home, w.src, "rev-parse", "HEAD:rules.yaml")
	story(t, w.home, w.src, "update-index", "--add", "--cacheinfo", "160000,"+blob[:0]+strings.Repeat("ab", 20)+",mod")
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "v2")
	story(t, w.home, w.src, "tag", "-a", "-m", "v2", "v2")
	mirror := filepath.Join(w.base, "mirror.git")
	gitIn(t, w.home, w.base, "clone", "-q", "--mirror", w.src, mirror)
	gittest.SetConfig(t, mirror, "gc.auto", "0")
	gittest.SetConfig(t, mirror, "maintenance.auto", "false")
	// A file's executable bit is a fact of a system that keeps mode bits, which a checkout elsewhere does not.
	exec := ""
	if testenv.KeepsModes(t) {
		exec = " (exec)"
	}
	want := map[string]string{"rules.yaml": "r: 1\n", "presets/a.json": "{}\n", "bin/run.sh": "run\n" + exec}
	g := w.adapter(t)
	var roots []model.Root
	for _, from := range []string{w.src, mirror} {
		root, err := g.Fetch(t.Context(), from, "v2")
		if err != nil {
			t.Fatalf("Fetch(%s): %v", from, err)
		}
		if got := fileSet(t, string(root)); !mapsEqual(got, want) {
			t.Errorf("Fetch(%s) holds %q, want %q", from, got, want)
		}
		if rel, err := filepath.Rel(w.rels, string(root)); err != nil || rel == "." || !filepath.IsLocal(rel) {
			t.Errorf("Fetch(%s) = %s, not in the cache %s", from, root, w.rels)
		}
		roots = append(roots, root)
	}
	if roots[0] == roots[1] || filepath.Base(string(roots[0])) != filepath.Base(string(roots[1])) {
		t.Errorf("the roots %q: want one folder per source, named by the same commit", roots)
	}
	entries, err := os.ReadDir(w.rels)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			t.Errorf("the cache holds %s, a fetch's folder left behind", e.Name())
		}
	}
	// a hook planted in the cache's repository does not run on the next fetch
	cache := string(roots[0])[:len(string(roots[0]))-len(filepath.Base(string(roots[0])))-1] + ".git"
	mark := hooked(t, cache)
	if _, err := g.Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Fatal(err)
	}
	noMark(t, mark)
	held := 0
	for _, r := range g.Ran() {
		if r.Verb == "placed-files" {
			held++
		}
	}
	if held != 3 {
		t.Errorf("the placed files were held to the tag's objects %d times in three fetches: %q", held, ran(g))
	}
	pins := []string{"protocol.allow=never", "credential.helper=", "core.askPass=", "transfer.fsckObjects=true", "gc.auto=0"}
	for _, r := range g.Ran() {
		if r.Verb != "fetch-tag" {
			continue
		}
		for _, p := range pins {
			if !slices.Contains(r.Argv, p) {
				t.Errorf("a fetch ran %q, without %s", r.Argv, p)
			}
		}
		if !slices.Contains(r.Env, "GIT_ALLOW_PROTOCOL=file") {
			t.Errorf("a fetch ran %q without GIT_ALLOW_PROTOCOL=file in its environment", r.Argv)
		}
		if !slices.Contains(r.Env, "GIT_ASKPASS=") {
			t.Errorf("a fetch ran %q without an empty GIT_ASKPASS in its environment", r.Argv)
		}
		if !slices.ContainsFunc(r.Argv, func(a string) bool {
			p, ok := strings.CutPrefix(a, "core.hooksPath=")
			return ok && filepath.IsAbs(p)
		}) {
			t.Errorf("a fetch ran %q, with no hooks path of its own", r.Argv)
		}
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if bv, ok := b[k]; !ok || bv != v {
			return false
		}
	}
	return true
}

// TestAFetchRefusesASourceOrATagBeforeAnythingRuns: any source but an
// absolute, clean path or an https:// or ssh:// URL as parseURL holds one,
// and a tag that names more than a tag, is refused; none runs git. Planted
// failures: a source passed as it is; refs/ passed as a tag; a URL passed
// with a user on https.
func TestAFetchRefusesASourceOrATagBeforeAnythingRuns(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	refused := []struct{ name, from, tag string }{
		{"a user on https", "https://me@example.com/book", "v1"},
		{"a password", "ssh://me:pw@example.com/book", "v1"},
		{"a host that is an option", "ssh://-oProxyCommand=x/book", "v1"},
		{"a user that is an option", "ssh://-oProxyCommand=x@example.com/book", "v1"},
		{"a path through ..", "https://example.com/a/../book", "v1"},
		{"a query", "https://example.com/book?x=1", "v1"},
		{"a fragment", "https://example.com/book#x", "v1"},
		{"a port of 0", "https://example.com:0/book", "v1"},
		{"a port past 65535", "https://example.com:65536/book", "v1"},
		{"a port with a leading 0", "https://example.com:022/book", "v1"},
		{"no path", "https://example.com", "v1"},
		{"an empty segment", "https://example.com//book", "v1"},
		{"a quote in the path", "https://example.com/bo'ok", "v1"},
		{"a space in the path", "https://example.com/bo ok", "v1"},
		{"a percent in the path", "https://example.com/bo%20ok", "v1"},
		{"an upper-case scheme", "HTTPS://example.com/book", "v1"},
		{"a bracketed host", "ssh://[::1]/book", "v1"},
		{"a transport helper", "ext::sh -c touch% /work/scratch/x", "v1"},
		{"a relative path", "relative/book", "v1"},
		{"a file URL", "file://" + w.src, "v1"},
		{"host:path", "example.com:book", "v1"},
		{"a path through ..", w.src + "/../src", "v1"},
		{"a path with a trailing slash", w.src + "/", "v1"},
		{"a path holding ::", "/a::b", "v1"},
		{"an option", "-u/x", "v1"},
		{"no source", "", "v1"},
		{"http", "http://example.com/b", "v1"},
		{"HEAD as the tag", w.src, "HEAD"},
		{"a ref as the tag", w.src, "refs/heads/main"},
		{"an option as the tag", w.src, "-x"},
		{"a range as the tag", w.src, "v1..v2"},
		{"@ as the tag", w.src, "@"},
		{"no tag", w.src, ""},
		{"a path in the tag", w.src, "v1:x"},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			g := w.adapter(t)
			if got, err := g.Fetch(t.Context(), c.from, c.tag); err == nil || got != "" || isNotReady(err) {
				t.Errorf("Fetch(%q, %q) = %q, %v; want refused", c.from, c.tag, got, err)
			}
			if len(g.Ran()) != 0 {
				t.Errorf("Fetch(%q, %q) ran %q", c.from, c.tag, ran(g))
			}
		})
	}
}

// TestAFetchRefusesASourceOthersCouldChangeBeforeAnythingRuns:
// on real folders, a source or a git dir another account can write, a
// linked worktree, whose .git is a file, and a worktree's git dir, which
// holds commondir, are each refused through Fetch, naming the path, and
// none runs git. So are the two sources git would look past, to a folder
// beside them: an empty folder with a bare x.git beside it, and a folder
// that is a git dir by its commondir, whose empty .git git would skip.
// Another account's owner is driven through the facts in source_test.go.
// Planted failure: Fetch not holding its source.
func TestAFetchRefusesASourceOthersCouldChangeBeforeAnythingRuns(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	tree := filepath.Join(w.base, "tree")
	story(t, w.home, w.src, "worktree", "add", "-q", tree, "v1")
	empty := filepath.Join(w.base, "x")
	mkdir(t, empty)
	gitIn(t, w.home, w.base, "clone", "-q", "--bare", w.src, empty+".git")
	gittest.SetConfig(t, empty+".git", "gc.auto", "0")
	gittest.SetConfig(t, empty+".git", "maintenance.auto", "false")
	common := filepath.Join(w.base, "y")
	writeFile(t, filepath.Join(common, "HEAD"), "ref: refs/heads/main\n")
	writeFile(t, filepath.Join(common, "commondir"), filepath.Join(w.src, ".git")+"\n")
	mkdir(t, filepath.Join(common, ".git"))
	// a case that loosens chmod wants the trust walk's own words of it, as
	// the adapter walks it as, since go-files's detail is this system's
	cases := []struct {
		name, from, chmod string
		as                git.Walk
		refuse            string
	}{
		{"a source others can write", w.src, w.src, git.WalkSource, ""},
		{"a git dir others can write", w.src, filepath.Join(w.src, ".git"), git.WalkGitDir, ""},
		{"a linked worktree", tree, "", 0, filepath.Join(tree, ".git") + ", the git dir of the source at " + tree + ", is a file"},
		{"a worktree's git dir", filepath.Join(w.src, ".git", "worktrees", "tree"), "", 0, filepath.Join(w.src, ".git", "worktrees", "tree", "commondir") + " names another folder"},
		{"an empty folder with a bare repository beside it", empty, "", 0, empty + " is no git dir and holds no .git, and git would then open " + empty + ".git beside it"},
		{"an empty .git in a folder that is a git dir by its commondir", common, "", 0, filepath.Join(common, ".git") + " is a folder git would not open as a git dir"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			refuse := c.refuse
			if c.chmod != "" {
				trusttest.Loosen(t, c.chmod, trusttest.OthersWrite)
				refuse = git.Walked(t, c.chmod, c.as)
			}
			g := w.adapter(t)
			got, err := g.Fetch(t.Context(), c.from, "v1")
			if rf, ok := errors.AsType[*git.Refused](err); !ok || got != "" || !strings.Contains(rf.Observed(), refuse) {
				t.Errorf("Fetch(%s) = %q, %v; want refused, %q", c.from, got, err, refuse)
			}
			if len(g.Ran()) != 0 {
				t.Errorf("Fetch(%s) ran %q", c.from, ran(g))
			}
		})
	}
	// a folder the hold takes as a git dir, which git does not, as one whose
	// HEAD names nothing, with a bare z.git beside it: git opens the held
	// folder or nothing (upload-pack --strict), so the fetch fails and z.git
	// is not read
	odd := filepath.Join(w.base, "z")
	writeFile(t, filepath.Join(odd, "HEAD"), "not a ref\n")
	mkdir(t, filepath.Join(odd, "objects"))
	mkdir(t, filepath.Join(odd, "refs"))
	gitIn(t, w.home, w.base, "clone", "-q", "--bare", w.src, odd+".git")
	gittest.SetConfig(t, odd+".git", "gc.auto", "0")
	gittest.SetConfig(t, odd+".git", "maintenance.auto", "false")
	if got, err := w.adapter(t).Fetch(t.Context(), odd, "v1"); err == nil || got != "" {
		t.Errorf("Fetch(%s) = %q, %v; want it failed, not fetched from %s.git", odd, got, err, odd)
	}
	// the source as it was is fetched, so each refusal above is its own
	if _, err := w.adapter(t).Fetch(t.Context(), w.src, "v1"); err != nil {
		t.Errorf("Fetch(%s): %v, want it fetched", w.src, err)
	}
}

// rawTree is a tree object of one file entry named name, for a tree git's
// own tools would not make.
func rawTree(t *testing.T, home, dir, name, blob string) string {
	t.Helper()
	return rawTreeOf(t, home, dir, [2]string{name, blob})
}

// rawTreeOf is a tree object of the file entries, each a name and a blob,
// in the order given, which must be git's.
func rawTreeOf(t *testing.T, home, dir string, entries ...[2]string) string {
	t.Helper()
	var body []byte
	for _, e := range entries {
		oid, err := hex.DecodeString(e[1])
		if err != nil {
			t.Fatal(err)
		}
		body = append(append(body, "100644 "+e[0]+"\x00"...), oid...)
	}
	out, errOut, code, err := configtest.GitPiped(t, dir, fixtureEnv(home), configtest.Pipes{Stdin: bytes.NewReader(body)}, "hash-object", "-t", "tree", "-w", "--literally", "--stdin")
	if err != nil || code != 0 {
		t.Fatalf("hash-object: exit %d, %v: %s", code, err, errOut)
	}
	return strings.TrimSpace(string(out))
}

// TestAFetchedTreeThatClimbsIsRefusedAtTheFetch: a tag whose tree holds .., .git
// or a name a disk takes for .git fails at the fetch, which
// checks every object, and nothing of it is in the cache. Planted failure:
// transfer.fsckObjects taken out.
func TestAFetchedTreeThatClimbsIsRefusedAtTheFetch(t *testing.T) {
	t.Parallel()
	// .git with a zero-width non-joiner, GIT~1 and .git. are the names HFS+
	// and NTFS take for .git: the fetch refuses them by strict fsck alone
	for _, name := range []string{"..", ".git", ".GIT", ".git\u200c", "GIT~1", ".git."} {
		t.Run(name, func(t *testing.T) {
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			blob := story(t, w.home, w.src, "rev-parse", "v1:rules.yaml")
			tree := rawTree(t, w.home, w.src, name, blob)
			commit := story(t, w.home, w.src, "commit-tree", tree, "-m", "odd")
			story(t, w.home, w.src, "tag", "bad", commit)
			g := w.adapter(t)
			if got, err := g.Fetch(t.Context(), w.src, "bad"); err == nil || got != "" {
				t.Fatalf("Fetch(bad) = %q, %v; want an error", got, err)
			}
			rs := g.Ran()
			if last := rs[len(rs)-1]; last.Verb != "fetch-tag" || last.Code == 0 {
				t.Errorf("the last run was %s, exit %d; want the fetch to fail", last.Verb, last.Code)
			}
			if err := filepath.WalkDir(w.rels, func(p string, _ fs.DirEntry, err error) error {
				if err == nil && strings.Contains(p, commit) {
					t.Errorf("the cache holds %s", p)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestATagMovedAtItsSourceIsNotFetchedOver: a tag fetched once and moved
// at its source is an error at the next fetch, and the folder of the first
// stays as it was. Planted failure: the refspec forced.
func TestATagMovedAtItsSourceIsNotFetchedOver(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	g := w.adapter(t)
	first, err := g.Fetch(t.Context(), w.src, "v1")
	if err != nil {
		t.Fatal(err)
	}
	commitAll(t, w.home, w.src, map[string]string{"rules.yaml": "moved\n"}, "moved")
	story(t, w.home, w.src, "tag", "-f", "-a", "-m", "v1", "v1")
	if got, err := g.Fetch(t.Context(), w.src, "v1"); err == nil {
		t.Errorf("Fetch of a moved tag = %q; want an error", got)
	}
	if got := fileSet(t, string(first)); !mapsEqual(got, contracttest.TheRelease()) {
		t.Errorf("the first fetch's folder holds %q", got)
	}
}

// TestAReleaseFetchedByOneRunIsReadByTheNext: an adapter made after the
// fetch, as the next run of gragas makes one, answers Fetched with the
// folder the fetch placed: it reads the git's version before the verb that
// reads objects, as no earlier call on it did. Planted failure: the ready
// call taken out of Fetched, which then refuses every read of the cache.
func TestAReleaseFetchedByOneRunIsReadByTheNext(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	placed, err := w.adapter(t).Fetch(t.Context(), w.src, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := w.adapter(t).Fetched(t.Context(), w.src, "v1"); err != nil || got != placed {
		t.Errorf("Fetched by a new adapter = %q, %v; want %q", got, err, placed)
	}
}

func isRefused(err error) bool {
	_, ok := errors.AsType[*git.Refused](err)
	return ok
}

// TestAFetchedTreeWhoseNamesFoldTogetherKeepsBoth: a tag whose tree holds
// A and a is refused on a disk that folds case, since the second file is
// made new and A is there, and nothing of it is in the cache; on a disk
// that does not, each holds its own content. Planted failure: the file
// opened with O_TRUNC in place of O_EXCL, so a overwrites A.
func TestAFetchedTreeWhoseNamesFoldTogetherKeepsBoth(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	upper := story(t, w.home, w.src, "rev-parse", "v1:rules.yaml")
	lower := story(t, w.home, w.src, "rev-parse", "v1:presets/a.json")
	tree := rawTreeOf(t, w.home, w.src, [2]string{"A", upper}, [2]string{"a", lower})
	commit := story(t, w.home, w.src, "commit-tree", tree, "-m", "fold")
	story(t, w.home, w.src, "tag", "fold", commit)
	g := w.adapter(t)
	got, err := g.Fetch(t.Context(), w.src, "fold")
	if !folds(t, w.base) {
		if err != nil {
			t.Fatalf("Fetch(fold) on a disk that keeps case: %v", err)
		}
		want := map[string]string{"A": contracttest.TheRelease()["rules.yaml"], "a": contracttest.TheRelease()["presets/a.json"]}
		if files := fileSet(t, string(got)); !mapsEqual(files, want) {
			t.Errorf("Fetch(fold) holds %q, want %q", files, want)
		}
		return
	}
	if err == nil || got != "" {
		t.Fatalf("Fetch(fold) on a disk that folds case = %q, %v; want an error", got, err)
	}
	noneCached(t, w.rels, commit)
}

// folds is whether the disk under dir takes two names that differ in case
// alone for one.
func folds(t *testing.T, dir string) bool {
	t.Helper()
	probe := filepath.Join(dir, "Fold-probe")
	writeFile(t, probe, "")
	_, err := os.Lstat(filepath.Join(dir, "fold-PROBE"))
	if rerr := os.Remove(probe); rerr != nil {
		t.Fatal(rerr)
	}
	return err == nil
}

// noneCached fails t when anything under rels names commit, or a fetch's
// own folder is left there.
func noneCached(t *testing.T, rels, commit string) {
	t.Helper()
	if err := filepath.WalkDir(rels, func(p string, _ fs.DirEntry, err error) error {
		if err == nil && (strings.Contains(p, commit) || strings.HasPrefix(filepath.Base(p), ".fetch-")) {
			t.Errorf("the cache holds %s", p)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

// TestAFetchRefusesALinkInTheTag: a release is unpacked from git archive's
// tar, which writes a link as a link, so a tag whose tree holds one is
// refused, naming it, and nothing of the tag is in the cache. Planted
// failure: the tar's link passed over as before.
func TestAFetchRefusesALinkInTheTag(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	link(t, "rules.yaml", filepath.Join(w.src, "ln"))
	story(t, w.home, w.src, "add", "-A", ".")
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "v2")
	story(t, w.home, w.src, "tag", "-a", "-m", "v2", "v2")
	got, err := w.adapter(t).Fetch(t.Context(), w.src, "v2")
	if _, ok := errors.AsType[*git.Refused](err); !ok || got != "" || !strings.Contains(err.Error(), `"ln"`) {
		t.Fatalf("Fetch of a tag with a link = %q, %v; want a *git.Refused naming ln", got, err)
	}
	noneCached(t, w.rels, story(t, w.home, w.src, "rev-parse", "v2^{commit}"))
}

// TestAFetchRefusesAnExportAttribute: git archive writes a tree whose
// attributes name export-ignore or export-subst as other than the tag's, so
// such a tag is refused before anything is unpacked, naming the attribute
// and the file, whether it is set on a path, in a folder's own
// .gitattributes or through a macro; and nothing of the tag is in the
// cache. Planted failure: noExportAttrs taken out of Fetch.
func TestAFetchRefusesAnExportAttribute(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, file, line, attr string }{
		{"ignore", ".gitattributes", "presets/** export-ignore\n", "export-ignore"},
		{"subst", "presets/.gitattributes", "*.json export-subst\n", "export-subst"},
		{"macro", ".gitattributes", "[attr]hide export-ignore\nrules.yaml hide\n", "export-ignore"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			writeFile(t, filepath.Join(w.src, filepath.FromSlash(c.file)), c.line)
			story(t, w.home, w.src, "add", "-A", ".")
			story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "v2")
			story(t, w.home, w.src, "tag", "-a", "-m", "v2", "v2")
			got, err := w.adapter(t).Fetch(t.Context(), w.src, "v2")
			if _, ok := errors.AsType[*git.Refused](err); !ok || got != "" {
				t.Fatalf("Fetch = %q, %v; want a *git.Refused", got, err)
			}
			if !strings.Contains(err.Error(), c.attr) || !strings.Contains(err.Error(), c.file) {
				t.Errorf("Fetch: %v; want it to name %s and %s", err, c.attr, c.file)
			}
			noneCached(t, w.rels, story(t, w.home, w.src, "rev-parse", "v2^{commit}"))
		})
	}
}

// TestAFetchTakesAFilePastAListingsCap: a release file past the 4 MiB one
// blob read may print, as a rulebook's plugin module is, is fetched whole,
// since a release is unpacked from one tar. Planted failure: the files read
// one by one again.
func TestAFetchTakesAFilePastAListingsCap(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	big := strings.Repeat("w", git.MaxListing+1)
	writeFile(t, filepath.Join(w.src, "plugins", "p", "plugin.wasm"), big)
	story(t, w.home, w.src, "add", "-A", ".")
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "v2")
	story(t, w.home, w.src, "tag", "-a", "-m", "v2", "v2")
	root, err := w.adapter(t).Fetch(t.Context(), w.src, "v2")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	info, err := os.Stat(filepath.Join(string(root), "plugins", "p", "plugin.wasm"))
	if err != nil || info.Size() != int64(len(big)) {
		t.Fatalf("plugin.wasm: %v, %v; want %d bytes", info, err, len(big))
	}
}

// TestACachedReleaseThatIsNoFolderIsAnError: when the cache holds a file
// where a fetched tag's folder goes, the fetch is an error, and the file is
// not answered as the release. Planted failure: the folder check taken out.
func TestACachedReleaseThatIsNoFolderIsAnError(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	first, err := w.adapter(t).Fetch(t.Context(), w.src, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(string(first)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, string(first), "not a release\n")
	if got, err := w.adapter(t).Fetch(t.Context(), w.src, "v1"); err == nil || got != "" {
		t.Errorf("Fetch over a file in the cache = %q, %v; want an error", got, err)
	}
}
