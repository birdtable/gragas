package store

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// ruleSchema is the rules themselves, as a rule line holds them: the reasoning
// is four typed columns. What a rule is tagged with, scoped by, exempt from,
// cites and relates to are tables of their own, split from its line at load. A
// rule's part and concern are not columns: they are its rule_tags, and the
// part comes by implies. rulebook is the one row that says how the rulebook is
// laid out in files: rule_file_dimensions are the dimensions, in order, whose
// tag names a rule's folder and file.
const ruleSchema = `
CREATE TABLE IF NOT EXISTS rules (
  rule_id VARCHAR PRIMARY KEY CHECK (rule_id <> ''),
  statement VARCHAR NOT NULL CHECK (statement <> ''),
  strength VARCHAR NOT NULL CHECK (strength IN ('must', 'should', 'may')),
  status VARCHAR NOT NULL CHECK (status IN ('active', 'proposed', 'trial', 'retired')),
  origin VARCHAR NOT NULL CHECK (origin IN ('authored', 'migrated')),
  replaced_by_rule_id VARCHAR CHECK (replaced_by_rule_id <> ''));
CREATE TABLE IF NOT EXISTS rule_reasoning (
  rule_id VARCHAR PRIMARY KEY REFERENCES rules (rule_id),
  definition VARCHAR NOT NULL CHECK (definition <> ''),
  pros VARCHAR[] NOT NULL,
  cons VARCHAR[] NOT NULL,
  decision VARCHAR CHECK (decision <> ''));
CREATE TABLE IF NOT EXISTS rulebook (
  only_row BOOLEAN PRIMARY KEY DEFAULT true CHECK (only_row),
  rule_file_dimensions VARCHAR[] NOT NULL);
CREATE TABLE IF NOT EXISTS rule_sources (
  rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  backs VARCHAR NOT NULL CHECK (backs IN ('statement', 'check')),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, source_id, backs));
CREATE TABLE IF NOT EXISTS rule_relations (
  rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  related_rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  relation VARCHAR NOT NULL CHECK (relation <> ''),
  PRIMARY KEY (rule_id, related_rule_id, relation))`

// vocabularySchema is the tables a rule is scoped by. A name from data is a row
// value, never a table or a column (D30), and every key is <entity>_id (D37).
// A table is added by a new statement here, never by reshaping one that is there.
const vocabularySchema = `
CREATE TABLE IF NOT EXISTS dimensions (
  dimension_id VARCHAR PRIMARY KEY CHECK (dimension_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  is_required BOOLEAN NOT NULL DEFAULT false);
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
  matcher_kind VARCHAR NOT NULL CHECK (matcher_kind IN ('path', 'file_present', 'dependency', 'declared')),
  pattern VARCHAR,
  pattern_regex VARCHAR,
  name VARCHAR,
  CHECK ((matcher_kind IN ('dependency', 'declared') AND name IS NOT NULL AND name <> '')
      OR (matcher_kind NOT IN ('dependency', 'declared') AND pattern IS NOT NULL AND pattern <> '' AND pattern_regex IS NOT NULL)));
CREATE TABLE IF NOT EXISTS saved_queries (
  saved_query_id VARCHAR PRIMARY KEY CHECK (saved_query_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''),
  query VARCHAR NOT NULL CHECK (query <> ''));
CREATE TABLE IF NOT EXISTS settings (
  only_row BOOLEAN PRIMARY KEY DEFAULT true CHECK (only_row),
  size_guard VARCHAR NOT NULL CHECK (size_guard <> ''));`

// scopeSchema is the links from rules to the tags that scope them. The
// repository is a scope like any other (D33): every rule applies through
// rule_scopes.
const scopeSchema = `
CREATE TABLE IF NOT EXISTS scopes (
  scope_id VARCHAR PRIMARY KEY CHECK (scope_id <> ''),
  description VARCHAR NOT NULL CHECK (description <> ''));
CREATE TABLE IF NOT EXISTS scope_tags (
  scope_id VARCHAR NOT NULL REFERENCES scopes (scope_id),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  is_excluded BOOLEAN NOT NULL,
  PRIMARY KEY (scope_id, tag_id));
CREATE TABLE IF NOT EXISTS rule_scopes (
  rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  scope_id VARCHAR NOT NULL REFERENCES scopes (scope_id),
  PRIMARY KEY (rule_id, scope_id));
CREATE TABLE IF NOT EXISTS rule_tags (
  rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  tag_id VARCHAR NOT NULL REFERENCES tags (tag_id),
  PRIMARY KEY (rule_id, tag_id));
CREATE SEQUENCE IF NOT EXISTS exemption_ids;
CREATE TABLE IF NOT EXISTS exemptions (
  exemption_id BIGINT PRIMARY KEY DEFAULT nextval('exemption_ids'),
  rule_id VARCHAR NOT NULL REFERENCES rules (rule_id),
  scope_id VARCHAR NOT NULL REFERENCES scopes (scope_id),
  reason VARCHAR NOT NULL CHECK (reason <> ''),
  UNIQUE (rule_id, scope_id));
CREATE TABLE IF NOT EXISTS exemption_sources (
  rule_id VARCHAR NOT NULL,
  scope_id VARCHAR NOT NULL,
  source_id VARCHAR NOT NULL CHECK (source_id <> ''),
  location VARCHAR CHECK (location <> ''),
  says VARCHAR CHECK (says <> ''),
  PRIMARY KEY (rule_id, scope_id, source_id),
  FOREIGN KEY (rule_id, scope_id) REFERENCES exemptions (rule_id, scope_id));`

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

