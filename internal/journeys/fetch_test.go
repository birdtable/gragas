package journeys

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// releaseRepo is a bare repository on this machine whose tag v1.0.0 holds
// projectBook, as a rulebook's publisher keeps a release: the book committed
// in a work tree, tagged, and cloned bare. It answers the bare repository's
// path as a pin's source spells it.
func releaseRepo(t *testing.T, env map[string]string) string {
	t.Helper()
	return releaseRepoOf(t, env, projectBook())
}

// releaseRepoOf is releaseRepo with the book given.
func releaseRepoOf(t *testing.T, env map[string]string, book map[string]string) string {
	t.Helper()
	work := t.TempDir()
	gitIn(t, work, env, "init", "-q")
	gittest.SetConfig(t, work, "gc.auto", "0")
	gittest.SetConfig(t, work, "maintenance.auto", "false")
	for name, body := range book {
		p := filepath.Join(work, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, work, filepath.FromSlash(name), body)
	}
	commitAll(t, work, env)
	gitIn(t, work, env, "tag", "-a", "-m", "release example 1.0.0\n\nfingerprint: "+fingerprintOf(t, book), "v1.0.0")
	bare := filepath.Join(t.TempDir(), "book.git")
	gitIn(t, work, env, "clone", "-q", "--bare", work, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	return filepath.ToSlash(bare)
}

// shortFolders points env's state and cache folders below a fresh
// filestest.Private folder, whose path holds no test's name. git writes the
// releases cache's packs itself, at the cache's path and some 110 bytes more
// (releases\<32 hex>.git\objects\pack\pack-<40 hex>.pack), and git on Windows
// refuses a path past MAX_PATH, 260 bytes. t.TempDir's folder, named by the
// journey, put that path at 264; an account's own cache folder puts it near
// 170. A journey that fills the releases cache keeps it in a folder as short
// as a machine's.
func shortFolders(t *testing.T, env map[string]string) {
	t.Helper()
	root := filestest.Private(t)
	env[stateKey], env[cacheKey] = filepath.Join(root, "state"), filepath.Join(root, "cache")
}

// releasePin is a pin of release 1.0.0 of example from source, with the
// content hash sum, or none when sum is "".
func releasePin(t *testing.T, dir, source, sum string) {
	t.Helper()
	write(t, dir, filepath.Join(".gragas", "pin.json"), pinLine(sum, `"format":1,"rulebook":"example","source":`+strconv.Quote(source)+`,"tags":["part:go"],"version":"1.0.0"`))
}

// cachedBooks is the rulebook.yaml of each copy the releases cache holds.
func cachedBooks(t *testing.T, env map[string]string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(appFolders(t, env).Cache, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "rulebook.yaml" && strings.Contains(filepath.ToSlash(p), "/releases/") {
			found = append(found, p)
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return found
}

// cachedBook is the rulebook.yaml of the releases cache's one copy, which
// the journey fails on when there is none or more than one.
func cachedBook(t *testing.T, env map[string]string) string {
	t.Helper()
	found := cachedBooks(t, env)
	if len(found) != 1 {
		t.Fatalf("the releases cache holds %q; want one copy of the book", found)
	}
	return found[0]
}

// ends fails the journey unless r ended with code and said every one of says.
func ends(t *testing.T, what string, r result, code int, says ...string) {
	t.Helper()
	got := flat(r.stdout + r.stderr)
	if r.code != code {
		t.Fatalf("%s: exit %d, want %d\n%s%s", what, r.code, code, r.stdout, r.stderr)
	}
	for _, s := range says {
		if !strings.Contains(got, s) {
			t.Fatalf("%s: lacks %q\n%s%s", what, s, r.stdout, r.stderr)
		}
	}
}

var contentHashLine = regexp.MustCompile(`"content_hash":"(t2:[0-9a-f]{64})",`)

// TestFetchKeepsAReleaseAtThePinsHashAndFetchesAChangedCopyAgain: the built
// binary over a project that pins a release of a local tagged bare
// repository. A first pin, with no content_hash, is fetched to say the line
// to add and keeps nothing; with that line, a dry run plans the fetch and
// reaches nothing, fetch --apply places the copy and check judges the project
// against it; a byte planted in the copy is refused by the next check, and
// fetch --apply removes the copy and fetches it again, after which a second
// fetch has nothing to do. Risk: a release kept at another hash than the
// pin's, a changed copy read as the release, or a fetch that writes the pin.
func TestFetchKeepsAReleaseAtThePinsHashAndFetchesAChangedCopyAgain(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := releaseRepo(t, env)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, source, "")

	first := run(t, dir, env, "fetch", "--apply")
	ends(t, "fetch of a first pin", first, 0, "done", "nothing was kept")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	pin, err := os.ReadFile(filepath.Join(dir, ".gragas", "pin.json"))
	if err != nil || strings.Contains(string(pin), "content_hash") {
		t.Fatalf("fetch of a first pin wrote the pin: %q, %v", pin, err)
	}
	if kept := cachedBooks(t, env); len(kept) != 0 {
		t.Fatalf("fetch of a first pin kept %q", kept)
	}

	releasePin(t, dir, source, m[1])
	ends(t, "check before the fetch", run(t, dir, env, "check"), 4, "not ready", "gragas fetch --apply")
	ends(t, "fetch without --apply", run(t, dir, env, "fetch"), 0, "nothing was fetched yet", "gragas fetch --apply")
	ends(t, "fetch --apply", run(t, dir, env, "fetch", "--apply"), 0, "is fetched", m[1])
	ends(t, "check of the fetched release", run(t, dir, env, "check", "--fail-on", "tool-config"), 0, "done")

	book := cachedBook(t, env)
	if err := os.Chmod(book, 0o644); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(book)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, book, append(body, '\n'))
	if r := run(t, dir, env, "check"); r.code == 0 {
		t.Fatalf("check of a copy with a planted byte: exit 0\n%s%s", r.stdout, r.stderr)
	}
	ends(t, "fetch without --apply of a changed copy", run(t, dir, env, "fetch"), 0, "remove", "fetch")
	ends(t, "fetch --apply of a changed copy", run(t, dir, env, "fetch", "--apply"), 0, "remove", "is fetched")
	ends(t, "check after the fetch again", run(t, dir, env, "check", "--fail-on", "tool-config"), 0, "done")
	ends(t, "a second fetch", run(t, dir, env, "fetch", "--apply"), 0, "nothing to do")
	if got, err := os.ReadFile(cachedBook(t, env)); err != nil || string(got) != string(body) {
		t.Errorf("the copy fetched again is %q, %v; want the release's %q", got, err, body)
	}
}

// TestFetchAndCheckOverAPinThatDoesNotLoadEndNotReadyOnItsEdit: the built
// binary over a project whose pin holds a member its format refuses. fetch, with
// and without --apply, and check each end not ready, exit 4, in the pin's
// words, with the edit at the pin's file and line and the run to type again
// as the line to type; with no pin at all, fetch still ends not ready. Risk:
// a fetch that cannot say how it ended (exit 1) on the first pin a person
// writes by hand, or a line to type that does not help mend the pin.
func TestFetchAndCheckOverAPinThatDoesNotLoadEndNotReadyOnItsEdit(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	dir := projectRepo(t, "gate")
	write(t, dir, filepath.Join(".gragas", "pin.json"), `{"format":1,"rulebook":"example","source":"book","tag":"1.0.0","tags":["part:go"]}`+"\n")
	refused := "tag is not a member of the pin"
	ends(t, "fetch over the pin", run(t, dir, env, "fetch"), 4, "not ready", refused, "edit .gragas/pin.json:1, then run gragas fetch")
	ends(t, "fetch --apply over the pin", run(t, dir, env, "fetch", "--apply"), 4, "not ready", refused, "edit .gragas/pin.json:1, then run gragas fetch --apply")
	ends(t, "check over the pin", run(t, dir, env, "check"), 4, "not ready", refused, "edit .gragas/pin.json:1, then run gragas check")
	if err := os.Remove(filepath.Join(dir, ".gragas", "pin.json")); err != nil {
		t.Fatal(err)
	}
	ends(t, "fetch with no pin", run(t, dir, env, "fetch"), 4, "not ready", "no .gragas/pin.json")
}

// TestFetchSaysNoNameOfTheNamesList: the built binary's fetch, planned and
// applied, on the screen and in JSON, with a made-up names list that holds the
// pinned rulebook's name. Risk: a listed name said on a fetch that succeeds.
func TestFetchSaysNoNameOfTheNamesList(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := releaseRepo(t, env)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, source, "")
	m := contentHashLine.FindStringSubmatch(flat(run(t, dir, env, "fetch", "--apply").stdout))
	if m == nil {
		t.Fatal("fetch of a first pin names no content_hash line")
	}
	releasePin(t, dir, source, m[1])
	list := filepath.Join(filestest.Private(t), "list.txt")
	filestest.WriteFile(t, list, []byte("example\n"))
	env["GRAGAS_NAMES_FILE"] = list
	for _, args := range [][]string{{"fetch"}, {"fetch", "--json"}, {"fetch", "--apply"}, {"fetch", "--apply", "--json"}, {"fetch"}} {
		r := run(t, dir, env, args...)
		if r.code != 0 || strings.Contains(r.stdout+r.stderr, "example") {
			t.Errorf("%v: exit %d\n%s%s", args, r.code, r.stdout, r.stderr)
		}
	}
}
