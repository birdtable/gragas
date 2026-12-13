package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// vocabularySchema is the tables a rule is scoped by. A name from data is a row
// value, never a table or a column (D30), and every key is <entity>_id (D37).
// A table is added by a new statement here, never by reshaping one that is there.
const vocabularySchema = `
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id VARCHAR PRIMARY KEY CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''));
CREATE TABLE IF NOT EXISTS tags (
  tag_id VARCHAR PRIMARY KEY CHECK (tag_id <> ''),
  dimension_id VARCHAR NOT NULL REFERENCES dimensions (dimension_id),
  description VARCHAR NOT NULL CHECK (description <> ''));
CREATE TABLE IF NOT EXISTS tag_relations (
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  related_tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  relation VARCHAR NOT NULL CHECK (relation IN ('implies')),
  PRIMARY KEY (tag_id, related_tag_id, relation));
CREATE SEQUENCE IF NOT EXISTS tag_matcher_ids;
CREATE TABLE IF NOT EXISTS tag_matchers (
  matcher_id BIGINT PRIMARY KEY DEFAULT nextval('tag_matcher_ids'),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  matcher_kind VARCHAR NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency')),
  pattern VARCHAR,
  pattern_regex VARCHAR,
  name VARCHAR,
  CHECK ((matcher_kind = 'dependency' AND name IS NOT NULL AND name <> '')
      OR (matcher_kind <> 'dependency' AND pattern IS NOT NULL AND pattern <> '' AND pattern_regex IS NOT NULL)));
CREATE TABLE IF NOT EXISTS saved_queries (
  saved_query_id VARCHAR PRIMARY KEY CHECK (saved_query_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  query VARCHAR NOT NULL CHECK (query <> ''));
CREATE TABLE IF NOT EXISTS settings (
  setting_id VARCHAR PRIMARY KEY CHECK (setting_id <> ''),
  value VARCHAR NOT NULL);`

// scopeSchema is the links from rules to the tags that scope them. The
// repository is a scope like any other (D33): every rule applies through
// rule_scopes.
const scopeSchema = `
CREATE SEQUENCE IF NOT EXISTS scope_ids;
CREATE TABLE IF NOT EXISTS scopes (
  scope_id BIGINT PRIMARY KEY DEFAULT nextval('scope_ids'),
  description VARCHAR NOT NULL CHECK (description <> ''));
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id BIGINT NOT NULL REFERENCES scopes (scope_id),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  is_excluded BOOLEAN NOT NULL,
  PRIMARY KEY (scope_id, tag_id));
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id VARCHAR NOT NULL REFERENCES rules (id),
  scope_id BIGINT NOT NULL REFERENCES scopes (scope_id),
  PRIMARY KEY (rule_id, scope_id));
CREATE TABLE IF NOT EXISTS exemptions (
  rule_id VARCHAR NOT NULL REFERENCES rules (id),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  PRIMARY KEY (rule_id, tag_id));`

// factSchema is what the adapters read from a project. It is derived, so it
// lives in the machine-cache copy and is never the truth.
const factSchema = `
CREATE TABLE IF NOT EXISTS packages (
  package_id BIGINT PRIMARY KEY,
  path VARCHAR NOT NULL CHECK (path <> ''));
CREATE TABLE IF NOT EXISTS dependencies (
  package_id BIGINT NOT NULL REFERENCES packages (package_id),
  name VARCHAR NOT NULL CHECK (name <> ''),
  version VARCHAR NOT NULL,
  PRIMARY KEY (package_id, name));
CREATE TABLE IF NOT EXISTS package_tags (
  package_id BIGINT NOT NULL REFERENCES packages (package_id),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  origin VARCHAR NOT NULL CHECK (origin <> ''),
  PRIMARY KEY (package_id, tag_id));
CREATE TABLE IF NOT EXISTS files (
  path VARCHAR PRIMARY KEY CHECK (path <> ''),
  package_id BIGINT NOT NULL REFERENCES packages (package_id));
CREATE TABLE IF NOT EXISTS file_tags (
  path VARCHAR NOT NULL REFERENCES files (path),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  matcher_id BIGINT NOT NULL REFERENCES tag_matchers (matcher_id),
  PRIMARY KEY (path, tag_id));`

