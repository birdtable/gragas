package contract

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// naturalKeys are the keys that are no <entity>_id because the thing is known
// by what it is: a file by its path, a locked plugin by its name, and another
// rulebook, a tested plugin or a tested adapter by its own, since none has a
// table here.
func naturalKeys() []string {
	return []string{"files.path", "lock_files.path", "lock_tools.path", "lock_plugins.name",
		"project_holds.project", "rulebook_bases.other_rulebook", "rule_aliases.alias", "saved_queries.name",
		"tested_adapters.name", "tested_plugins.name"}
}

// derivedLinks are the references no foreign key can declare: a word's item is
// whatever the asking context read the text from, in a table rebuilt on every
// load and published as no file, the row_id of row_rulebooks is a key in the
// table its table_name says, and a line of allow may name a rule of a base or
// of a layer, which the rulebook's own tables do not hold.
func derivedLinks() []string {
	return []string{"words.item_id", "row_rulebooks.row_id", "rulebook_allows.rule_id", "rulebook_base_allows.rule_id"}
}

// oneRow is whether t holds one row, keyed by only_row.
func oneRow(t ddl.Table) bool { return slices.Equal(t.PrimaryKey, []string{"only_row"}) }

// foreign is whether column is one of a declared foreign key of t.
func foreign(t ddl.Table, column string) bool {
	return slices.ContainsFunc(t.ForeignKeys, func(k ddl.ForeignKey) bool { return slices.Contains(k.Columns, column) })
}

// extends is whether t is one row more about a row of another table: its key
// is one column, and that column is a foreign key.
func extends(t ddl.Table) bool { return len(t.PrimaryKey) == 1 && foreign(t, t.PrimaryKey[0]) }

// entity is what one row of a table is: the last word of its name, without
// its s.
func entity(table string) string {
	return strings.TrimSuffix(table[strings.LastIndex(table, "_")+1:], "s")
}

// namingFaults are the breaks of the naming rule in ts, each as the table or
// table.column it is in and what is wrong there.
func namingFaults(ts []ddl.Table) []string {
	var out []string
	for _, t := range ts {
		if !strings.HasSuffix(t.Name, "s") && !oneRow(t) && !extends(t) {
			out = append(out, t.Name+": a singular table name")
		}
		out = append(out, keyFaults(t)...)
		out = append(out, linkFaults(t)...)
		if attributeValue(t) {
			out = append(out, t.Name+": a free attribute, value table")
		}
	}
	return out
}

// keyFaults is a key of its own that is not named <entity>_id.
func keyFaults(t ddl.Table) []string {
	if len(t.PrimaryKey) != 1 || oneRow(t) || extends(t) {
		return nil
	}
	key := t.PrimaryKey[0]
	if key == entity(t.Name)+"_id" || slices.Contains(naturalKeys(), t.Name+"."+key) {
		return nil
	}
	return []string{t.Name + "." + key + ": a key not named " + entity(t.Name) + "_id"}
}

// linkFaults are the references of t that no foreign key declares, and the
// columns that point at rows of several kinds: one with a kind or a type
// column beside it, or one that two tables are referred to by.
func linkFaults(t ddl.Table) []string {
	var out []string
	has := func(name string) bool {
		return slices.ContainsFunc(t.Columns, func(c ddl.Column) bool { return c.Name == name })
	}
	for _, c := range t.Columns {
		stem, isID := strings.CutSuffix(c.Name, "_id")
		own := slices.Equal(t.PrimaryKey, []string{c.Name})
		if isID && !own && !foreign(t, c.Name) && !slices.Contains(derivedLinks(), t.Name+"."+c.Name) {
			out = append(out, t.Name+"."+c.Name+": a reference that is no declared foreign key")
		}
		refs := map[string]bool{}
		for _, k := range t.ForeignKeys {
			if slices.Equal(k.Columns, []string{c.Name}) {
				refs[k.Ref] = true
			}
		}
		if len(refs) > 1 || isID && !own && (has(stem+"_kind") || has(stem+"_type")) {
			out = append(out, t.Name+"."+c.Name+": a link to several kinds of thing")
		}
	}
	return out
}

// attributeValue is whether a row of t names what its value is of.
func attributeValue(t ddl.Table) bool {
	named := func(names ...string) bool {
		return slices.ContainsFunc(t.Columns, func(c ddl.Column) bool { return slices.Contains(names, c.Name) })
	}
	return named("value") && named("attribute", "key", "name", "property")
}

// TestTheTablesFollowTheNamingRule: the rule, over the ddl values and no SQL text.
// Each break is planted once, beside the real tables, which have none.
// Risk: a table is added that names its rows one way here and another there,
// or holds a link no foreign key declares, and every query over it must know.
func TestTheTablesFollowTheNamingRule(t *testing.T) {
	t.Parallel()
	all := slices.Concat(Tables(), ProjectTables(), CopyTables())
	if got := namingFaults(all); len(got) != 0 {
		t.Errorf("the tables break the naming rule: %v", got)
	}
	for _, key := range append(naturalKeys(), derivedLinks()...) {
		table, column, _ := strings.Cut(key, ".")
		if _, ok := checkOf(all, table, column); !ok {
			t.Errorf("the excepted name %s is no column of a table", key)
		}
	}
	text := func(names ...string) []ddl.Column {
		var out []ddl.Column
		for _, n := range names {
			out = append(out, ddl.Column{Name: n, Type: ddl.Text})
		}
		return out
	}
	to := func(ref, column string) ddl.ForeignKey {
		return ddl.ForeignKey{Columns: []string{column}, Ref: ref, RefColumns: []string{column}}
	}
	for name, plant := range map[string]struct {
		table ddl.Table
		want  string
	}{
		"singular": {
			ddl.Table{Name: "tag", Columns: text("tag_id"), PrimaryKey: []string{"tag_id"}},
			"tag: a singular table name",
		},
		"key": {
			ddl.Table{Name: "widgets", Columns: text("id"), PrimaryKey: []string{"id"}},
			"widgets.id: a key not named widget_id",
		},
		"reference": {
			ddl.Table{Name: "widgets", Columns: text("widget_id", "tool_id"), PrimaryKey: []string{"widget_id"}},
			"widgets.tool_id: a reference that is no declared foreign key",
		},
		"attribute, value": {
			ddl.Table{Name: "settings", Columns: text("attribute", "value")},
			"settings: a free attribute, value table",
		},
		"a kind beside a link": {
			ddl.Table{Name: "marks", Columns: text("target_id", "target_kind"), ForeignKeys: []ddl.ForeignKey{to("rules", "target_id")}},
			"marks.target_id: a link to several kinds of thing",
		},
		"two tables for one column": {
			ddl.Table{Name: "marks", Columns: text("target_id"), ForeignKeys: []ddl.ForeignKey{to("rules", "target_id"), to("tags", "target_id")}},
			"marks.target_id: a link to several kinds of thing",
		},
	} {
		if got := namingFaults([]ddl.Table{plant.table}); !slices.Equal(got, []string{plant.want}) {
			t.Errorf("the plant %q was found as %q, want %q", name, got, plant.want)
		}
	}
}
