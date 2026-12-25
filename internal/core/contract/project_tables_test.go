package contract

import (
	"slices"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// TestTheProjectTablesAreNamedAndLinkedToThePublishedOnes: the four tables the
// views read have their names and files, and every key they declare points at
// a table that is declared (the published ones included), so a row naming a
// matcher or a tag that is not there is found by the load. Planted: the project
// tables alone, whose tag_matchers and tags are no table (the links refused).
func TestTheProjectTablesAreNamedAndLinkedToThePublishedOnes(t *testing.T) {
	t.Parallel()
	var names []string
	for _, tb := range ProjectTables() {
		names = append(names, tb.Name)
	}
	slices.Sort(names)
	if want := []string{"file_tags", "files", "glob_files", "package_tags", "packages", "rule_answers", "rule_globs"}; !slices.Equal(names, want) {
		t.Errorf("project tables = %v, want %v", names, want)
	}
	for name, file := range ProjectTableFiles() {
		if file != name+".jsonl" {
			t.Errorf("%s is read from %s, want %s.jsonl", name, file, name)
		}
	}
	if got := dangling(ProjectTables(), append(Tables(), ProjectTables()...)); len(got) != 0 {
		t.Errorf("a key of a project table points at no table: %v", got)
	}
	if got := dangling(ProjectTables(), ProjectTables()); len(got) == 0 {
		t.Error("the project tables alone were taken for closed, though they point at tags and tag_matchers")
	}
	if _, err := ddl.References(append(Tables(), ProjectTables()...)); err != nil {
		t.Errorf("references of the tables: %v", err)
	}
}

// dangling are the tables that the keys of from point at and declared lacks.
func dangling(from, declared []ddl.Table) []string {
	have := map[string]bool{}
	for _, tb := range declared {
		have[tb.Name] = true
	}
	var out []string
	for _, tb := range from {
		for _, fk := range tb.ForeignKeys {
			if !have[fk.Ref] {
				out = append(out, tb.Name+" -> "+fk.Ref)
			}
		}
	}
	return out
}
