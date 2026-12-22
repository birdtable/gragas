package model

// SchemaSchema is the schema number of SchemaTables.
const SchemaSchema = 1

// The two places a table a query names is filled from.
const (
	SchemaOfRulebook = "rulebook"
	SchemaOfProject  = "project"
)

// SchemaTables is what `schema` answers: the tables a query can name, or the
// one it was asked for, by name.
type SchemaTables struct {
	Schema   int           `json:"schema"`
	Contract string        `json:"contract"`
	Command  string        `json:"command"`
	Tables   []SchemaTable `json:"tables"`
	// Views are what else a query can name, by name. They are not told of one
	// table alone.
	Views []SchemaView `json:"views,omitempty"`
	// Usage is set, with Known, for a table there is none of.
	Usage string   `json:"usage,omitempty"`
	Known []string `json:"known,omitempty"`
}

// SchemaView is what a query can name and the store makes from the tables.
type SchemaView struct {
	Name string `json:"name"`
	// Comment is one sentence of what it holds.
	Comment string `json:"comment"`
	// From is as a table's: SchemaOfProject for one that only a project has.
	From string `json:"from"`
}

// SchemaTable is one table: where its rows come from, what it holds, and its
// columns in their order.
type SchemaTable struct {
	Name string `json:"name"`
	// From is SchemaOfRulebook, or SchemaOfProject for a table that is there
	// only when the query is asked in a project.
	From    string         `json:"from"`
	Comment string         `json:"comment"`
	Columns []SchemaColumn `json:"columns"`
}

// SchemaColumn is one column of a table. Key says it is part of the primary
// key, and Nullable that a row may have no value of it.
type SchemaColumn struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Key      bool   `json:"key"`
	Nullable bool   `json:"nullable"`
	Comment  string `json:"comment"`
}
