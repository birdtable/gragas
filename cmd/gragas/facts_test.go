package main

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// factsBook is a rulebook of three dimensions, one of them, language, refusing
// a package with no tag of it, and a matcher of each kind the test reads.
func factsBook() []model.StoreFile {
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	return []model.StoreFile{
		lines("dimensions.jsonl",
			`{"description":"d","dimension_id":"kind","when_missing":"refuse"}`,
			`{"description":"d","dimension_id":"language","when_missing":"refuse"}`,
			`{"description":"d","dimension_id":"uses","when_missing":"nothing"}`),
		lines("tags.jsonl",
			`{"description":"d","dimension_id":"kind","tag_id":"kind:cli"}`,
			`{"description":"d","dimension_id":"kind","tag_id":"kind:library"}`,
			`{"description":"d","dimension_id":"language","tag_id":"language:go"}`,
			`{"description":"d","dimension_id":"uses","tag_id":"uses:web"}`),
		lines("tag_matchers.jsonl",
			`{"matcher_kind":"path","name":null,"pattern":"**/*.go","tag_id":"language:go"}`,
			`{"matcher_kind":"dependency","name":"example.com/web","pattern":null,"tag_id":"uses:web"}`,
			`{"matcher_kind":"declared","name":"kind:cli","pattern":null,"tag_id":"kind:cli"}`,
			`{"matcher_kind":"declared","name":"kind:library","pattern":null,"tag_id":"kind:library"}`,
			`{"matcher_kind":"declared","name":"language:go","pattern":null,"tag_id":"language:go"}`),
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func projectPaths(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func selected(t *testing.T, rb port.Rulebook, query string) []string {
	t.Helper()
	got, err := rb.Select(t.Context(), query)
	if err != nil {
		t.Fatalf("Select %q: %v", query, err)
	}
	out := make([]string, len(got.Rows))
	for i, r := range got.Rows {
		out[i] = strings.TrimSuffix(fmt.Sprintln(r...), "\n")
	}
	return out
}

// headHolds is a history whose HEAD holds paths. A path is an object of the
// work tree when a regular file is there, as git answers it.
type headHolds struct {
	port.History
	paths *[]string
}

func (h headHolds) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	out := make([]model.Entry, len(*h.paths))
	for i, p := range *h.paths {
		out[i] = model.Entry{Path: p}
	}
	return out, nil
}

func (headHolds) WorkObjects(_ context.Context, root model.Root, paths []string) ([]string, error) {
	out := make([]string, len(paths))
	for i, p := range paths {
		if info, err := os.Lstat(filepath.Join(string(root), filepath.FromSlash(p))); err == nil && info.Mode().IsRegular() {
			out[i] = "object"
		}
	}
	return out, nil
}

// TestANewFileThatIsNamedIsInTheFacts: the facts are of the files HEAD holds
// and of the named ones, so a file written and not committed has its tags when
// it is named, a file that is not named and an ignored folder give no row, and
// a named path with no file is refused by name.
func TestANewFileThatIsNamedIsInTheFacts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/HEAD":               "ref: refs/heads/main\n",
		".gragas/pin.json":        `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","kind:cli"]}` + "\n",
		"book/README.md":          "a rulebook\n",
		"b/.gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"b/old.go":                "package b\n",
		"b/new.go":                "package b\n",
		"b/unnamed.go":            "package b\n",
		"b/vendor/go.mod":         "module example.com/v\n\ngo 1.27\n\nrequire example.com/web v1.0.0\n",
		"b/vendor/v.go":           "package v\n",
	})
	p := world(nil, config.Config{})
	// Main's store keeps the last two rulebooks it loaded, whatever handle is closed,
	// until it is closed itself, as runTree does at a command's end.
	t.Cleanup(func() {
		if err := p.Store.(io.Closer).Close(); err != nil {
			t.Errorf("close the store: %v", err)
		}
	})
	p.History = headHolds{paths: &[]string{"b/.gragas/manifest.json", "b/old.go"}}
	load := func(named ...string) (port.Rulebook, error) {
		rb, _, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, factsBook(), named)
		if err == nil {
			t.Cleanup(func() {
				if err := rb.Close(); err != nil {
					t.Error(err)
				}
			})
		}
		return rb, err
	}
	rb, err := load("b/new.go")
	if err != nil {
		t.Fatalf("LoadFacts: %v", err)
	}
	for query, want := range map[string][]string{
		"SELECT path FROM file_tags ORDER BY 1":      {"b/new.go", "b/old.go"},
		"SELECT tag_id FROM package_tags ORDER BY 1": {"kind:cli", "kind:cli"},
	} {
		if got := selected(t, rb, query); !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", query, got, want)
		}
	}
	if _, err := load("b/gone.go"); err == nil || !strings.Contains(err.Error(), "b/gone.go") {
		t.Errorf("a named path with no file: err = %v, want it to name b/gone.go", err)
	}
}

