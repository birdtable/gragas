package project

import (
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// recordedMember is the member of a checks file's row that asks for a recorded run.
const recordedMember = "recorded"

// recorded refuses what row i of the checks file says for its recorded run. members is the file's own, since a null
// reads as a member left out, and what is left out asks for nothing.
func (c *faults) recorded(what string, h model.HeldCheck, members map[string]any, i int) {
	rows, ok := members["checks"].([]any)
	if !ok || i >= len(rows) {
		return
	}
	row, ok := rows[i].(map[string]any)
	said, asked := row[recordedMember]
	if !ok || !asked {
		return
	}
	if h.Recorded == nil {
		c.fail(what, "recorded is null: write {} to ask for a run that needs no more, or take it out")
		return
	}
	if _, plain := RecordedWords(h.Command); !plain {
		c.fail(what, "command is not one plain command, so no recorded run can be held to it: write one with no operator, quote, variable, pattern or redirection")
	}
	r := h.Recorded
	if given, ok := said.(map[string]any); ok {
		for _, k := range canon.SortedKeys(given) {
			if empty(given[k]) {
				c.fail(what, "recorded.%s holds nothing: write it, or take it out", k)
			}
		}
		c.numbersWritten(what, given, r)
	}
	c.least(what, "recorded.floors", r.Floors)
	c.least(what, "recorded.minimums", r.Minimums)
	c.schemaFiles(what, r)
	c.fieldWords(what, r)
	c.budgets(what, r.RequestBudgets)
	for _, f := range []struct{ name, path string }{
		{"workload", r.Workload}, {"design", r.Design}, {"folder", r.Folder}, {"private", r.Private}, {"shared", r.Shared},
		{"forbidden", r.Forbidden},
	} {
		if f.path != "" {
			c.cited(what, "recorded."+f.name, f.path)
		}
	}
}

// numbersWritten refuses a written number of a row that is under 1. A 0 reads as a number left out, so it is the
// file's own member that says whether one was written.
func (c *faults) numbersWritten(what string, given map[string]any, r *model.HeldRecorded) {
	if _, wrote := given["days_old"]; wrote && r.DaysOld < 1 {
		c.fail(what, "recorded.days_old is under 1: write the most days the data may be old, at least 1")
	}
	if _, wrote := given["longest_wait_millis"]; wrote && r.LongestWaitMillis < 1 {
		c.fail(what, "recorded.longest_wait_millis is under 1: write the longest wait the project allows, at least 1")
	}
}

// budgets refuses a request budget with no page, a span that is none of the spans, a number under 1, and a second row
// of one page and span.
func (c *faults) budgets(what string, rows []model.RequestBudget) {
	held := map[[2]string]bool{}
	for _, b := range rows {
		page := plainWord(b.Page)
		if strings.TrimSpace(b.Page) == "" {
			c.fail(what, "recorded.request_budgets has a row with no page")
		}
		if !slices.Contains(model.RequestSpans(), b.Span) {
			c.fail(what, "recorded.request_budgets: %q is not one of %s", plainWord(b.Span), listOf(model.RequestSpans()))
		}
		if b.Requests < 1 {
			c.fail(what, "recorded.request_budgets: %q is under 1: write the most requests the page may send, at least 1", page)
		}
		if held[[2]string{b.Page, b.Span}] {
			c.fail(what, "recorded.request_budgets has two rows of %q and one span", page)
		}
		held[[2]string{b.Page, b.Span}] = true
	}
}

// fieldWords refuses a source or a form factor of a page's speed that is none of those a record holds.
func (c *faults) fieldWords(what string, r *model.HeldRecorded) {
	if r.Source != "" && !slices.Contains(model.RecordedSources(), r.Source) {
		c.fail(what, "recorded.source: %q is not one of %s", plainWord(r.Source), listOf(model.RecordedSources()))
	}
	c.names(what, "recorded.factors", r.Factors)
	for _, f := range r.Factors {
		if !slices.Contains(model.RecordedFactors(), f) {
			c.fail(what, "recorded.factors: %q is not one of %s", plainWord(f), listOf(model.RecordedFactors()))
		}
	}
}

// schemaFiles refuses the files of a schema's run where one is missing, or is no file of the project's own.
func (c *faults) schemaFiles(what string, r *model.HeldRecorded) {
	c.names(what, "recorded.migrations", r.Migrations)
	for _, p := range r.Migrations {
		c.cited(what, "recorded.migrations", p)
	}
	for _, q := range canon.SortedKeys(r.Queries) {
		if !slices.Contains(model.SchemaQueries(), q) {
			c.fail(what, "recorded.queries: %q is not one of %s", plainWord(q), listOf(model.SchemaQueries()))
		}
		c.cited(what, "recorded.queries", r.Queries[q])
	}
	switch {
	case (len(r.Migrations) == 0) != (len(r.Queries) == 0):
		c.fail(what, "recorded.migrations and recorded.queries go together: write both, or take both out")
	case len(r.Queries) != 0:
		for _, q := range model.SchemaQueries() {
			if r.Queries[q] == "" {
				c.fail(what, "recorded.queries has no %s: write the file of each named query", q)
			}
		}
	}
}

// cited refuses a path outside the project, and one a recorded run could have written itself.
func (c *faults) cited(what, k, p string) {
	c.path(what, k, p)
	if InRecordedRuns(p) {
		c.fail(what, "%s: %q is in the folder of the recorded runs: name a file of the project's own", k, plainWord(p))
	}
}

// InRecordedRuns is whether p lies in a folder of recorded runs, the project's or that of one below it. The letters are
// compared folded, since a disk may take .Gragas for the same folder.
func InRecordedRuns(p string) bool {
	runs, at := strings.Split(model.RecordedRunsDir, "/"), strings.Split(p, "/")
	for i := 0; i+len(runs) <= len(at); i++ {
		if slices.EqualFunc(at[i:i+len(runs)], runs, strings.EqualFold) {
			return true
		}
	}
	return false
}

// RecordedWords is the tool and the arguments of a row's command, as a recorded run has to give them, and false where
// the command is not one plain command: a word a shell would change is never compared as it is written, and a space that
// parts no words in a shell parts none here.
func RecordedWords(command string) ([]string, bool) {
	words := strings.Fields(command)
	if len(words) == 0 || isAssignment(words[0]) || strings.ContainsAny(command, ";|&()<>{}[]$`*?~!#'\"\\") ||
		strings.ContainsFunc(command, unlikeBlank) {
		return nil, false
	}
	return words, true
}

// unlikeBlank is a control character, or a space, that is neither a blank nor a tab.
func unlikeBlank(r rune) bool {
	return r != ' ' && r != '\t' && (unicode.IsSpace(r) || unicode.IsControl(r))
}

// least refuses a number under 1, which would set no bar, and a blank name.
func (c *faults) least(what, k string, numbers map[string]int64) {
	for _, name := range canon.SortedKeys(numbers) {
		if strings.TrimSpace(name) == "" {
			c.fail(what, "%s holds a blank name", k)
		}
		if numbers[name] < 1 {
			c.fail(what, "%s: %q is under 1: write the lowest number the project allows, at least 1", k, plainWord(name))
		}
	}
}

// empty is whether v is a null, or a text, a list or an object that holds nothing.
func empty(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	case map[string]any:
		return len(v) == 0
	}
	return false
}
