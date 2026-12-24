package journeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// exported walks check over the export in pages/ of dir: clean, a page edited,
// gone and written again, and a source moved under it. change moves a source.
func exported(t *testing.T, dir string, env map[string]string, change func()) {
	t.Helper()
	export := []string{"docs", "--profile", "docusaurus", "--out", "pages"}
	ends(t, "docs", run(t, dir, env, export...), 0, "exported")
	commitAll(t, dir, env)
	clean := func(what string) {
		t.Helper()
		r := run(t, dir, env, "check")
		if r.code != 0 || strings.Contains(r.stdout, "rendering-") || strings.Contains(r.stdout, "not judged") {
			t.Errorf("%s: exit %d\n%s%s", what, r.code, r.stdout, r.stderr)
		}
	}
	// In a rulebook an edited or missing page ends on findings; a stale one is
	// listed only.
	listed := func(what, kind, says string, code int) {
		t.Helper()
		r := run(t, dir, env, "check")
		if r.code != code || !strings.Contains(r.stdout, kind) || !strings.Contains(strings.Join(strings.Fields(r.stdout), " "), says) {
			t.Errorf("%s: check: exit %d\n%s%s", what, r.code, r.stdout, r.stderr)
		}
	}
	clean("a new export")

	const page = "pages/rows.json"
	write(t, dir, page, read(t, dir, page)+"\n")
	listed("an edited page", "rendering-edited", "edited since gragas wrote it", 1)
	ends(t, "docs again", run(t, dir, env, export...), 0, "exported")
	clean("after the next export")

	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(page))); err != nil {
		t.Fatal(err)
	}
	listed("a page gone", "rendering-missing", "is not there, and gragas wrote it", 1)
	ends(t, "docs once more", run(t, dir, env, export...), 0, "exported")
	clean("after the page is back")

	change()
	listed("a source moved", "rendering-stale", "is out of date", 0)
}

// Risk: a page of a rulebook's export changed by hand, or left behind by the
// rules, that no check says.
func TestCheckListsTheExportsOfARulebook(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	rule := func() {
		if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", "Return errors, do not panic.", "--apply"); r.code != 0 {
			t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	rule()
	env := ruleEnv(t)
	shortFolders(t, env)
	gitIn(t, dir, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	commitAll(t, dir, env)
	gitIn(t, dir, env, "branch", gateBase)
	env["GRAGAS_BASE_REF"] = gateBase
	exported(t, dir, env, rule)
}

// Risk: a folder a cloned repository names, that runs something else when
// check's fix line is pasted.
func TestCheckQuotesTheFolderInItsFixLine(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	ends(t, "docs", run(t, dir, env, "docs", "--profile", "docusaurus", "--out", "a b;c"), 0, "exported")
	commitAll(t, dir, env)
	write(t, dir, "a b;c/rows.json", read(t, dir, "a b;c/rows.json")+"\n")
	r := run(t, dir, env, "check", "--json")
	if r.code != 1 || !strings.Contains(r.stdout, "gragas docs --profile docusaurus --out 'a b;c'") || !strings.Contains(r.stdout, "move 'a b;c/rows.json' away, then ") {
		t.Errorf("exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
}

// Risk: a project whose pages are never held to its pinned release.
func TestCheckListsTheExportsOfAProject(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	export := []string{"docs", "--profile", "docusaurus", "--out", "pages"}
	ends(t, "docs", run(t, dir, env, export...), 0, "exported")
	commitAll(t, dir, env)
	r := run(t, dir, env, "check")
	// the last line counts what was not judged, none here
	said := strings.Replace(flat(r.stdout), ", 0 not judged", "", 1)
	if r.code != 0 || strings.Contains(said, "rendering-") || strings.Contains(said, "not judged") {
		t.Errorf("a new export: exit %d\n%s%s", r.code, r.stdout, r.stderr)
	}
	write(t, dir, "pages/rows.json", read(t, dir, "pages/rows.json")+"\n")
	ends(t, "an edited page", run(t, dir, env, "check"), 1, "rendering-edited")
}

// Risk: a manifest planted in a repository that makes check read a file no
// export writes, git's own config among them.
func TestCheckOpensNoFileAPlantedManifestLists(t *testing.T) {
	t.Parallel()
	dir, env := releasedBook(t)
	ends(t, "docs", run(t, dir, env, "docs", "--profile", "docusaurus", "--out", "pages"), 0, "exported")
	commitAll(t, dir, env)
	real := read(t, dir, "pages/rendering-manifest.json")
	for name, planted := range map[string]struct{ path, profile string }{
		"out of the folder":            {"../gragas.pin", "docusaurus"},
		"git's config":                 {".git/config", "docusaurus"},
		"git's config, as an explorer": {"sub/.GIT/config", "explorer-iframe"},
	} {
		changed := replaced(t, real, `"rows.json"`, `"`+planted.path+`"`, 1)
		changed = replaced(t, changed, `"profile": "docusaurus"`, `"profile": "`+planted.profile+`"`, 1)
		write(t, dir, "pages/rendering-manifest.json", changed)
		r := run(t, dir, env, "check", "--json")
		if r.code != 1 || !strings.Contains(r.stdout, "none of its files was opened") || strings.Contains(r.stdout, "file pages/rules/") {
			t.Errorf("%s: exit %d\n%s%s", name, r.code, r.stdout, r.stderr)
		}
	}
}
