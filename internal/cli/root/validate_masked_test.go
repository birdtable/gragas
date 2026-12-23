package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestValidateSaysNoListedFolderAndWritesTheTrueOne: the finding's file and the
// file to rewrite are under a listed folder; neither is said, and --apply
// writes the file where it is.
//
// Risk: a path added after the report is masked is printed as it is, or the
// masked one is written. Planted: files[i] = w.Path in validate's command.
func TestValidateSaysNoListedFolderAndWritesTheTrueOne(t *testing.T) {
	t.Parallel()
	table := "blivet/tag_matchers.jsonl"
	const edited = "{ \"a\": 1}\n"
	for _, args := range [][]string{{"validate"}, {"validate", "--json"}, {"validate", "--sarif"},
		{"validate", "--apply"}, {"validate", "--apply", "--json"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()
			j := newJournal(t, map[string]string{"blivet/rulebook.jsonl": "{}\n", "blivet/history.jsonl": "", table: edited}, args...)
			j.sc.out.SeedOutside(namesAt(), "blivet\n")
			j.p.Config.NamesFile = namesAt()
			store := porttest.NewWorld(t)
			store.SeedStore(porttest.StoreSeed{Others: func(string) model.StoreRows { return model.StoreRows{} }})
			j.p.World.Store = store.Ports().Store
			var out strings.Builder
			j.p.Stdout = &out
			j.run()
			all := j.told() + sayOf(j) + out.String()
			if strings.Contains(all, "blivet") || !strings.Contains(strings.ReplaceAll(all, `\u003c`, "<"), "<name") {
				t.Errorf("the folder is said, or nothing is:\n%s", all)
			}
			if applies := slices.Contains(args, "--apply"); applies == (j.file(table) == edited) {
				t.Errorf("applying %v, and the file holds %q", applies, j.file(table))
			}
		})
	}
}

// TestValidateSARIFHidesAListedFolderWithASpace: the finding's place hides a
// listed name that its encoding changes, keeps the rest of the path, and is a
// URI reference.
//
// Risk: the list is held to the finished document alone, where the whole place
// gives way to a bare <name>, which is no URI reference. Planted:
// maskValidation leaves a finding's File.
func TestValidateSARIFHidesAListedFolderWithASpace(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"bli vet/rulebook.jsonl": "{}\n", "bli vet/history.jsonl": "",
		"bli vet/tag_matchers.jsonl": "{ \"a\": 1}\n"}, "validate", "--sarif")
	j.sc.out.SeedOutside(namesAt(), "bli vet\n")
	j.p.Config.NamesFile = namesAt()
	store := porttest.NewWorld(t)
	store.SeedStore(porttest.StoreSeed{Others: func(string) model.StoreRows { return model.StoreRows{} }})
	j.p.World.Store = store.Ports().Store
	var out strings.Builder
	j.p.Stdout = &out
	j.run()
	all := j.told() + sayOf(j) + out.String()
	if strings.Contains(all, "bli") || !strings.Contains(out.String(), `"uri": "%3Cname%3E/`) {
		t.Errorf("the folder is said, or its place is not a URI reference:\n%s", all)
	}
}
