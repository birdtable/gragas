package contract

import (
	"os"
	"slices"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// tableNamed is the table called name, and whether there is one.
func tableNamed(tables []ddl.Table, name string) (ddl.Table, bool) {
	for _, tb := range tables {
		if tb.Name == name {
			return tb, true
		}
	}
	return ddl.Table{}, false
}

// refersTo reports whether table has a foreign key from column to ref.refColumn.
func refersTo(tb ddl.Table, column, ref, refColumn string) bool {
	for _, fk := range tb.ForeignKeys {
		if slices.Equal(fk.Columns, []string{column}) && fk.Ref == ref && slices.Equal(fk.RefColumns, []string{refColumn}) {
			return true
		}
	}
	return false
}

// TestADocumentIsFoundByTagAndAppliesWhereTheScopeOfARuleHolds: document_tags
// keys a document to a row of tags, the table a rule's tags are, and
// document_scopes keys it to a row of scopes, the table a rule's scopes are; each
// key is the pair, so a document holds a tag once, and each half is a foreign
// key, so a reference to a missing document, tag or scope is a row ddl.References
// finds. A second scope table is not declared.
// Risk: a guide gets a table of its own scopes, and a scope written for a rule
// stops applying to a guide, or a guide is filed under a tag no rule can hold.
func TestADocumentIsFoundByTagAndAppliesWhereTheScopeOfARuleHolds(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ table, other, ref string }{
		{"document_tags", "tag_id", "tags"},
		{"document_scopes", "scope_id", "scopes"},
	} {
		tb, ok := tableNamed(Tables(), c.table)
		if !ok {
			t.Errorf("no table %s is declared", c.table)
			continue
		}
		if !slices.Equal(tb.PrimaryKey, []string{"document_id", c.other}) {
			t.Errorf("%s has key %v, want document_id and %s", c.table, tb.PrimaryKey, c.other)
		}
		if !refersTo(tb, "document_id", "documents", "document_id") {
			t.Errorf("%s has no foreign key from document_id to documents: a missing document would load", c.table)
		}
		if !refersTo(tb, c.other, c.ref, c.other) {
			t.Errorf("%s has no foreign key from %s to %s: a missing one would load", c.table, c.other, c.ref)
		}
	}
	// A plant whose document_scopes names a second table of scopes.
	planted := ddl.Table{Name: "document_scopes", ForeignKeys: []ddl.ForeignKey{refer("document_scopes_own", "scope_id")}}
	if refersTo(planted, "scope_id", "scopes", "scope_id") {
		t.Error("the plant that refers to its own scope table was taken for one that refers to scopes")
	}
}

// TestTheDocumentTablesCarryAComment: the comment of each table and column is
// the Go comment on its value, as for the other tables (D37).
// Risk: a column is added to a document table with no word on what it holds.
func TestTheDocumentTablesCarryAComment(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("tables_documents.go")
	if err != nil {
		t.Fatal(err)
	}
	if got := uncommented(t, "tables_documents.go", string(src)); len(got) != 0 {
		t.Errorf("no comment on: %v", got)
	}
	if got := uncommented(t, "plant.go", "package p\nimport \"github.com/birdtable/go-sql/ddl\"\nfunc bare() ddl.Table { return ddl.Table{} }\n"); len(got) != 1 {
		t.Errorf("the plant of a table with no comment was found as %v", got)
	}
}