// TestAProjectsFactsAreLoadedForEachOfItsPackages: a monorepo of two packages
// gives each its own declared tags, a dimension that refuses with no declared
// tag yields a refusal row for each package, file_tags and package_tags name
// the matcher and its evidence, and a changed file or dependency changes the
// facts and writes nothing in the project.
func TestAProjectsFactsAreLoadedForEachOfItsPackages(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		".git/HEAD":               "ref: refs/heads/main\n",
		".gragas/pin.json":        `{"format":1,"rulebook":"fixture-base","source":"book","tags":["part:go","part:web","kind:cli","kind:library"]}` + "\n",
		"book/README.md":          "a rulebook\n",
		"a/.gragas/manifest.json": `{"format":1,"kinds":["cli"],"parts":["go"]}` + "\n",
		"a/go.mod":                "module example.com/a\n\ngo 1.27\n\nrequire example.com/web v1.0.0\n",
		"a/main.go":               "package main\n",
		"b/.gragas/manifest.json": `{"format":1,"kinds":["library"],"parts":["web"]}` + "\n",
	})
	p := world(nil, config.Config{})
	// Main's store keeps the last two rulebooks it loaded, whatever handle is closed,
	// until it is closed itself, as runTree does at a command's end.
	t.Cleanup(func() {
		if err := p.Store.(io.Closer).Close(); err != nil {
			t.Errorf("close the store: %v", err)
		}
	})
	head := []string{".gragas/pin.json", "a/.gragas/manifest.json", "a/go.mod", "a/main.go", "b/.gragas/manifest.json"}
	p.History = headHolds{paths: &head}
	load := func() (port.Rulebook, []model.MissingTag) {
		t.Helper()
		before := projectPaths(t, dir)
		rb, missing, err := coreapi.LoadFacts(t.Context(), p, dir, coreapi.ProjectNames{Manifest: ".gragas/manifest.json"}, factsBook(), nil)
		if err != nil {
			t.Fatalf("LoadFacts: %v", err)
		}
		t.Cleanup(func() {
			if err := rb.Close(); err != nil {
				t.Error(err)
			}
		})
		if after := projectPaths(t, dir); !slices.Equal(after, before) {
			t.Errorf("the project's files after a load = %q, want %q", after, before)
		}
		return rb, missing
	}
	const packageTags = "SELECT p.path, t.tag_id, t.matcher_id, t.evidence FROM package_tags t JOIN packages p USING (package_id) ORDER BY 1, 2"
	const fileTags = "SELECT f.path, p.path, t.tag_id, t.matcher_id, t.evidence FROM file_tags t JOIN files f USING (path) JOIN packages p USING (package_id) ORDER BY 1, 3"
	equal := func(rb port.Rulebook, query string, want []string) {
		t.Helper()
		if got := selected(t, rb, query); !slices.Equal(got, want) {
			t.Errorf("%s\n= %q\nwant %q", query, got, want)
		}
	}

	rb, missing := load()
	equal(rb, packageTags, []string{
		". kind:cli 3 kind:cli", ". kind:library 4 kind:library",
		"a kind:cli 3 kind:cli", "a uses:web 2 example.com/web v1.0.0",
		"b kind:library 4 kind:library",
	})
	equal(rb, fileTags, []string{"a/main.go a language:go 1 a/main.go"})
	want := []model.MissingTag{{Package: ".", Dimension: "language"}, {Package: "a", Dimension: "language"}, {Package: "b", Dimension: "language"}}
	if !slices.Equal(missing, want) {
		t.Errorf("refusal rows = %+v, want %+v", missing, want)
	}

	writeFiles(t, dir, map[string]string{"a/go.mod": "module example.com/a\n\ngo 1.27\n", "b/lib.go": "package b\n"})
	head = append(head, "b/lib.go")
	rb, _ = load()
	equal(rb, packageTags, []string{
		". kind:cli 3 kind:cli", ". kind:library 4 kind:library",
		"a kind:cli 3 kind:cli",
		"b kind:library 4 kind:library",
	})
	equal(rb, fileTags, []string{"a/main.go a language:go 1 a/main.go", "b/lib.go b language:go 1 b/lib.go"})
}
