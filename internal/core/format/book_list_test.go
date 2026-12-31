package format

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestARulebooksFolderHoldsAClosedListOfFiles: a file with no place in the
// folder is refused by name, at its top and below, and a release holds beside
// its tables only the tables it is said to.
// Risk: a folder carries a table gragas works out itself, and its rows are
// read as gragas's own.
func TestARulebooksFolderHoldsAClosedListOfFiles(t *testing.T) {
	t.Parallel()
	file := func(p string) model.Entry { return model.Entry{Path: "book/" + p} }
	rules := file("lang/go/rules/errors.jsonl")
	whole := []model.Entry{rules, file("lang/go/guide.md"), file("pairs/lang.go.1/1/bad.jsonl"), file("plugins/one/1.0.0/testdata/a.jsonl")}
	for _, name := range []string{"rulebook.json", "ids.lock", ".gitattributes", "withdrawn.json", "withdrawn.yaml", "LICENSE", "tags.jsonl", "terms.jsonl", "places.jsonl", "history.jsonl"} {
		whole = append(whole, file(name))
	}
	if err := listed("book", whole, nil); err != nil {
		t.Errorf("a whole folder: %v", err)
	}
	standing := []string{"proof_cells.jsonl"}
	release := []model.Entry{rules, file("changelog.json"), file("package.json"), file("proof_cells.jsonl")}
	if err := listed("book", release, standing); err != nil {
		t.Errorf("a release: %v", err)
	}
	for name, c := range map[string]struct {
		entry   model.Entry
		release []string
	}{
		"a table gragas works out":   {file("proof_cells.jsonl"), nil},
		"another":                    {file("binding_proofs.jsonl"), nil},
		"a third":                    {file("blocked_bindings.jsonl"), nil},
		"an unknown table":           {file("extra.jsonl"), nil},
		"an unknown file":            {file("notes.md"), nil},
		"saved queries":              {file("saved_queries.jsonl"), nil},
		"a tag's search terms":       {file("tag_terms.jsonl"), nil},
		"a name in another case":     {file("Tags.jsonl"), nil},
		"a folder of a table's name": {model.Entry{Path: "book/tags.jsonl", Dir: true}, nil},
		"a link of a table's name":   {model.Entry{Path: "book/tags.jsonl", Link: true}, nil},
		"in a layer's folder":        {file("lang/go/proof_cells.jsonl"), nil},
		"above an example":           {file("pairs/proof_cells.jsonl"), nil},
		"a release's unknown table":  {file("extra.jsonl"), standing},
	} {
		err := listed("book", []model.Entry{rules, c.entry}, c.release)
		if !errors.Is(err, ErrBadTables) || !strings.Contains(err.Error(), c.entry.Path) {
			t.Errorf("%s: %v, want it refused by name", name, err)
		}
		// a commit's link is named as one, as a read on disk names it
		if c.entry.Link && !strings.Contains(err.Error(), "is a link") {
			t.Errorf("%s: %v, want it said to be a link", name, err)
		}
	}
}

// TestTheGitFileAtASourcesTopIsPassedOver: at the top of a linked git worktree
// or a submodule .git is a file, and a rulebook there is read as one whose .git
// is a folder. The plain file of that exact name alone is passed over: a link,
// as the disk lists it and as a commit holds it, a pipe and another case are
// refused by name. Below the top, and in a release folder, what was taken and
// refused before is so still.
// Risk: a rulebook kept in a worktree can't be read; or a link of git's name
// leads a reader out of the folder.
func TestTheGitFileAtASourcesTopIsPassedOver(t *testing.T) {
	t.Parallel()
	rules := model.Entry{Path: "book/lang/go/rules/errors.jsonl"}
	standing := []string{"proof_cells.jsonl"}
	for name, c := range map[string]struct {
		entry   model.Entry
		release []string
		refused bool
	}{
		"the folder":                       {model.Entry{Path: "book/.git", Dir: true}, nil, false},
		"the plain file":                   {model.Entry{Path: "book/.git", Size: 40}, nil, false},
		"a link on the disk":               {model.Entry{Path: "book/.git", Special: true}, nil, true},
		"a link in a commit":               {model.Entry{Path: "book/.git", Link: true}, nil, true},
		"in another case":                  {model.Entry{Path: "book/.GIT"}, nil, true},
		"a name that ends in it":           {model.Entry{Path: "book/a.git"}, nil, true},
		"another of git's names":           {model.Entry{Path: "book/.gitignore"}, nil, true},
		"one level down":                   {model.Entry{Path: "book/lang/.git"}, nil, false},
		"the plain file, of a release":     {model.Entry{Path: "book/.git"}, standing, false},
		"a link, of a release":             {model.Entry{Path: "book/.git", Special: true}, standing, false},
		"a table one level down":           {model.Entry{Path: "book/lang/.git.jsonl"}, nil, true},
		"one level down, of a release":     {model.Entry{Path: "book/lang/.git"}, standing, false},
		"a table of its own, of a release": {model.Entry{Path: "book/.git.jsonl"}, standing, true},
	} {
		err := listed("book", []model.Entry{rules, c.entry}, c.release)
		if refused := errors.Is(err, ErrBadTables) && strings.Contains(err.Error(), c.entry.Path); refused != c.refused || err != nil && !refused {
			t.Errorf("%s: %v, want it refused by name: %v", name, err, c.refused)
		}
	}
}
