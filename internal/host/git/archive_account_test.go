package git_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/port/contracttest"
)

// homeNames is the names of the entries gitenv.Home hands git for home.
func homeNames(t *testing.T, home string) []string {
	t.Helper()
	entries, err := gitenv.Home(home)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		name, _, _ := strings.Cut(e, "=")
		names = append(names, name)
	}
	return names
}

// accountRelease is a remoteWorld whose source's tag attr holds TheRelease and
// a .gitattributes that names attrs for every file of presets.
func accountRelease(t *testing.T, attrs string) (remoteWorld, map[string]string) {
	t.Helper()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	want := contracttest.TheRelease()
	want[".gitattributes"] = "presets/* " + attrs + "\n"
	commitAll(t, w.home, w.src, want, "attr")
	story(t, w.home, w.src, "tag", "attr")
	return w, want
}

// readsNoSettings fails t when a run of Archive was handed anything of the
// account's home at home or a global config of the account's, or did not turn
// the system's off, or when none ran.
func readsNoSettings(t *testing.T, g *git.Git, home string) {
	t.Helper()
	handed := homeNames(t, home)
	system := func(e string) bool { return e == "GIT_CONFIG_NOSYSTEM=1" }
	n := 0
	for _, r := range g.Ran() {
		if !slices.Contains(r.Argv, "archive") {
			continue
		}
		n++
		account := func(e string) bool {
			name, value, _ := strings.Cut(e, "=")
			return strings.Contains(value, home) || slices.Contains(handed, name) || name == "GIT_CONFIG_GLOBAL" && e != git.WantGlobal(t)
		}
		if slices.ContainsFunc(r.Env, account) || !slices.ContainsFunc(r.Env, system) {
			t.Errorf("%s reads the account's or the system's git config: %s", r.Verb, git.Shown([]git.Ran{r}))
		}
	}
	if n == 0 {
		t.Errorf("no run of git archive in %q", ran(g))
	}
}

// TestAFetchRunsNoFilterOfTheAccounts: with a filter in the account's git
// config, as git lfs install writes one, a release whose attributes name it is
// fetched byte for byte the tag's and the filter's program is not run: the
// place's git archive reads no account's or system's config. Planted failure:
// Archive run by the runner with the account's home. A filter in the place's
// own config is refused by gitrun's Archive, and nothing from outside writes
// that config: gragas makes the place in the run's own private folder.
func TestAFetchRunsNoFilterOfTheAccounts(t *testing.T) {
	t.Parallel()
	w, want := accountRelease(t, "filter=lfs")
	dir := t.TempDir()
	mark := filepath.Join(dir, "filter-ran")
	program := filepath.ToSlash(fake.Program(t, dir, "filter", fake.AppendFile(mark, "ran\n")))
	provesMark(t, filepath.FromSlash(program), mark)
	for _, key := range []string{"smudge", "process", "clean"} {
		gitIn(t, w.home, w.home, "config", "--global", "filter.lfs."+key, "'"+program+"'")
	}
	gitIn(t, w.home, w.home, "config", "--global", "filter.lfs.required", "true")
	// a path, and an https url, whose fetch is another and whose unpack is the same
	base, ca := hostOn(t, backend(t, w.base))
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	for _, from := range []string{w.src, base + "/src"} {
		root, err := g.Fetch(t.Context(), from, "attr")
		if err != nil {
			t.Fatalf("Fetch(%s): %v", from, err)
		}
		if got := fileSet(t, string(root)); !mapsEqual(got, want) {
			t.Errorf("Fetch(%s) holds %q, want %q", from, got, want)
		}
	}
	// Who still reads the account's config, by its home
	if _, err := g.Who(t.Context(), w.root); err != nil {
		t.Fatalf("Who: %v", err)
	}
	account, err := gitenv.Home(w.home)
	if err != nil {
		t.Fatal(err)
	}
	if rs := g.Ran(); !slices.Contains(rs[len(rs)-1].Env, account[0]) {
		t.Errorf("Who ran without the account's home: %s", git.Shown(rs[len(rs)-1:]))
	}
	if b, err := os.ReadFile(mark); err == nil {
		t.Errorf("the account's filter ran: %q", b)
	}
	readsNoSettings(t, g, w.home)
}

// TestAFetchConvertsNoLineEnd: with the account's git config converting line
// ends, by core.autocrlf and by an attributes file of its own, a release is
// still byte for byte the tag's. Planted failure: Archive reading the
// account's config.
func TestAFetchConvertsNoLineEnd(t *testing.T) {
	t.Parallel()
	w, want := accountRelease(t, "text")
	attrs := filepath.Join(w.home, "attributes")
	writeFile(t, attrs, "* text eol=crlf\n")
	gitIn(t, w.home, w.home, "config", "--global", "core.autocrlf", "true")
	gitIn(t, w.home, w.home, "config", "--global", "core.attributesFile", filepath.ToSlash(attrs))
	g := w.adapter(t)
	root, err := g.Fetch(t.Context(), w.src, "attr")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	for p, c := range fileSet(t, string(root)) {
		if strings.Contains(c, "\r") {
			t.Errorf("%s holds %q, with converted line ends", p, c)
		}
	}
	if got := fileSet(t, string(root)); !mapsEqual(got, want) {
		t.Errorf("the fetch holds %q, want %q", got, want)
	}
	readsNoSettings(t, g, w.home)
}
