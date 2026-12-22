package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	"github.com/birdtable/go-console/uitest"
	"github.com/birdtable/go-files/filestest"
)

// docsBook is a rulebook init wrote as tables, with no rule.
func docsBook(t *testing.T) string {
	t.Helper()
	dir := newFolder(t)
	if r := initRun(t, dir, "80", append(initFlags(), "--part", "go", "--apply")...); r.code != 0 {
		t.Fatalf("init --apply: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	return dir
}

func docsRun(t *testing.T, dir, cols string, args ...string) result {
	t.Helper()
	return fixedClockRun(t, dir, cols, append([]string{"docs"}, args...)...)
}

// tree is every file below dir, by its path, with its bytes.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Risk: an export that changes a byte when nothing moved, one that replaces a
// file it did not write, or one that ends on the wrong word.
func TestDocsWritesTheExportAndRefusesWhatIsNotItsOwn(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	export := func(code int, says string, args ...string) result {
		t.Helper()
		r := docsRun(t, dir, "80", args...)
		if r.code != code || !strings.Contains(r.stdout, says) {
			t.Fatalf("docs %v: exit %d, want %d saying %q\n%s%s", args, r.code, code, says, r.stdout, r.stderr)
		}
		return r
	}
	to := []string{"--profile", "docusaurus", "--out", "site/docs"}
	export(0, "0 rules exported", to...)
	first := tree(t, filepath.Join(dir, "site"))
	// gragas's chapters come with the rulebook's pages, their counts filled in
	chapter := first["docs/handbook/standings.md"]
	if !strings.HasPrefix(chapter, "# ") || strings.Contains(chapter, "{{") {
		t.Errorf("the chapter of the standings is %q", chapter)
	}
	if !strings.Contains(first["docs/sidebar.json"], "handbook/standings") {
		t.Errorf("the navigation lists no chapter:\n%s", first["docs/sidebar.json"])
	}
	export(0, "0 files written, 0 removed", to...)
	if again := tree(t, filepath.Join(dir, "site")); !maps.Equal(first, again) {
		t.Errorf("a second run changed %v into %v", slices.Sorted(maps.Keys(first)), slices.Sorted(maps.Keys(again)))
	}

	export(5, "export into a new folder", "--profile", "markdown", "--out", "site/docs")
	export(4, "the known ones are docusaurus, markdown", "--profile", "nope", "--out", "other")
	export(2, "names a file", "--profile", "docusaurus", "--out", "rulebook.jsonl")
	export(2, "needs --profile and --out", "--profile", "docusaurus")
	if _, err := os.Stat(filepath.Join(dir, "other")); !os.IsNotExist(err) {
		t.Error("a run that wrote nothing left its folder")
	}

	put(t, dir, map[string]string{"mine/sidebar.json": "mine\n"})
	export(5, "sidebar.json", "--profile", "docusaurus", "--out", "mine")
	if got := tree(t, filepath.Join(dir, "mine")); len(got) != 1 || got["sidebar.json"] != "mine\n" {
		t.Errorf("a refused run left %v", got)
	}

	// an edited page is replaced and named
	filestest.WriteFile(t, filepath.Join(dir, "site", "docs", "sidebar.json"), []byte("edited\n"))
	export(0, "sidebar.json", to...)

	// outside the working folder, the export is a root of its own
	out := t.TempDir()
	export(0, "0 rules exported", "--profile", "docusaurus", "--out", out)
}

// Risk: a manifest that lies, and an export that loses a file of the folder's
// owner for it.
func TestDocsRemovesNoFileAnExportCouldNotHaveWritten(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	to := []string{"--profile", "docusaurus", "--out", "pages"}
	ends(t, "docs", docsRun(t, dir, "200", to...), 0, "rules exported")
	rows := read(t, dir, "pages/rows.json")
	manifest := read(t, dir, "pages/rendering-manifest.json")
	for _, path := range []string{".git/config", "README.md"} {
		// the true digest: the file holds the bytes of the rows
		put(t, dir, map[string]string{"pages/" + path: rows})
		var m map[string]any
		if err := json.Unmarshal([]byte(manifest), &m); err != nil {
			t.Fatal(err)
		}
		list := m["renderings"].([]any)
		lie := map[string]any{}
		for _, r := range list {
			if of := r.(map[string]any); of["path"] == "rows.json" {
				maps.Copy(lie, of)
			}
		}
		lie["path"] = path
		m["renderings"] = append(list, lie)
		lied, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		write(t, dir, "pages/rendering-manifest.json", string(lied))
		before := tree(t, filepath.Join(dir, "pages"))
		ends(t, path, docsRun(t, dir, "200", to...), 5, "files no export writes", path)
		if after := tree(t, filepath.Join(dir, "pages")); !maps.Equal(before, after) {
			t.Errorf("%s: a refused run changed the folder", path)
		}
	}
}

// Risk: a page the narrow profile cannot say in full, passed as done.
func TestDocsOfTheNarrowProfileEndsOnTheFieldsItLeavesOut(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
		t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	r := docsRun(t, dir, "80", "--profile", "markdown", "--out", "pages", "--json")
	var got struct {
		Word     string
		Rules    int
		Findings []struct{ Entity, Msg string }
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("not one JSON document: %v\n%s%s", err, r.stdout, r.stderr)
	}
	if r.code != 1 || got.Word != "findings" || got.Rules != 1 || len(got.Findings) == 0 || !strings.Contains(got.Findings[0].Msg, "leaves out") {
		t.Errorf("exit %d, %+v", r.code, got)
	}
	uitest.Golden(t, "docs-json", transcript([]string{"docs", "--profile", "markdown", "--out", "pages", "--json"}, r))
	page, err := os.ReadFile(filepath.Join(dir, "pages", "rules", "go.errors.1.md"))
	if err != nil || !strings.Contains(string(page), "Unreleased") {
		t.Errorf("the page of a rulebook is not marked unreleased: %v\n%s", err, page)
	}
}

// Risk: an explorer address with a # of its own, whose links are dropped with
// nobody told who can mend it.
func TestAnExplorerAddressWithAHashIsAFindingOfValidateAndOfDocs(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	write(t, dir, "rulebook.jsonl", replaced(t, read(t, dir, "rulebook.jsonl"), `"kind":`, `"explorer_url":"https://example.test/#/x","kind":`, 1))
	ends(t, "validate", fixedClockRun(t, dir, "200", "validate"), 1, "explorer_url holds")
	ends(t, "docs", docsRun(t, dir, "200", "--profile", "docusaurus", "--out", "pages"), 1, "explorer_url holds")
}

// The help, and the words of a run, at three widths. Each golden is new and is
// read by a person in the diff before it lands (tests.generated.5).
func TestTheDocsCommandGoldens(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	for _, cols := range []string{"80", "60", "40"} {
		help := docsRun(t, dir, cols, "--help")
		if help.code != 0 {
			t.Fatalf("help at %s: exit %d\n%s%s", cols, help.code, help.stdout, help.stderr)
		}
		uitest.Golden(t, "docs-help-"+cols, transcript([]string{"docs", "--help"}, help))
		done := docsRun(t, dir, cols, "--profile", "docusaurus", "--out", "pages-"+cols)
		if done.code != 0 {
			t.Fatalf("docs at %s: exit %d\n%s%s", cols, done.code, done.stdout, done.stderr)
		}
		uitest.Golden(t, "docs-"+cols, transcript([]string{"docs", "--profile", "docusaurus", "--out", "pages-" + cols}, done))
	}

	// The accept form: the plan it asks about, and the yes. The history it
	// writes into wants a git folder with a user.
	env := ruleEnv(t)
	shortFolders(t, env)
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	gitIn(t, dir, env, "config", "user.name", "Ada Example")
	gitIn(t, dir, env, "config", "user.email", "ada@example.test")
	docsRun(t, dir, "80", "--profile", "markdown", "--out", "pages")
	accept := []string{"--profile", "markdown", "--out", "pages", "--accept-omissions"}
	// The plan first: after the yes there is nothing left to ask.
	said := func(args []string) string {
		return runMasked(transcript(append([]string{"docs"}, args...), docsRun(t, dir, "80", args...)))
	}
	uitest.Golden(t, "docs-accept-80", said(accept))
	uitest.Golden(t, "docs-accept-apply-80", said(append(slices.Clip(accept), "--apply")))
}

// releasedBook is releasedBookAt with no folder of releases.
func releasedBook(t *testing.T) (dir string, env map[string]string) {
	t.Helper()
	dir, env, _ = releasedBookAt(t)
	return dir, env
}

// releasedBookAt is a project pinned to one release of a table rulebook of one
// rule, as gragas release wrote it and release tag published it; releases holds
// that release and its tag's message, as the crash child reads them.
func releasedBookAt(t *testing.T) (dir string, env map[string]string, releases string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	book := docsBook(t)
	if r := ruleRun(t, book, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
		t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	gitIn(t, book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, book, "gc.auto", "0")
	gittest.SetConfig(t, book, "maintenance.auto", "false")
	commitAll(t, book, env)
	out := t.TempDir()
	ends(t, "release", run(t, book, env, "release", "--releases", out, "--apply"), 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	var bundle struct {
		Identity struct{ Name, Version string }
	}
	if err := json.Unmarshal([]byte(folderFiles(t, folder)["bundle.json"]), &bundle); err != nil {
		t.Fatal(err)
	}
	ends(t, "release tag", run(t, book, env, "release", "tag", folder, "--apply"), 0, "done")
	bare := filepath.ToSlash(filepath.Join(t.TempDir(), "book.git"))
	gitIn(t, book, env, "clone", "-q", "--bare", book, bare)
	gittest.SetConfig(t, bare, "gc.auto", "0")
	gittest.SetConfig(t, bare, "maintenance.auto", "false")
	ref := "refs/tags/v" + bundle.Identity.Version
	gitIn(t, bare, env, "fetch", "-q", book, ref+":"+ref)
	dir = newFolder(t)
	ends(t, "init from the release", run(t, dir, env, "init", "--kind", "project", "--rulebook", bundle.Identity.Name,
		"--from", bare, "--version", bundle.Identity.Version, "--parts", "go", "--apply"), 0, "done")
	releases = t.TempDir()
	if err := os.CopyFS(filepath.Join(releases, bundle.Identity.Version), os.DirFS(folder)); err != nil {
		t.Fatal(err)
	}
	write(t, releases, bundle.Identity.Version+".tag", gitIn(t, bare, env, "tag", "-l", "--format=%(contents)", "v"+bundle.Identity.Version))
	return dir, env, releases
}

// Risk: an export of a project that reads the working files, or a release
// changed under the pin whose pages are written all the same.
func TestDocsOfAProjectWritesThePinnedRelease(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	args := []string{"docs", "--profile", "docusaurus", "--out", "pages"}
	ends(t, "docs in a project", run(t, dir, env, args...), 0, "done", "1 rule exported")
	page, err := os.ReadFile(filepath.Join(dir, "pages", "rules", "go.errors.1.md"))
	if err != nil || strings.Contains(string(page), "Unreleased") {
		t.Errorf("the page of a pinned release is marked unreleased, or is not there: %v\n%s", err, page)
	}
	var changed int
	cache := appFolders(t, env).Cache
	for path, data := range tree(t, cache) {
		if filepath.Base(path) == "rules.jsonl" {
			changed++
			filestest.WriteFile(t, filepath.Join(cache, filepath.FromSlash(path)), []byte(data+"\n"))
		}
	}
	if changed == 0 {
		t.Fatal("the cache holds no table of rules")
	}
	before := tree(t, filepath.Join(dir, "pages"))
	ends(t, "docs of a changed release", run(t, dir, env, args...), 4, "not ready", "it is not read")
	if !maps.Equal(before, tree(t, filepath.Join(dir, "pages"))) {
		t.Error("a changed release was written")
	}
}
