package contract

import "github.com/birdtable/go-sql/ddl"

// projectHolds are the projects' holds.json files, one row a project, so that
// queries over many projects read them as data and the store takes no path.
func projectHolds() ddl.Table {
	return ddl.Table{
		Name:    "project_holds",
		Comment: "project_holds are the projects' holds.json files, one row a project.",
		Columns: []ddl.Column{
			required("project", "the name the project's holds file is kept under"),
			{Name: "body", Type: ddl.JSON, Comment: "the project's holds.json, whole"},
		},
		PrimaryKey: []string{"project"},
	}
}