// viewSchema answers which rules apply. The level of a tag comes from the
// evidence of its matchers: a tag a path matcher gives is per file, any other
// is per package. A scope with at least one per-file tag is judged for each
// file; any other is judged for each package. file_rules holds every rule that
// applies to a file, through a per-file scope or a per-package one, a row for
// each scope that held and its level (derived, never stored); package_rules
// holds the package-level ones for an ask with no file. A scope holds when every required tag is in the context and
// no excluded tag is; a rule applies through one of its scopes unless the scope
// of one of its exemptions holds there. tag_closure is what a tag implies.
const viewSchema = `
CREATE OR REPLACE VIEW tag_levels AS
SELECT t.tag_id, coalesce(bool_or(m.matcher_kind = 'path'), false) AS is_file
FROM tags t LEFT JOIN tag_matchers m USING (tag_id) GROUP BY t.tag_id;
CREATE OR REPLACE VIEW tag_closure AS
WITH RECURSIVE c (tag_id, implied_tag_id) AS (
  SELECT tag_id, related_tag_id FROM tag_relations WHERE relation = 'implies'
  UNION SELECT c.tag_id, r.related_tag_id FROM c JOIN tag_relations r ON r.tag_id = c.implied_tag_id AND r.relation = 'implies')
SELECT * FROM c;
CREATE OR REPLACE VIEW scope_needs AS
SELECT st.scope_id, count(*) FILTER (WHERE NOT st.is_excluded) AS required_count, bool_or(l.is_file) AS is_file
FROM scope_tags st JOIN tag_levels l USING (tag_id) GROUP BY st.scope_id;
CREATE OR REPLACE VIEW file_context AS
SELECT path, tag_id FROM file_tags
UNION SELECT f.path, p.tag_id FROM files f JOIN package_tags p USING (package_id);
CREATE OR REPLACE VIEW file_scopes AS
SELECT c.path, st.scope_id
FROM scope_tags st JOIN file_context c USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE n.is_file
GROUP BY c.path, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0;
CREATE OR REPLACE VIEW package_scopes AS
SELECT p.package_id, st.scope_id
FROM scope_tags st JOIN package_tags p USING (tag_id) JOIN scope_needs n USING (scope_id)
WHERE NOT n.is_file
GROUP BY p.package_id, st.scope_id, n.required_count
HAVING count(*) FILTER (WHERE NOT st.is_excluded) = n.required_count AND count(*) FILTER (WHERE st.is_excluded) = 0;
CREATE OR REPLACE VIEW file_holds AS
SELECT path, scope_id, 'file' AS level FROM file_scopes
UNION ALL SELECT f.path, x.scope_id, 'package' FROM package_scopes x JOIN files f USING (package_id);
CREATE OR REPLACE VIEW file_rules AS
SELECT h.path, rs.rule_id, h.scope_id, h.level
FROM file_holds h JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN file_holds x ON x.scope_id = e.scope_id AND x.path = h.path WHERE e.rule_id = rs.rule_id);
CREATE OR REPLACE VIEW package_rules AS
SELECT ps.package_id, rs.rule_id, ps.scope_id
FROM package_scopes ps JOIN rule_scopes rs USING (scope_id)
WHERE NOT EXISTS (SELECT 1 FROM exemptions e JOIN package_scopes x ON x.scope_id = e.scope_id AND x.package_id = ps.package_id WHERE e.rule_id = rs.rule_id);`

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
			b.WriteString(regexp.QuoteMeta(pattern[i : i+1]))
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

// Check lists what the table constraints cannot say, one line each; none is a
// pass: a scope that requires no tag (D33), a tag whose matchers are of two
// levels, an implies row that crosses levels, a required dimension no project
// can declare a tag of, and a package missing a tag of a required dimension
// (the answer then names what to declare, never a partial one).
func (s *Store) Check(ctx context.Context) (out []string, err error) {
	for _, q := range []string{
		`SELECT 'scope ' || s.scope_id || ' (' || s.description || ') requires no tag' FROM scopes s
			WHERE NOT EXISTS (SELECT 1 FROM scope_tags st WHERE st.scope_id = s.scope_id AND NOT st.is_excluded) ORDER BY s.scope_id`,
		`SELECT 'tag ' || tag_id || ' has path matchers and package matchers' FROM tag_matchers
			GROUP BY tag_id HAVING bool_or(matcher_kind = 'path') AND bool_or(matcher_kind <> 'path') ORDER BY tag_id`,
		`SELECT 'implies ' || r.tag_id || ' -> ' || r.related_tag_id || ' crosses from one level to the other'
			FROM tag_relations r JOIN tag_levels a ON a.tag_id = r.tag_id JOIN tag_levels b ON b.tag_id = r.related_tag_id
			WHERE r.relation = 'implies' AND a.is_file <> b.is_file ORDER BY 1`,
		`SELECT 'dimension ' || d.dimension_id || ' is required but no declared matcher gives a tag of it' FROM dimensions d
			WHERE d.is_required AND NOT EXISTS (SELECT 1 FROM tag_matchers m JOIN tags t USING (tag_id)
				WHERE t.dimension_id = d.dimension_id AND m.matcher_kind = 'declared') ORDER BY 1`,
		`SELECT 'package ' || p.path || ' declares no tag of the required dimension ' || d.dimension_id FROM packages p CROSS JOIN dimensions d
			WHERE d.is_required AND NOT EXISTS (SELECT 1 FROM package_tags pt JOIN tags t USING (tag_id)
				WHERE pt.package_id = p.package_id AND t.dimension_id = d.dimension_id) ORDER BY 1`,
	} {
		lines, err := s.lines(ctx, q)
		if err != nil {
			return nil, err
		}
		out = append(out, lines...)
	}
	return out, nil
}

func (s *Store) lines(ctx context.Context, q string) (out []string, err error) {
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: check: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("store: check: %w", err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: check: %w", err)
	}
	return out, nil
}
