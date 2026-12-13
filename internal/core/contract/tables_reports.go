package contract

import "github.com/birdtable/go-sql/ddl"

// reports are the projects' report.json files, one row a project, so the
// organisation's queries read them as data and the store takes no path. body
// is the report as the published schema defines it, kept as it came.
func reports() ddl.Table {
	return ddl.Table{
		Name: "reports",
		Columns: []ddl.Column{
			required("project"),            // the project's own name
			{Name: "body", Type: ddl.JSON}, // the project's report.json, whole
		},
		PrimaryKey: []string{"project"},
	}
}
