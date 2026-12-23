package contract

import "github.com/birdtable/go-sql/ddl"

// conflictTable is entry_conflicts, the open entry conflicts for a query to
// list: the facts of each as columns, and the finding check makes of it. Its
// rule_id is no foreign key, so a row is no claim a load has to hold.
func conflictTable() ddl.Table {
	return ddl.Table{
		Name: "entry_conflicts",
		Comment: "entry_conflicts holds the open conflicts of a rulebook's own files, one row for each rule in one; " +
			"in a project it is always empty, since a release is refused with one and a pinned folder's chain is not read.",
		Columns: []ddl.Column{
			{Name: "n", Type: ddl.Integer, Comment: "the conflict's number, from 1, in the order its entry first appears in the rules"},
			{Name: "rule_id", Type: ddl.Text, Comment: "a rule in the conflict"},
			{Name: "tool", Type: ddl.Text, Comment: "the tool of the entry"},
			{Name: "target", Type: ddl.Text, Comment: "the target of the entry, that of the first binding of it"},
			{Name: "key", Type: ddl.Text, Comment: "the tool's entry"},
			{Name: "differs", Type: ddl.List, Comment: "what the bindings differ in, of value, options, severity and owner"},
			{Name: "message", Type: ddl.Text, Comment: "the conflict as check's finding says it"},
			{Name: "fix", Type: ddl.Text, Comment: "the command line check offers as the fix"},
		},
		PrimaryKey: []string{"n", "rule_id"},
	}
}
