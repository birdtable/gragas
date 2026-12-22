package link

// FileRules is the query that answers which rules apply to the file at path,
// one row for each scope a rule applies through, and the values it binds. The
// path is a value and never text of the query, so a file's name is not SQL.
func FileRules(path string) (query string, params []any) {
	return `SELECT rule_id, scope_id FROM file_rules WHERE path = ? ORDER BY rule_id, scope_id`, []any{path}
}
