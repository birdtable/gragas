package contract

import (
	"github.com/birdtable/go-sql/ddl"
	"github.com/birdtable/gragas/internal/model"
)

// settings are the settings a rulebook sets for the projects it judges: each
// over gragas's own value, and under a project's setting and a call's flag.
func settings() ddl.Table {
	name := oneOf("name", "the setting", model.SettingNames()...)
	return ddl.Table{
		Name:    "settings",
		Comment: "settings are the settings a rulebook sets for the projects it judges, each over gragas's own value.",
		Columns: []ddl.Column{
			name,
			{Name: "value", Type: ddl.Integer, Check: "value >= 1", Comment: "the setting's value: a number of 1 or more"},
		},
		PrimaryKey: []string{"name"},
	}
}
