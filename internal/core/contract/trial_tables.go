package contract

import "github.com/birdtable/go-sql/ddl"

// trialTable is rule_trials, the releases that shipped each rule on trial, for
// a query to list. Its rule_id is no foreign key, so a row is no claim a load
// has to hold.
func trialTable() ddl.Table {
	return ddl.Table{
		Name: "rule_trials",
		Comment: "rule_trials holds one row for each release that shipped a rule that is on trial now: " +
			"in a rulebook's folder, each release tag of the clone whose history left the rule on trial; " +
			"in a project, what the pinned release's trials.json lists, or its bundle.json where it has none, so it is empty where the release lists none, " +
			"and where the project pins a folder. Where a rulebook's releases cannot be counted, a query that reads it says why.",
		Columns: []ddl.Column{
			{Name: "rule_id", Type: ddl.Text, Comment: "a rule on trial"},
			{Name: "version", Type: ddl.Text, Comment: "the version of a release that shipped it on trial, with no v"},
			{Name: "number", Type: ddl.Integer, Comment: "the release's place among those of the rule, from 1, in release order"},
		},
		PrimaryKey: []string{"rule_id", "version"},
	}
}
