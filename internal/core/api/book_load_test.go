package coreapi_test

import (
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// statedBook is the small book most loading tests read, as its tables state it.
func statedBook() model.Book {
	return model.Book{
		Identity: model.RulebookIdentity{Name: "example", Version: "1.0.0", Licences: model.Licences{Rules: "CC-BY-4.0"}, Owners: []string{"team-a"},
			Governance: model.Governance{Contribution: model.ContributionOpen, TrialReleases: 1, ReviewDays: 30}},
		Structure: model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: []model.Part{{Slug: "go", Name: "Go",
			Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}}}}}},
		Rules: []model.Rule{{ID: "go.errors.1", Statement: "Wrap an error.", Strength: model.Must, Status: model.Proposed, Origin: model.Authored}},
	}
}

// tableBook is statedBook under dir ("" or ending in a slash), changed by edit,
// as its table files.
func tableBook(dir string, edit ...func(*model.Book)) map[string]string {
	book := statedBook()
	for _, change := range edit {
		change(&book)
	}
	out := map[string]string{}
	for name, text := range porttest.BookFiles(book) {
		data, lines := coreapi.CanonicalLines(name, []byte(text))
		if lines > 0 {
			text = string(data)
		}
		out[dir+name] = text
	}
	return out
}

// tableWorld is a world whose store reads the table files a test seeds.
func tableWorld(t *testing.T) *porttest.World {
	t.Helper()
	w := porttest.NewWorld(t)
	w.ReadTables(coreapi.LoadQueries())
	return w
}

func TestLoadBookReadsTheRulebookBelowASubfolder(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	root := w.Seed("repo", tableBook("book/"))
	r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("LoadBook = %+v, %v", r.Findings, err)
	}
	if r.Dir != "book" || r.Book.Identity.Name != "example" || r.Book.Structure.Layers[0].Parts[0].Slug != "go" {
		t.Errorf("report = %+v", r)
	}
}

func TestLoadBookEndsNotReadyOnANewerFormatNamingBothVersions(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	files := tableBook("book/")
	files["book/rulebook.json"] = strings.Replace(files["book/rulebook.json"], `"contract":3`, `"contract":4`, 1)
	root := w.Seed("repo", files)
	_, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("err = %v; want ErrNotReady", err)
	}
	for _, want := range []string{"format 4", "format 3", "book/rulebook.json"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not name %q", err, want)
		}
	}
}

func TestLoadBookRefusesTwoRulebooks(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	files := tableBook("a/")
	maps.Copy(files, tableBook("b/"))
	root := w.Seed("repo", files)
	if _, err := coreapi.LoadBook(t.Context(), w.Ports(), root); !errors.Is(err, coreapi.ErrTwoBooks) {
		t.Fatalf("err = %v; want ErrTwoBooks", err)
	}
}

func TestLoadBookHandsOutOneResolutionThatKnowsAliases(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	root := w.Seed("repo", tableBook("book/"))
	r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil || r.Resolve == nil {
		t.Fatalf("LoadBook = %v, %v", r.Resolve == nil, err)
	}
	if got, ok := r.Resolve("go.errors.1"); !ok || got.Statement != "Wrap an error." {
		t.Errorf("Resolve(go.errors.1) = %+v, %v", got, ok)
	}
	if _, ok := r.Resolve("go.errors.2"); ok {
		t.Error("an unknown id resolved")
	}
}

func TestLoadBookNamedReadsTheListFromOutsideTheRepository(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	root := w.Seed("repo", tableBook("", func(b *model.Book) { b.Rules[0].Statement = "Ask alex before you wrap an error." }))
	w.SeedOutside("/work/scratch/names.txt", "# stand-in list\n\\balex\\b\n")
	dir := "/work/scratch"
	r, err := coreapi.LoadBookNamed(t.Context(), w.Ports(), root, dir+"/names.txt")
	if err != nil || len(r.Findings) != 1 || len(r.NamesFound()) != 1 || r.Findings[0].Entity != "language/go/rules/errors.jsonl:1" || r.Findings[0].Fix == "" || len(r.Notices) != 0 || r.NamesOff != "" {
		t.Fatalf("report = %+v, %v", r, err)
	}
}

func TestLoadBookNamedWithoutAListIsANoticeAndABadPatternIsNotReady(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	root := w.Seed("repo", tableBook(""))
	w.SeedOutside("/work/scratch/bad.txt", "fine\n(unclosed\n")
	for _, file := range []string{"", "/work/scratch" + "/missing.txt"} {
		r, err := coreapi.LoadBookNamed(t.Context(), w.Ports(), root, file)
		if err != nil || len(r.Notices) != 1 || !strings.Contains(r.Notices[0].Msg, "names check did not run") {
			t.Errorf("%q: notices = %+v, %v", file, r.Notices, err)
		}
	}
	_, err := coreapi.LoadBookNamed(t.Context(), w.Ports(), root, "/work/scratch"+"/bad.txt")
	if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), "line 2") {
		t.Errorf("err = %v; want ErrNotReady naming line 2", err)
	}
}

// TestLoadBookOfAnOverlayNotesItsParentNotFetched: nothing fetches a parent
// yet, so an overlay's report holds the notice naming the pin and the checks
// skipped, and no finding: the closing word is the one its files make. A
// tightening of the book's own rule is still a finding. Planted failure:
// the contracts not checked by LoadBook.
func TestLoadBookOfAnOverlayNotesItsParentNotFetched(t *testing.T) {
	t.Parallel()
	overlay := func(b *model.Book) {
		b.Identity.Kind, b.Identity.Extends = "overlay", &model.Extends{Rulebook: "base", Version: "2.1.0"}
	}
	w := tableWorld(t)
	root := w.Seed("repo", tableBook("book/", overlay))
	r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
	if err != nil || len(r.Findings) != 0 {
		t.Fatalf("LoadBook = %+v, %v", r.Findings, err)
	}
	var parent []model.Notice
	for _, n := range r.Notices {
		if n.Entity == "book/rulebook.json" {
			parent = append(parent, n)
		}
	}
	if len(parent) != 1 || !strings.HasPrefix(parent[0].Msg, "parent not fetched: base 2.1.0, so the overlay contract against it was not checked") {
		t.Errorf("Notices = %+v; want one, the parent not fetched", r.Notices)
	}
	w2 := tableWorld(t)
	root = w2.Seed("repo", tableBook("book/", overlay, func(b *model.Book) {
		b.Rules[0].Bindings = []model.Binding{{Tool: "golangci-lint", Target: model.TargetConfig, Key: "wrapcheck", Severity: model.SeverityError,
			Rung: 1, RunPoint: model.RunPush, Tightens: "go.errors.1"}}
	}))
	r, err = coreapi.LoadBook(t.Context(), w2.Ports(), root)
	if err != nil || len(r.Findings) != 1 || !strings.Contains(r.Findings[0].Msg, "this rulebook's own rule") {
		t.Errorf("LoadBook of a tightening of its own rule = %+v, %v; want one finding", r.Findings, err)
	}
}
