package model

// DocsExport is how an export of the docs pages ended.
type DocsExport struct {
	Schema int  `json:"schema"`
	Word   Word `json:"word"`
	// Rules is the number of rules that have a page.
	Rules   int      `json:"rules"`
	Written []string `json:"written"`
	Removed []string `json:"removed"`
	// Edited are the files replaced although somebody had edited them, and
	// Left those of no rule any more that stay because somebody had.
	Edited   []string  `json:"edited"`
	Left     []string  `json:"left"`
	Findings []Finding `json:"findings"`
	// NotJudged says, of a folder the pin leaves out of the check of exports,
	// that check won't judge what was written into it.
	NotJudged string `json:"not_judged,omitempty"`
	// Why and Hint say why a run that did not export ended as it did.
	Why  string `json:"why,omitempty"`
	Hint string `json:"hint,omitempty"`
}

// DocsExportSchema is the schema number of DocsExport.
const DocsExportSchema = 1
