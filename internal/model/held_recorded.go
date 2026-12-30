package model

// RecordedRunsDir is the folder of a project's recorded runs, from the project's root, one folder for each.
const RecordedRunsDir = ".gragas/runs"

// HeldRecorded is what a project says for the recorded run that shows a rule: a row of the checks file that holds one
// asks for such a run, by the row's own command. Each path but Folder is from the repository's root, as HeldWired.File is.
type HeldRecorded struct {
	// Design is the file that holds the design a run's pages are shown in.
	Design string `json:"design,omitzero"`
	// Floors is the lowest version of an engine the project allows, by the engine's name, as the engine itself gives it
	// in one whole number: PostgreSQL 16.4 is 160004, not 16.
	Floors map[string]int64 `json:"floors,omitzero"`
	// Folder is the one folder the command may write in, from the folder a run lists its files in and not from the
	// repository's root.
	Folder string `json:"folder,omitzero"`
	// Migrations is the project's whole set of migrations.
	Migrations []string `json:"migrations,omitzero"`
	// Minimums is the least count a store's fixture holds, by the store's name.
	Minimums map[string]int64 `json:"minimums,omitzero"`
	// Queries is the file of each of SchemaQueries.
	Queries map[string]string `json:"queries,omitzero"`
	// Workload is the workload's file of a program that keeps state.
	Workload string `json:"workload,omitzero"`
}

// SchemaQueries is the named queries of a schema's check, all of which a project names and a record holds.
func SchemaQueries() []string {
	return []string{
		"names", "checks", "mandatory-columns", "primary-keys", "references", "audit-columns", "one-of-several-kinds",
	}
}
