package model

// RecordedRunsDir is the folder of a project's recorded runs, from the project's root, one folder for each.
const RecordedRunsDir = ".gragas/runs"

// HeldRecorded is what a project says for the recorded run that shows a rule: a row of the checks file that holds one
// asks for such a run, by the row's own command. Each path but Folder is from the repository's root, as HeldWired.File is.
type HeldRecorded struct {
	// DaysOld is the most days the last day of a figure's data may lie before the day of the run.
	DaysOld int64 `json:"days_old,omitzero"`
	// Design is the file that holds the design a run's pages are shown in.
	Design string `json:"design,omitzero"`
	// Factors is the form factors a page's speed is asked for; none named is each of RecordedFactors.
	Factors []string `json:"factors,omitzero"`
	// Floors is the lowest version of an engine the project allows, by the engine's name, as the engine itself gives it
	// in one whole number: PostgreSQL 16.4 is 160004, not 16.
	Floors map[string]int64 `json:"floors,omitzero"`
	// Forbidden is the file of the packages a part's own build may not link, one a line.
	Forbidden string `json:"forbidden,omitzero"`
	// Folder is the one folder the command may write in, from the folder a run lists its files in and not from the
	// repository's root.
	Folder string `json:"folder,omitzero"`
	// LongestWaitMillis is the longest a client may wait before it connects again.
	LongestWaitMillis int64 `json:"longest_wait_millis,omitzero"`
	// Migrations is the project's whole set of migrations.
	Migrations []string `json:"migrations,omitzero"`
	// Minimums is the least count a store's fixture holds, by the store's name.
	Minimums map[string]int64 `json:"minimums,omitzero"`
	// Private is the file of the path prefixes whose modules stand in no record.
	Private string `json:"private,omitzero"`
	// Queries is the file of each of SchemaQueries.
	Queries map[string]string `json:"queries,omitzero"`
	// RequestBudgets is the most requests a page may send, one row for each page and span.
	RequestBudgets []RequestBudget `json:"request_budgets,omitzero"`
	// Shared is the file of the paths of the modules several projects share.
	Shared string `json:"shared,omitzero"`
	// Source is whose figures of a page's speed count, one of RecordedSources.
	Source string `json:"source,omitzero"`
	// Workload is the workload's file of a program that keeps state.
	Workload string `json:"workload,omitzero"`
}

// RequestBudget is the most requests one page may send in one span, one of RequestSpans.
type RequestBudget struct {
	Page     string `json:"page"`
	Span     string `json:"span"`
	Requests int64  `json:"requests"`
}

// RequestSpans is the spans a page's requests are counted over.
func RequestSpans() []string { return []string{"load", "journey"} }

// RecordedFactors is the form factors a page's speed is recorded for.
func RecordedFactors() []string { return []string{"phone", "desktop"} }

// RecordedSources is where the figures of a page's speed in the field come from: the project's own, or the public report.
func RecordedSources() []string { return []string{"own", "crux"} }

// SchemaQueries is the named queries of a schema's check, all of which a project names and a record holds.
func SchemaQueries() []string {
	return []string{
		"names", "checks", "mandatory-columns", "primary-keys", "references", "audit-columns", "one-of-several-kinds",
	}
}
