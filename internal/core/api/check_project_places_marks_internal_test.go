package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// marksBook is a book of two places that rules wait for, each rule with a mark.
func marksBook() model.Book {
	waits := func(id model.RuleID, fill string, marks ...model.ShownMark) model.Rule {
		return model.Rule{ID: id, Status: model.Active, Strength: model.Must, Bindings: []model.Binding{{
			Tool: "lint", Key: "k", Options: map[string]any{"deny": []any{nil}},
			Fills: map[string]any{"/deny/0": fill}, ShownBy: marks,
		}}}
	}
	return model.Book{
		Vocabulary: model.Vocabulary{Places: []model.Place{
			{ID: "layers", Shape: "sets", Example: `{"core":["lib/core/**"],"domain":["lib/domain/**"]}`},
			{ID: "views", Shape: "globs", Example: `["src/views/**"]`},
		}},
		Rules: []model.Rule{
			waits("web.a.1", "views", model.ShownMark{Path: "**/*.tsx"}),
			waits("web.b.1", "layers.core", model.ShownMark{Path: "**/core/**/*.ts"}),
		},
	}
}

// TestInitSaysWhatShowsAPlaceAndTheLineThatNamesIt: init's plan names each
// file or dependency that shows a waiting rule's mark, then one line that names
// every place waited for. Risk: check asks for a place the person never met, or
// the line init prints names a pattern that takes none of the files it saw.
func TestInitSaysWhatShowsAPlaceAndTheLineThatNamesIt(t *testing.T) {
	t.Parallel()
	const tail = " (put your own patterns where these stand)"
	const lead = "to name them: gragas init --places <file>, the file holding "
	for name, c := range map[string]struct {
		look  markLook
		marks []model.ShownMark
		named map[string]any
		want  []string
	}{
		"nothing seen": {want: []string{lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["src/views/**"]}}` + tail}},
		"a file the example takes not": {
			look: markLook{paths: []string{"src/page.tsx"}},
			want: []string{"src/page.tsx is there, and web.a.1 waits for views",
				lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["**/*.tsx"]}}` + tail},
		},
		"a file the example takes": {
			look: markLook{paths: []string{"src/views/a.tsx"}},
			want: []string{"src/views/a.tsx is there, and web.a.1 waits for views",
				lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["src/views/**"]}}` + tail},
		},
		"a dependency": {
			look:  markLook{deps: []project.Dependency{{Name: "swr", Manifest: "package.json"}}},
			marks: []model.ShownMark{{Dependency: "swr"}},
			want: []string{"package.json depends on swr, and web.a.1 waits for views",
				lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["src/views/**"]}}` + tail},
		},
		"a manifest that was not read": {
			look: markLook{unread: []string{"package.json could not be read"}},
			want: []string{"package.json could not be read",
				lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["src/views/**"]}}` + tail},
		},
		"a place already named stays in the line": {
			named: map[string]any{"views": []any{"ui/**"}},
			want:  []string{lead + `{"places":{"layers":{"core":["lib/core/**"]},"views":["ui/**"]}}` + tail},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := marksBook()
			if c.marks != nil {
				book.Rules[0].Bindings[0].ShownBy = c.marks
			}
			got := markLines(book, model.Pin{Tags: []string{"part:web"}, Places: c.named}, func() markLook { return c.look })
			// each of these releases has marks, so check asks too
			c.want = append(c.want, "gragas check asks for a place once the project has something that it is for")
			if !slices.Equal(got, c.want) {
				t.Errorf("lines\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
	if got := markLines(marksBook(), model.Pin{Tags: []string{"part:go"}}, func() markLook { return markLook{} }); got != nil {
		t.Errorf("a project no waiting rule applies to is told %v", got)
	}
}

// TestTheNamingLineIsOneInitTakes: a place gets a mark's path only in the form
// it takes and only where the path takes the seen file. Risk: the printed line,
// followed to the letter, is refused or names none of the files.
func TestTheNamingLineIsOneInitTakes(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		place model.Place
		mark  string
		want  string
	}{
		"a place of one text":   {model.Place{ID: "views", Shape: "paths", One: true, Example: `"src/root.tsx"`}, "**/*.tsx", `"**/*.tsx"`},
		"a place of words":      {model.Place{ID: "views", Shape: "words", Example: `["View"]`}, "**/*.tsx", `["View"]`},
		"a mark with no folder": {model.Place{ID: "views", Shape: "paths", Example: `["src/views/**"]`}, "*.tsx", `["**/*.tsx"]`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			book := marksBook()
			book.Vocabulary.Places = []model.Place{c.place}
			at := map[string]sighting{"views": {file: "src/page.tsx", path: c.mark}}
			got := namingLine(book, nil, []string{"views"}, at)
			if !strings.Contains(got, `{"places":{"views":`+c.want+`}}`) {
				t.Errorf("line %s; want %s", got, c.want)
			}
		})
	}
}

// TestInitLooksForMarksInTheProjectsOwnFiles: the look holds the tracked files
// and none of a nested project. Risk: a folder that is checked by its own pin
// makes the outer project ask for a place.
func TestInitLooksForMarksInTheProjectsOwnFiles(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	pin := `{"format":1,"rulebook":"r","version":"1.0.0"}`
	w.SeedRepo(root, porttest.Repo{Index: map[string]string{"a.ts": "", "svc/.gragas/pin.json": pin, "svc/b.tsx": ""}})
	if err := w.Ports().Writer.Replace(root, "svc/.gragas/pin.json", []byte(pin)); err != nil {
		t.Fatal(err)
	}
	got := initLook(t.Context(), w.Ports(), root, func() (port.History, error) { return w.Ports().History, nil })()
	if !slices.Equal(got.paths, []string{"a.ts"}) {
		t.Errorf("paths %v, want a.ts alone", got.paths)
	}
}
