package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
	testenv "github.com/birdtable/go-testkit"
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
	dir := testenv.TempDir(t)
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

// attributed tags attr in w's source: want's files as they are, then, in a
// commit of its own, a .gitattributes at the path at that says attrs of every
// .txt beside and below it. It is added to want.
func attributed(t *testing.T, w remoteWorld, want map[string]string, at, attrs string) {
	t.Helper()
	commitAll(t, w.home, w.src, want, "files")
	want[at] = "*.txt " + attrs + "\n"
	writeFile(t, filepath.Join(w.src, filepath.FromSlash(at)), want[at])
	story(t, w.home, w.src, "add", "--", at)
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "attributes")
	story(t, w.home, w.src, "tag", "attr")
}

// TestAFetchedFileIsTheTreesWhateverItsAttributes: a release whose own
// attributes ask for another line end or another encoding in a work tree is
// fetched, each file as the tag's tree has it: the place's info/attributes,
// which git reads before a tree's, turns the conversions off. The line end is
// named here, so every system is asked for what Windows does unasked. Planted
// failure: place writing no info/attributes, so git archive converts and the
// release is refused.
func TestAFetchedFileIsTheTreesWhateverItsAttributes(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, at, attrs string }{
		{"a text file's line end", ".gitattributes", "text eol=crlf"},
		{"the line end of a file git takes for text", ".gitattributes", "text=auto eol=crlf"},
		{"a line end named in a folder below", "presets/.gitattributes", "eol=crlf"},
		{"an encoding", "presets/.gitattributes", "working-tree-encoding=UTF-16LE"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
			want := contracttest.TheRelease()
			want["presets/b.txt"] = "one\ntwo\n"
			attributed(t, w, want, c.at, c.attrs)
			root, err := w.adapter(t).Fetch(t.Context(), w.src, "attr")
			if err != nil {
				t.Fatalf("Fetch: %v", err)
			}
			if got := fileSet(t, string(root)); !mapsEqual(got, want) {
				t.Errorf("the fetch holds %q, want %q", got, want)
			}
		})
	}
}

// TestAFetchRefusesAnAttributesFileThatIsALink: a release whose .gitattributes
// is a link is refused for the link, as one with any other link is, and nothing
// of the tag is in the cache. The link is put in the index as git keeps one, so
// no system has to make it. Planted failure: export-ignore taken out of the
// place's info/attributes.
func TestAFetchRefusesAnAttributesFileThatIsALink(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	target := filepath.Join(testenv.TempDir(t), "target")
	writeFile(t, target, ".gitattributes export-ignore")
	oid := story(t, w.home, w.src, "hash-object", "-w", "--no-filters", "--", filepath.ToSlash(target))
	story(t, w.home, w.src, "update-index", "--add", "--cacheinfo", "120000,"+oid+",.gitattributes")
	story(t, w.home, w.src, "commit", "-q", "--no-verify", "-m", "v2")
	story(t, w.home, w.src, "tag", "-a", "-m", "v2", "v2")
	got, err := w.adapter(t).Fetch(t.Context(), w.src, "v2")
	if _, ok := errors.AsType[*git.Refused](err); !ok || got != "" || !strings.Contains(err.Error(), `".gitattributes"`) {
		t.Fatalf("Fetch = %q, %v; want a *git.Refused naming .gitattributes", got, err)
	}
	noneCached(t, w.rels, story(t, w.home, w.src, "rev-parse", "v2^{commit}"))
}
