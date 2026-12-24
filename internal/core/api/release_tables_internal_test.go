package coreapi

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoPathOfAParentOrAnImportIsInTheRelease: a rulebook that names its parent
// or an import by a path on a machine releases a rulebook.json with no source
// for it, no byte of the path in any file or in what is printed, and an address
// stands as written.
// Risk: a release names a source that others cannot fetch.
func TestNoPathOfAParentOrAnImportIsInTheRelease(t *testing.T) {
	t.Parallel()
	const parent, imported, address = "/Users/someone/parent.git", "../imported.git", "https://example.com/web.git"
	w := porttest.NewWorld(t)
	root := w.Seed("/rb", map[string]string{"rulebook.json": `{"contract":3,"name":"house","version":"1.0.0","rule_file_dimensions":["language"],"language":"en","kind":"organisation",` +
		`"statement_words":0,"reasoning_words":0,"contribution":"closed","checker_second_reviewer":false,"decision_required":false,` +
		`"trial_releases":1,"review_days":1,"licence_rules":"MIT",` +
		`"extends":[{"other_rulebook":"base","version":"1.0.0","source":"` + parent + `"}],` +
		`"imports":[{"other_rulebook":"go","version":"1.0.0","source":"` + imported + `","takes":["go"]},` +
		`{"other_rulebook":"web","version":"1.0.0","source":"` + address + `","takes":["web"]}]}` + "\n"})
	book := model.Book{Identity: model.RulebookIdentity{
		Extends: &model.Extends{Rulebook: "base", Version: "1.0.0", Source: parent},
		Imports: []model.Import{{Rulebook: "go", Version: "1.0.0", Source: imported}, {Rulebook: "web", Version: "1.0.0", Source: address}},
	}}
	files, err := bookFilesAt(w.Ports().Tree, root, "", book, "1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	said := strings.Join(told(model.Bundle{Book: book}, proofAge{}, release.Bumped{}, nil), "\n")
	all := said
	for _, f := range files {
		all += string(f.Data)
	}
	for _, path := range []string{parent, imported, "someone"} {
		if strings.Contains(all, path) {
			t.Errorf("the release holds or prints %q:\n%s", path, all)
		}
	}
	// the load's own reading of the written row: every key it cannot do without
	// is there, and each source left out is a null, which its column takes
	i := slices.IndexFunc(files, func(f model.File) bool { return f.Path == format.RulebookFile })
	if i < 0 {
		t.Fatalf("no %s is written: %v", format.RulebookFile, files)
	}
	if err := readRulebookRow([]model.StoreFile{{Name: format.RulebookRowFile, Data: files[i].Data}}); err != nil {
		t.Errorf("the load refuses the written row: %v", err)
	}
	row, err := rulebookObject(files[i].Data)
	if err != nil {
		t.Fatal(err)
	}
	var sources []canon.Value
	for _, key := range []string{"extends", "imports"} {
		list, _ := row[key].(canon.Array)
		for _, v := range list {
			pin, _ := v.(canon.Object)
			sources = append(sources, pin["source"])
		}
	}
	if want := []canon.Value{canon.Null{}, canon.Null{}, canon.String(address)}; !reflect.DeepEqual(sources, want) {
		t.Errorf("the sources of the parent and the imports are %v, want %v", sources, want)
	}
	if !slices.ContainsFunc(files, func(f model.File) bool { return strings.Contains(string(f.Data), address) }) {
		t.Errorf("the address %q is left out", address)
	}
	for _, want := range []string{"for its parent base", "for its import go", "rulebook.json", "need an address to fetch"} {
		if !strings.Contains(said, want) {
			t.Errorf("what is printed does not say %q: %q", want, said)
		}
	}
	if strings.Contains(said, "web") {
		t.Errorf("an import named by an address is said: %q", said)
	}
}