// viewSchema answers which rules apply. A scope that requires at least one
// file tag is judged for each file and lands in file_rules; a scope with none
// is judged for each package and lands in package_rules. A scope holds when
// every required tag is in the context and no excluded tag is; a rule applies
// through one of its scopes unless an exemption's tag is in the context.
const viewSchema = `
CREATE OR REPLACE VIEW scope_needs AS
SELECT st.scope_id, count(*) AS required_count, count(*) FILTER (WHERE t.dimension_id = 'file') AS file_count
FROM scope_tags st JOIN tags t USING (tag_id) WHERE NOT st.is_excluded GROUP BY st.scope_id;
CREATE OR REPLACE VIEW file_context AS
SELECT path, tag_id FROM file_tags
UNION SELECT f.path, p.tag_id FROM files f JOIN package_tags p USING (package_id);
CREATE OR REPLACE VIEW file_scopes AS
SELECT c.path, st.scope_id
FROM scope_tags st JOIN file_context c USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE n.file_count > 0
GROUP BY c.path, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0;
CREATE OR REPLACE VIEW file_rules AS
SELECT fs.path, rs.rule_id, fs.scope_id
FROM file_scopes fs JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN file_context c ON c.tag_id = e.tag_id AND c.path = fs.path WHERE e.rule_id = rs.rule_id);
CREATE OR REPLACE VIEW package_scopes AS
SELECT p.package_id, st.scope_id
FROM scope_tags st JOIN package_tags p USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE n.file_count = 0
GROUP BY p.package_id, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0;
CREATE OR REPLACE VIEW package_rules AS
SELECT ps.package_id, rs.rule_id, ps.scope_id
FROM package_scopes ps JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN package_tags pt ON pt.tag_id = e.tag_id AND pt.package_id = ps.package_id WHERE e.rule_id = rs.rule_id);`

// GlobRegex is the regular expression for a path pattern in the meaning the
// harnesses use: a * stops at a /, a ? is one character that is no /, **/
// matches no directory or more, and a ** that ends the pattern matches the
// rest. DuckDB's own GLOB treats a / as an ordinary character, so a root file
// is missed by **/go.mod and a/b/c.go is held by *.go; the pattern is turned
// into this expression and matched with regexp_full_match.
func GlobRegex(pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; {
		case strings.HasPrefix(pattern[i:], "**/"):
			b.WriteString(`(?:.*/)?`)
			i += 2
		case strings.HasPrefix(pattern[i:], "**"):
			b.WriteString(`.*`)
			i++
		case c == '*':
			b.WriteString(`[^/]*`)
		case c == '?':
			b.WriteString(`[^/]`)
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// AddMatcher adds a tag matcher of the kind path or file_present for a pattern,
// with its expression made by GlobRegex.
func (s *Store) AddMatcher(ctx context.Context, tagID, kind, pattern string) error {
	if kind == "dependency" {
		return errors.New("store: a dependency matcher is named, not patterned")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO tag_matchers (tag_id, matcher_kind, pattern, pattern_regex) VALUES (?, ?, ?, ?)`,
		tagID, kind, pattern, GlobRegex(pattern)); err != nil {
		return fmt.Errorf("store: add matcher %q: %w", pattern, err)
	}
	return nil
}

// TagFiles gives each file the tags of the path matchers its path matches.
func (s *Store) TagFiles(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO file_tags
		SELECT f.path, m.tag_id, m.matcher_id FROM files f
		JOIN tag_matchers m ON m.matcher_kind = 'path' AND regexp_full_match(f.path, m.pattern_regex)`); err != nil {
		return fmt.Errorf("store: tag files: %w", err)
	}
	return nil
}

// Check lists what the table constraints cannot say: a scope that holds no tag
// to require is refused (D33), and so is a scope that excludes tags but requires
// none. Each finding is one line; none is a pass.
func (s *Store) Check(ctx context.Context) (out []string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.scope_id, s.description FROM scopes s
		WHERE NOT EXISTS (SELECT 1 FROM scope_tags st WHERE st.scope_id = s.scope_id AND NOT st.is_excluded) ORDER BY s.scope_id`)
	if err != nil {
		return nil, fmt.Errorf("store: check: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	for rows.Next() {
		var id int64
		var d string
		if err := rows.Scan(&id, &d); err != nil {
			return nil, fmt.Errorf("store: check: %w", err)
		}
		out = append(out, fmt.Sprintf("scope %d (%s) requires no tag", id, d))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: check: %w", err)
	}
	return out, nil
}
