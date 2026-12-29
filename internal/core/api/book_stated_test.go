package coreapi_test

// The books many tests of this package share, as values their tables are
// written from: statedBook (book_load_test.go) is the small one.

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func layersOf(parts ...model.Part) model.Structure {
	return model.Structure{Layers: []model.Layer{{Slug: "language", Name: "Language", Parts: parts}}}
}

// twoConcerns is the structure of go with the concerns errors and layout.
func twoConcerns() model.Structure {
	return layersOf(model.Part{Slug: "go", Name: "Go", Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}, {Slug: "layout", Name: "Layout"}}})
}

// projectStructure is the structure of the books projects are checked
// against: go with errors, ts with style.
func projectStructure() model.Structure {
	return layersOf(
		model.Part{Slug: "go", Name: "Go", Concerns: []model.Concern{{Slug: "errors", Name: "Errors"}}},
		model.Part{Slug: "ts", Name: "TypeScript", Concerns: []model.Concern{{Slug: "style", Name: "Style"}}})
}

// projectSources is the one source the project books cite; promotedSources is
// it without attribution or the day it was verified.
func projectSources() []model.Source {
	s := promotedSources()
	s[0].Attribution, s[0].Verified = "The Go authors", "2026-11-01"
	return s
}

func promotedSources() []model.Source {
	return []model.Source{{Slug: "effective-go", Kind: "guide", Title: "Effective Go", Locator: "https://go.dev/doc/effective_go"}}
}

// ruleValue is one rule of the fixture book with a rung 0 binding of tool,
// key.
func ruleValue(id, status, tool, key string) model.Rule {
	r := model.Rule{ID: model.RuleID(id), Statement: "Hold " + key + ".", Strength: model.Must, Status: model.Status(status), Origin: model.Authored,
		Bindings: []model.Binding{{Tool: tool, Target: model.TargetConfig, Key: key, Severity: model.SeverityError, RunPoint: model.RunPush}}}
	if status == "retired" {
		r.ReplacedBy = "go.errors.1"
	}
	if status != "proposed" {
		r.Sources = []model.Citation{{Ref: "effective-go", Backs: model.BacksStatement}}
	}
	return r
}

// projectBook is the book projects are checked against, with rules.
func projectBook(rules ...model.Rule) model.Book {
	return model.Book{Identity: statedBook().Identity, Structure: projectStructure(), Sources: projectSources(), Rules: rules}
}

// releaseStated is the files of a book with identity whose one rule binds key
// of lint-a.
func releaseStated(identity model.RulebookIdentity, key string) map[string]string {
	b := projectBook(ruleValue("go.errors.1", "active", "lint-a", key))
	b.Identity = identity
	return porttest.BookFiles(b)
}

// testedIdentity is statedBook's identity with a tested set that holds lint-a
// at 2.5.0 and asks for the engine minimum given.
func testedIdentity(minEngine string) model.RulebookIdentity {
	id := statedBook().Identity
	id.Tested = &model.Tested{Tools: []model.Version{{Name: "lint-a", Version: "2.5.0"}}, MinEngine: minEngine}
	return id
}

// projectOfBook is projectOf for a stated book: book is seeded as its tables
// and the project with files, and it pins the parts.
func projectOfBook(t *testing.T, book model.Book, files map[string]string, parts ...string) (projWorld, project.Loaded) {
	t.Helper()
	w := tableWorld(t)
	seeded := w.Seed("book", porttest.BookFiles(book))
	root := w.Seed("proj", files)
	return projWorld{w, seeded, root}, project.Loaded{Root: root, Rulebook: seeded, PinPath: ".gragas/pin.json", Pin: model.Pin{Rulebook: "example", Source: "book", Tags: model.DeclaredTags(parts, nil), Format: 1}}
}

// The shared books load with no finding, so a finding a test meets is one it
// planted.
func TestTheSharedStatedBooksLoadWithNoFinding(t *testing.T) {
	t.Parallel()
	b := projectBook(ruleValue("go.errors.1", "active", "lint-a", "k"), ruleValue("go.errors.2", "retired", "lint-a", "j"),
		ruleValue("go.errors.3", "proposed", "lint-a", "i"))
	b.Identity = testedIdentity("0.1.0")
	concerns := statedBook()
	concerns.Structure, concerns.Sources = twoConcerns(), promotedSources()
	w, l := projectOfBook(t, b, map[string]string{"a.json": "{}\n"}, "go")
	for name, root := range map[string]model.Root{
		"project": l.Rulebook, "release": w.Seed("release", releaseStated(statedBook().Identity, "k")),
		"two concerns": w.Seed("concerns", porttest.BookFiles(concerns)),
	} {
		r, err := coreapi.LoadBook(t.Context(), w.Ports(), root)
		if err != nil || len(r.Findings) != 0 || len(r.Book.Rules) == 0 {
			t.Errorf("%s: %d rules, %+v, %v", name, len(r.Book.Rules), r.Findings, err)
		}
	}
}

// releaseBound is releaseStated at testedIdentity, the one binding of key
// changed by edit before the tables are written.
func releaseBound(key string, edit func(*model.Binding)) map[string]string {
	b := projectBook(ruleValue("go.errors.1", "active", "lint-a", key))
	b.Identity = testedIdentity("0.1.0")
	edit(&b.Rules[0].Bindings[0])
	return porttest.BookFiles(b)
}
