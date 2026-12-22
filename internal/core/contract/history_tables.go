package contract

import "github.com/birdtable/go-sql/ddl"

// The history tables hold the lines of a rulebook's history.jsonl for a query.
// A column repeats what its line holds, and nothing is worked out from the
// lines. They are no part of Tables and no file of a rulebook folder, and are
// empty where no history was read.

// HistoryTables is the history tables.
func HistoryTables() []ddl.Table {
	return []ddl.Table{{
		Name: "rule_history",
		Comment: "rule_history is the history, one row a line of history.jsonl; " +
			"it is empty in a project whose release holds no bundle.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Nullable: true, Comment: "the rule the line is about, empty for a line about no rule"},
			{Name: "number", Type: ddl.Integer, Comment: "the line's place in history.jsonl, from 1"},
			{Name: "kind", Type: ddl.Text, Nullable: true, Comment: "what the command did, such as promote"},
			{Name: "at", Type: ddl.Text, Nullable: true, Comment: "when, as UTC text to the second"},
			{Name: "who", Type: ddl.Text, Nullable: true, Comment: "who made the change"},
			{Name: "plan", Type: ddl.Text, Nullable: true, Comment: "the digest of the plan the yes accepted"},
			{Name: "decision", Type: ddl.Text, Nullable: true, Comment: "the decision the line records"},
			{Name: "status_after", Type: ddl.Text, Nullable: true, Comment: "the status after the change"},
		},
		PrimaryKey: []string{"number"},
	}}
}

// HistoryTableFiles is the file each history table is written to and read
// from, by table name.
func HistoryTableFiles() map[string]string {
	out := map[string]string{}
	for _, t := range HistoryTables() {
		out[t.Name] = t.Name + ".jsonl"
	}
	return out
}
