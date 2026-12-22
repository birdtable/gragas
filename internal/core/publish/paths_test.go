package publish

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// Risk: a path no export writes taken for one, or a page of its own refused.
func TestAnExportWritesItsOwnPathsAlone(t *testing.T) {
	t.Parallel()
	for _, id := range []string{"go.errors.1", "owner:a b", ".git", "con", "_x", "a."} {
		path, err := docsPath("tags", id)
		if err != nil || !Writes(model.DocsNavMarkdown, path) {
			t.Errorf("the page of %q, %q, is not the export's (%v)", id, path, err)
		}
	}
	for _, path := range []string{"README.md", ".git/config", "rules/.x.md", "rules/a.txt", "rules/a/b.md", "other/a.md", "sidebar.json"} {
		if Writes(model.DocsNavMarkdown, path) {
			t.Errorf("%q is taken for the export's", path)
		}
	}
}
