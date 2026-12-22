package contract

import "github.com/birdtable/go-sql/ddl"

// reports are the projects' report.json files, one row a project, so that
// queries over many projects read them as data and the store takes no path.
func reports() ddl.Table {
	return ddl.Table{
		Name:    "reports",
		Comment: "reports are the projects' report.json files, one row a project.",
		Columns: []ddl.Column{
			required("project", "the name the project's report is kept under"),
			{Name: "body", Type: ddl.JSON, Comment: "the project's report.json, whole"},
		},
		PrimaryKey: []string{"project"},
	}
}
