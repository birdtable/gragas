package journeys

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	testenv "github.com/birdtable/go-testkit"
)

// twoPages is a rulebook of two rules with their pages exported into pages/,
// and the way to take both rules out of it again.
func twoPages(t *testing.T) (dir string, takeOut func()) {
	t.Helper()
	dir = docsBook(t)
	bare := tree(t, dir)
	for _, statement := range []string{"Return errors, do not panic.", "Name the failing call."} {
		if r := ruleRun(t, dir, "new", "--concern", "go.errors", "--strength", "must", "--statement", statement, "--apply"); r.code != 0 {
			t.Fatalf("rule new: exit %d\n%s%s", r.code, r.stdout, r.stderr)
		}
	}
	ends(t, "docs", docsRun(t, dir, "200", "--profile", "docusaurus", "--out", "pages"), 0, "2 rules exported")
	return dir, func() {
		t.Helper()
		for path := range tree(t, dir) {
			if _, was := bare[path]; !was && !strings.HasPrefix(path, "pages/") {
				if err := os.Remove(filepath.Join(dir, path)); err != nil {
					t.Fatal(err)
				}
			}
		}
		for path, was := range bare {
			write(t, dir, path, was)
		}
	}
}

// Risk: an export that keeps the page of a rule that is gone, or one that
// deletes a page somebody has written in.
func TestDocsRemovesTheUntouchedPageAndKeepsTheEditedOne(t *testing.T) {
	t.Parallel()
	dir, takeOut := twoPages(t)
	const gone, kept = "rules/go.errors.1.md", "rules/go.errors.2.md"
	mine := read(t, dir, "pages/"+kept) + "my note\n"
	write(t, dir, "pages/"+kept, mine)
	takeOut()

	r := docsRun(t, dir, "200", "--profile", "docusaurus", "--out", "pages", "--json")
	var got struct{ Removed, Left []string }
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("not one JSON document: %v\n%s%s", err, r.stdout, r.stderr)
	}
	if !slices.Contains(got.Removed, gone) || slices.Contains(got.Removed, kept) || !slices.Equal(got.Left, []string{kept}) {
		t.Errorf("removed %v, left %v; want %s removed and %s left", got.Removed, got.Left, gone, kept)
	}
	now := tree(t, filepath.Join(dir, "pages"))
	if _, held := now[gone]; held {
		t.Errorf("%s: the page of a rule that is gone is still there", gone)
	}
	if now[kept] != mine {
		t.Errorf("%s: the edited page holds %q", kept, now[kept])
	}
	if manifest := now["rendering-manifest.json"]; strings.Contains(manifest, gone) || strings.Contains(manifest, kept) {
		t.Errorf("the manifest still lists a page of a rule that is gone:\n%s", manifest)
	}
}

// Risk: an export that removes, replaces or makes a file outside its folder,
// by way of a link in it.
func TestDocsRefusesAFolderThatIsALinkOutOfTheExport(t *testing.T) {
	t.Parallel()
	refused := func(t *testing.T, dir string) {
		t.Helper()
		ends(t, "docs over a link", docsRun(t, dir, "200", "--profile", "docusaurus", "--out", "pages"), 5, "leaves the folder through a link")
	}

	t.Run("the pages are behind it", func(t *testing.T) {
		t.Parallel()
		dir, takeOut := twoPages(t)
		takeOut()
		outside := filepath.Join(testenv.TempDir(t), "rules")
		if err := os.Rename(filepath.Join(dir, "pages", "rules"), outside); err != nil {
			t.Fatal(err)
		}
		testenv.Link(t, outside, filepath.Join(dir, "pages", "rules"))
		before := tree(t, outside)
		refused(t, dir)
		if after := tree(t, outside); len(before) == 0 || !maps.Equal(before, after) {
			t.Errorf("a refused run changed %v into %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
		}
	})

	t.Run("nothing is behind it", func(t *testing.T) {
		t.Parallel()
		dir, _ := twoPages(t)
		outside := testenv.TempDir(t)
		if err := os.RemoveAll(filepath.Join(dir, "pages", "rules")); err != nil {
			t.Fatal(err)
		}
		testenv.Link(t, outside, filepath.Join(dir, "pages", "rules"))
		refused(t, dir)
		if after := tree(t, outside); len(after) != 0 {
			t.Errorf("a refused run made %v outside the folder", slices.Sorted(maps.Keys(after)))
		}
	})
}

// Risk: a name of the private list shown to a screen or a log, out of a
// manifest no load has masked.
func TestDocsSaysAManifestsPathWithTheListedNamesHidden(t *testing.T) {
	t.Parallel()
	dir := docsBook(t)
	ends(t, "docs", docsRun(t, dir, "200", "--profile", "docusaurus", "--out", "pages"), 0, "rules exported")
	manifest := read(t, dir, "pages/rendering-manifest.json")
	write(t, dir, "pages/rendering-manifest.json", replaced(t, manifest, `"rows.json"`, `"zzqword.md"`, 1))
	list := filepath.Join(filestest.Private(t), "names.txt")
	filestest.WriteFile(t, list, []byte("zzqword\n"))
	env, _ := folders(t)
	env["GRAGAS_NAMES_FILE"] = list

	r := run(t, dir, env, "docs", "--profile", "docusaurus", "--out", "pages")
	ends(t, "docs over a strange manifest", r, 5, "files no export writes")
	if strings.Contains(r.stdout+r.stderr, "zzqword") {
		t.Errorf("a listed name reached the screen:\n%s%s", r.stdout, r.stderr)
	}
}
