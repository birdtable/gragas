package coreapi

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheSchemaListsEveryTableAQueryCanName: each published table and each of
// the project's is listed once, by name, with every column in its order and
// words for the table and for each column.
// Risk: a table a query answers from is not listed, or is listed as there in a
// rulebook when only a project has it.
func TestTheSchemaListsEveryTableAQueryCanName(t *testing.T) {
	t.Parallel()
	got := SchemaTables("")
	if got.Usage != "" || !slices.IsSortedFunc(got.Tables, func(a, b model.SchemaTable) int { return compareNames(a, b) }) {
		t.Errorf("usage %q, want none and the tables by name", got.Usage)
	}
	listed := map[string]model.SchemaTable{}
	for _, table := range got.Tables {
		listed[table.Name] = table
	}
	for from, tables := range map[string][]contract.Table{model.SchemaOfRulebook: slices.Concat(append(slices.Clone(contract.Tables()), contract.Checkers()), contract.StandingTables(), contract.HistoryTables()), model.SchemaOfProject: contract.ProjectTables()} {
		for _, want := range tables {
			table, ok := listed[want.Name]
			delete(listed, want.Name)
			if !ok || table.From != from || table.Comment == "" || len(table.Columns) != len(want.Columns) {
				t.Errorf("%s = %+v, want it from the %s, with words and %d columns", want.Name, table, from, len(want.Columns))
				continue
			}
			for i, c := range table.Columns {
				if w := want.Columns[i]; c.Name != w.Name || c.Type != string(w.Type) || c.Nullable != w.Nullable || c.Key != slices.Contains(want.PrimaryKey, w.Name) || c.Comment == "" {
					t.Errorf("%s: column %d = %+v, want %s with its type, key and words", want.Name, i, c, w.Name)
				}
			}
		}
	}
	if len(listed) != 0 || len(got.Tables) != len(contract.Tables())+1+len(contract.StandingTables())+len(contract.HistoryTables())+len(contract.ProjectTables()) {
		t.Errorf("%d tables, and none knows %v, want each table once", len(got.Tables), listed)
	}
}

// TestTheSchemaNamesTheViewsAQueryIsOffered: the views are those of the list
// gragas query offers and the tables made from the rulebook's, each once and by
// name, and those of a project's facts are said to be a project's. Asking for a
// view's columns says that a query can read it.
// Risk: a person is told of a view that no query can read, or not told of one.
func TestTheSchemaNamesTheViewsAQueryIsOffered(t *testing.T) {
	t.Parallel()
	want := map[string]string{}
	for _, name := range link.OfferedViews() {
		want[name] = model.SchemaOfProject
	}
	want["rules_in_force"], want["rule_standing"] = model.SchemaOfRulebook, model.SchemaOfRulebook
	for _, table := range contract.CopyTables() {
		want[table.Name] = model.SchemaOfRulebook
	}
	got := map[string]string{}
	views := SchemaTables("").Views
	for _, v := range views {
		got[v.Name] = v.From
		if v.Comment == "" {
			t.Errorf("the view %s has no sentence", v.Name)
		}
	}
	if !maps.Equal(got, want) || len(views) != len(want) || !slices.IsSortedFunc(views, func(a, b model.SchemaView) int { return strings.Compare(a.Name, b.Name) }) {
		t.Errorf("the views are %+v, want these by name: %v", views, want)
	}
	if got := SchemaTables("rule_standing"); !strings.Contains(got.Usage, "a query can read rule_standing") || !strings.Contains(got.Usage, "each rule with its status") {
		t.Errorf("rule_standing = %q, want it said to be read by a query", got.Usage)
	}
}

// TestTheSchemaOfOneTableIsThatTableAlone: a name answers its table, a name no
// table has is a usage that lists the names there are, and a view's name is a
// usage that says a query can read it.
// Risk: a name typed wrong reads as a table with no column, or a view a query
// answers from is said not to be there.
func TestTheSchemaOfOneTableIsThatTableAlone(t *testing.T) {
	t.Parallel()
	if got := SchemaTables("rules"); got.Usage != "" || got.Known != nil || got.Views != nil || len(got.Tables) != 1 || got.Tables[0].Name != "rules" {
		t.Errorf("rules = %+v, want the one table and no other's name", got)
	}
	for _, name := range []string{"ruls", "RULES", " "} {
		if got := SchemaTables(name); got.Usage == "" || len(got.Tables) != 0 || !slices.Contains(got.Known, "rules") || !slices.Contains(got.Known, "files") {
			t.Errorf("%q = %+v, want a usage that lists the tables", name, got)
		}
	}
	for _, name := range []string{"file_rules", "words"} {
		if got := SchemaTables(name); !strings.Contains(got.Usage, "a query can read "+name) || len(got.Tables) != 0 {
			t.Errorf("%q = %+v, want a usage that says a query can read it", name, got)
		}
	}
}
