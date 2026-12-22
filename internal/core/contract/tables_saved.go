package contract

import "github.com/birdtable/go-sql/ddl"

// savedQueries are the queries a rulebook adds to the ones gragas ships, each
// one SELECT run by its name.
func savedQueries() ddl.Table {
	return ddl.Table{
		Name:    "saved_queries",
		Comment: "saved_queries are the queries the rulebook adds to gragas's own, each run by its name.",
		Columns: []ddl.Column{
			required("name", "what the query is run by"),
			required("description", "what the query answers"),
			required("sql", "the one SELECT that answers it"),
		},
		PrimaryKey: []string{"name"},
	}
}
