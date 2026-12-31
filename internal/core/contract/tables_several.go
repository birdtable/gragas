package contract

import "github.com/birdtable/go-sql/ddl"

// rowRulebooks says which rulebook a row of the joined tables is from, in a
// project on several rulebooks. A project on one has no row of it.
func rowRulebooks() ddl.Table {
	return ddl.Table{
		Name: "row_rulebooks",
		Comment: "row_rulebooks names the rulebooks of a rule, and of each row that two rulebooks hold under one key " +
			"with two contents. It is empty in a project on one rulebook.",
		Columns: []ddl.Column{
			required("table_name", "the table the row is of"),
			required("row_id", "the row's key in that table, its values parted by a space"),
			required("rulebook", "a rulebook that holds the row"),
			{Name: "content", Type: ddl.JSON, Nullable: true, Comment: "the row as that rulebook holds it, where the rulebooks differ; null otherwise"},
		},
		PrimaryKey: []string{"table_name", "row_id", "rulebook"},
	}
}
