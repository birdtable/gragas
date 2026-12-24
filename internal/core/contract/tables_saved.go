package contract

import "github.com/birdtable/go-sql/ddl"

// savedQueries is the row of a query run by its name, one SELECT. The queries
// are those gragas ships: no file of a rulebook's folder adds one.
func savedQueries() ddl.Table {
	return ddl.Table{
		Name:    "saved_queries",
		Comment: "saved_queries is the row of a query run by its name. No file of a rulebook's folder fills it.",
		Columns: []ddl.Column{
			required("name", "what the query is run by"),
			required("description", "what the query answers"),
			required("sql", "the one SELECT that answers it"),
		},
		PrimaryKey: []string{"name"},
	}
}
