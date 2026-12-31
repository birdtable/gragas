package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoPathOfABaseIsInTheRelease: a rulebook that names its base by a path on
// a machine releases a rulebook.json with no source for it, no byte of the path
// in any file or in what is printed, and an address stands as written.
// Risk: a release names a source that others cannot fetch.
func TestNoPathOfABaseIsInTheRelease(t *testing.T) {
	t.Parallel()
	const local, address = "/work/someone/base.git", "https://example.com/base.git"
	for source, held := range map[string]bool{local: false, address: true} {
		w := porttest.NewWorld(t)
		root := w.Seed("/rb", map[string]string{"rulebook.json": `{"contract":3,"name":"house","version":"1.0.0","rule_file_dimensions":["language"],"language":"en","kind":"organisation",` +
			`"statement_words":0,"reasoning_words":0,"contribution":"closed","checker_second_reviewer":false,"decision_required":false,` +
			`"trial_releases":1,"review_days":1,"licence_rules":"MIT",` +
			`"base":{"name":"base","version":"1.0.0","source":"` + source + `","fingerprint":""}}` + "\n"})
		book := model.Book{Identity: model.RulebookIdentity{Base: &model.Base{Name: "base", Version: "1.0.0", Source: source}}}
		files, err := bookFilesAt(w.Ports().Tree, root, "", book, "1.1.0")
		if err != nil {
			t.Fatal(err)
		}
		all := strings.Join(told(model.Bundle{Book: book}, proofAge{}, release.Bumped{}, nil), "\n")
		for _, f := range files {
			all += string(f.Data)
		}
		if strings.Contains(all, source) != held || (!held && strings.Contains(all, "someone")) {
			t.Errorf("a base at %q: the release holds or prints it %v:\n%s", source, !held, all)
		}
	}
}
