package main

import (
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// libraryRows are two libraries of a dimension of their own: kit, which no file
// shows and base.general.2 is for, and seen, which a dependency shows, and a
// sign for part:base.
func libraryRows() map[string]string {
	return map[string]string{
		"dimensions.jsonl":   `{"description":"d","dimension_id":"library","when_missing":"nothing"}` + "\n",
		"tags.jsonl":         `{"description":"d","dimension_id":"library","tag_id":"library.kit"}` + "\n" + `{"description":"d","dimension_id":"library","tag_id":"library.seen"}` + "\n",
		"scopes.jsonl":       `{"description":"d","scope_id":"with-kit"}` + "\n",
		"scope_tags.jsonl":   `{"is_excluded":false,"scope_id":"with-kit","tag_id":"library.kit"}` + "\n",
		"rule_scopes.jsonl":  `{"rule_id":"base.general.2","scope_id":"with-kit"}` + "\n",
		"tag_matchers.jsonl": `{"matcher_kind":"dependency","name":"example.com/dep","pattern":null,"tag_id":"library.seen"}` + "\n" + `{"matcher_kind":"file_present","pattern":"go.mod","tag_id":"base"}` + "\n",
	}
}

// TestInitTakesTheTagsOfAProject: a library no file shows is chosen by --tags
// and its rule holds, the pin and the placed files are the ones init then tags
// add leave, byte for byte, and off a terminal with no --tags nothing is chosen
// and the tags the files show are named, a library a dependency shows too.
// Planted failure: the tags of --tags that are no part and no kind are dropped.
func TestInitTakesTheTagsOfAProject(t *testing.T) {
	t.Parallel()
	cfg, first, bare, version := releasedBookWith(t, libraryRows())
	second := testenv.TempDir(t)
	for _, args := range [][]string{{"init", "-q"}, {"config", "gc.auto", "0"}, {"config", "maintenance.auto", "false"}} {
		configtest.MustGit(t, second, nil, args...)
	}
	for _, dir := range []string{first, second} {
		writeIn(t, dir, "go.mod", "module example.com/app\n\nrequire example.com/dep v1.0.0\n")
		writeIn(t, dir, "main.go", "package main\n")
		configtest.MustGit(t, dir, nil, "add", "go.mod", "main.go")
	}
	given := []string{"init", "--kind", "project", "--rulebook", "my-rules", "--from", bare, "--version", version}
	run := func(dir string, code int, args ...string) string {
		t.Helper()
		got, said := gragasIn(t.Context(), t, cfg, dir, args...)
		if got != code {
			t.Fatalf("gragas %v: exit %d, want %d\n%s", args, got, code, said)
		}
		return said
	}

	with := func(more ...string) []string { return append(append([]string{}, given...), more...) }

	got, said := gragasIn(t.Context(), t, cfg, first, with("--apply")...)
	if _, err := os.Stat(filepath.Join(first, ".gragas", "pin.json")); err == nil || got == exit.Done {
		t.Fatalf("init with no --tags chose for somebody: exit %d\n%s", got, said)
	}
	for _, want := range []string{"seen in go.mod (depends on example.com/dep)", "the tags proposed: part:base, library:seen", "apply with --tags part:base,library:seen"} {
		if !strings.Contains(said, want) {
			t.Errorf("init with no --tags does not say %q:\n%s", want, said)
		}
	}
	// the document's proposal names the tag that is no part too
	_, doc := gragasIn(t.Context(), t, cfg, first, with("--json")...)
	_, proposed, _ := strings.Cut(doc, `"proposed":`)
	if proposed, _, _ = strings.Cut(proposed, "]"); !strings.Contains(proposed, "library:seen") {
		t.Errorf("the proposal of --json leaves out the library the files show:\n%s", doc)
	}
	if said := run(first, exit.Usage, with("--tags", "part:base,library:kti")...); !strings.Contains(said, "nearest: library:kit") {
		t.Errorf("an unknown tag is not refused with the nearest names:\n%s", said)
	}
	t.Log(run(first, exit.Declined, with("--tags", "part:base,library:kit")...))
	run(first, exit.Done, with("--tags", "part:base,library:kit", "--apply")...)
	run(second, exit.Done, with("--tags", "part:base", "--apply")...)
	if said := run(second, exit.Done, "query", "--file", "main.go"); strings.Contains(said, "base.general.2") {
		t.Fatalf("base.general.2 holds with no library chosen, so this proves nothing:\n%s", said)
	}
	t.Log(run(second, exit.Declined, "tags", "add", "library:kit"))
	run(second, exit.Done, "tags", "add", "library:kit", "--apply")
	if said := run(first, exit.Done, "query", "--file", "main.go"); !strings.Contains(said, "base.general.2") {
		t.Errorf("the rule of the chosen library does not hold:\n%s", said)
	}
	if a, b := filesOf(t, first), filesOf(t, second); !maps.Equal(a, b) {
		for name := range a {
			if a[name] != b[name] {
				t.Errorf("%s differs:\n%s\n--- init then tags add:\n%s", name, a[name], b[name])
			}
		}
		for name := range b {
			if _, ok := a[name]; !ok {
				t.Errorf("only init then tags add writes %s", name)
			}
		}
	}
}

// filesOf is the text of every file of dir but those git keeps.
func filesOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, e := range repotest.List(t, dir, "") {
		// the history names the commands that ran
		if e.Dir || slices.Contains(strings.Split(path.Dir(e.Path), "/"), ".git") || e.Path == ".gragas/history.jsonl" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(e.Path)))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Path] = string(b)
	}
	return files
}
