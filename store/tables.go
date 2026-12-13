package store

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/birdtable/go-files/write"
)

// The vocabulary and scoping tables are the truth in files (D16, D25), one
// JSON-lines file per table at <dir>/<table>.jsonl, a row a line, sorted by
// key so that a change is a one-line diff. Nothing here builds SQL from data
// (D30): a row is read into a struct and bound as parameters.
//
// A scope's id is readable and assigned in the rulebook, like a rule's, so no
// sequence number or position reaches a file. gragas reads nothing from a
// file's name (D31): the same rows under other file names load to equal tables.
// The rules stay in rule files (D16), each rule a line with the links it owns,
// and the rule loader splits those into rule_tags, rule_scopes, exemptions,
// rule_sources and rule_relations.

type dimensionRow struct {
	DimensionID string `json:"dimension_id"`
	Description string `json:"description"`
	IsRequired  bool   `json:"is_required"`
}

type tagRow struct {
	TagID       string `json:"tag_id"`
	DimensionID string `json:"dimension_id"`
	Description string `json:"description"`
}

type tagRelationRow struct {
	TagID        string `json:"tag_id"`
	RelatedTagID string `json:"related_tag_id"`
	Relation     string `json:"relation"`
}

type tagMatcherRow struct {
	TagID       string `json:"tag_id"`
	MatcherKind string `json:"matcher_kind"`
	Pattern     string `json:"pattern,omitempty"`
	Name        string `json:"name,omitempty"`
}

// savedQueryRow is a query a rulebook names. No code runs a saved query yet; the
// first code that does needs a read-only connection and a gate read, since the
// text is SQL from data.
type savedQueryRow struct {
	SavedQueryID string `json:"saved_query_id"`
	Description  string `json:"description"`
	Query        string `json:"query"`
}

// settingRow is the one settings row; a later setting is a new field.
type settingRow struct {
	SizeGuard string `json:"size_guard"`
}

type scopeRow struct {
	ScopeID     string `json:"scope_id"`
	Description string `json:"description"`
}

type scopeTagRow struct {
	ScopeID    string `json:"scope_id"`
	TagID      string `json:"tag_id"`
	IsExcluded bool   `json:"is_excluded"`
}

// rulebookRow is the one row about the rulebook itself: the dimensions, in
// order, whose tag names the folder and file a rule is written to. The list is
// data, so the engine names no dimension (D31); [] puts every rule in rules.jsonl.
type rulebookRow struct {
	RuleFileDimensions []string `json:"rule_file_dimensions"`
}

// maxLine is the longest line a table file may hold, as the scanner's cap was:
// a file with no newline is not read whole into memory.
const maxLine = 1 << 24

var errLineTooLong = errors.New("the line is longer than 16 MiB")

// readLine reads one line with its newline, or fails past maxLine bytes.
func readLine(rd *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := rd.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > maxLine {
			return nil, errLineTooLong
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return line, fmt.Errorf("read: %w", err)
		}
		return line, nil
	}
}

// encodeLine is a row as the writer writes it: compact, no HTML escaping, a
// newline at the end.
func encodeLine[T any](r T) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(r); err != nil {
		return nil, fmt.Errorf("encode: %w", err)
	}
	return buf.Bytes(), nil
}

// readTable reads <dir>/<name>.jsonl into rows; a file that is not there is an
// empty table. A line is refused unless it is byte for byte what the writer
// writes for the row it decodes to, and so is a key that is not above the one
// before it: a field in another case or order, an escape, a missing field, a
// CRLF, a repeated key and bad UTF-8 would each load and then be rewritten, so
// a hand edit or a merge would be a silent change.
func readTable[T any](dir, name string, key func(T) []string) (rows []T, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	f, err := root.Open(name + ".jsonl")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	rd := bufio.NewReaderSize(f, 1<<16)
	var last []string
	for n := 1; ; n++ {
		line, err := readLine(rd)
		if errors.Is(err, io.EOF) && len(line) == 0 {
			return rows, nil
		}
		if err != nil {
			return nil, fmt.Errorf("store: %s.jsonl line %d: %w (a line ends in a newline)", name, n, err)
		}
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.DisallowUnknownFields()
		var r T
		if err := dec.Decode(&r); err != nil {
			return nil, fmt.Errorf("store: %s.jsonl line %d: %w", name, n, err)
		}
		want, err := encodeLine(r)
		if err != nil {
			return nil, fmt.Errorf("store: %s.jsonl line %d: %w", name, n, err)
		}
		if !bytes.Equal(want, line) {
			return nil, fmt.Errorf("store: %s.jsonl line %d is not in the form the writer writes: %s", name, n, want)
		}
		k := key(r)
		if last != nil && slices.Compare(k, last) <= 0 {
			return nil, fmt.Errorf("store: %s.jsonl line %d: its key is not above the line before it", name, n)
		}
		last = k
		rows = append(rows, r)
	}
}

// writeTable writes rows as <dir>/<name>.jsonl, a compact line each and no
// HTML escaping, replaced whole through go-files (a reader sees the old file or
// the new one, never half). A table with no rows has no file, so an old one is
// removed: left, its rows would come back at load.
func writeTable[T any](dir, name string, rows []T) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if len(rows) == 0 {
		if err := root.Remove(name + ".jsonl"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("store: %w", err)
		}
		return nil
	}
	var buf bytes.Buffer
	for _, r := range rows {
		line, err := encodeLine(r)
		if err != nil {
			return fmt.Errorf("store: %s: %w", name, err)
		}
		buf.Write(line)
	}
	if err := write.FileIn(root, name+".jsonl", buf.Bytes()); err != nil {
		return fmt.Errorf("store: %s: %w", name, err)
	}
	return nil
}

// queryRows runs q and scans each row with scan.
func queryRows[T any](ctx context.Context, db *sql.DB, q string, scan func(*sql.Rows) (T, error)) (out []T, err error) {
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	defer func() { err = errors.Join(err, closeRows(rows)) }()
	for rows.Next() {
		r, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("store: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	return out, nil
}

// LoadTables reads the vocabulary and scoping tables under dir. The rules they
// point at are loaded first.
func (s *Store) LoadTables(ctx context.Context, dir string) error {
	return s.loadTables(ctx, dir, nil)
}

// loadTables is LoadTables; with rules, the rule lines go in too, in the one
// transaction: the rule table, then what holds a rule and a scope together.
func (s *Store) loadTables(ctx context.Context, dir string, rules []ruleLine) (err error) {
	var (
		dims   []dimensionRow
		tags   []tagRow
		rels   []tagRelationRow
		ms     []tagMatcherRow
		qs     []savedQueryRow
		sets   []settingRow
		scopes []scopeRow
		stags  []scopeTagRow
		books  []rulebookRow
	)
	for _, r := range []func() error{
		func() (e error) {
			dims, e = readTable(dir, "dimensions", func(r dimensionRow) []string { return []string{r.DimensionID} })
			return
		},
		func() (e error) {
			tags, e = readTable(dir, "tags", func(r tagRow) []string { return []string{r.TagID} })
			return
		},
		func() (e error) {
			rels, e = readTable(dir, "tag_relations", func(r tagRelationRow) []string { return []string{r.TagID, r.RelatedTagID, r.Relation} })
			return
		},
		func() (e error) {
			ms, e = readTable(dir, "tag_matchers", func(r tagMatcherRow) []string { return []string{r.TagID, r.MatcherKind, r.Pattern, r.Name} })
			return
		},
		func() (e error) {
			qs, e = readTable(dir, "saved_queries", func(r savedQueryRow) []string { return []string{r.SavedQueryID} })
			return
		},
		func() (e error) {
			sets, e = readTable(dir, "settings", func(r settingRow) []string { return []string{r.SizeGuard} })
			return
		},
		func() (e error) {
			scopes, e = readTable(dir, "scopes", func(r scopeRow) []string { return []string{r.ScopeID} })
			return
		},
		func() (e error) {
			stags, e = readTable(dir, "scope_tags", func(r scopeTagRow) []string { return []string{r.ScopeID, r.TagID} })
			return
		},
		func() (e error) {
			books, e = readTable(dir, "rulebook", func(r rulebookRow) []string { return r.RuleFileDimensions })
			return
		},
	} {
		if err := r(); err != nil {
			return err
		}
	}
	if err := checkRulebook(books, dims); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: load tables: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, tx.Rollback())
		}
	}()
	exec := func(q string, args ...any) error {
		if _, err := tx.ExecContext(ctx, q, args...); err != nil {
			return fmt.Errorf("store: %w", err)
		}
		return nil
	}
	steps := []loadStep{
		{"scope", len(scopes), func(i int) error {
			e := exec(`INSERT INTO scopes VALUES (?, ?)`, scopes[i].ScopeID, scopes[i].Description)
			return e
		}},
		{"dimension", len(dims), func(i int) error {
			e := exec(`INSERT INTO dimensions VALUES (?, ?, ?)`, dims[i].DimensionID, dims[i].Description, dims[i].IsRequired)
			return e
		}},
		{"tag", len(tags), func(i int) error {
			e := exec(`INSERT INTO tags VALUES (?, ?, ?)`, tags[i].TagID, tags[i].DimensionID, tags[i].Description)
			return e
		}},
		{"tag relation", len(rels), func(i int) error {
			e := exec(`INSERT INTO tag_relations VALUES (?, ?, ?)`, rels[i].TagID, rels[i].RelatedTagID, rels[i].Relation)
			return e
		}},
		{"tag matcher", len(ms), func(i int) error {
			m := ms[i]
			var pattern, regex, name any
			if m.Pattern != "" {
				pattern, regex = m.Pattern, GlobRegex(m.Pattern)
			}
			if m.Name != "" {
				name = m.Name
			}
			e := exec(`INSERT INTO tag_matchers (tag_id, matcher_kind, pattern, pattern_regex, name) VALUES (?, ?, ?, ?, ?)`,
				m.TagID, m.MatcherKind, pattern, regex, name)
			return e
		}},
		{"saved query", len(qs), func(i int) error {
			e := exec(`INSERT INTO saved_queries VALUES (?, ?, ?)`, qs[i].SavedQueryID, qs[i].Description, qs[i].Query)
			return e
		}},
		{"setting", len(sets), func(i int) error {
			e := exec(`INSERT INTO settings (size_guard) VALUES (?)`, sets[i].SizeGuard)
			return e
		}},
		{"scope tag", len(stags), func(i int) error {
			e := exec(`INSERT INTO scope_tags VALUES (?, ?, ?)`, stags[i].ScopeID, stags[i].TagID, stags[i].IsExcluded)
			return e
		}},
		{"rule", len(rules), func(i int) error { return insertRule(exec, rules[i]) }},
		{"rule reasoning", len(rules), func(i int) error { return insertReasoning(exec, rules[i]) }},
		{"rulebook", len(books), func(i int) error {
			e := exec(`INSERT INTO rulebook (rule_file_dimensions) VALUES (?)`, books[i].RuleFileDimensions)
			return e
		}},
	}
	steps = append(steps, ruleSteps(exec, rules)...)
	for _, st := range steps {
		for i := range st.n {
			if err := st.do(i); err != nil {
				return fmt.Errorf("store: %s %d: %w", st.what, i+1, err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: load tables: %w", err)
	}
	return nil
}

// checkRulebook refuses a rulebook row that names no list (null), names a
// dimension twice, or names one the dimensions table does not hold.
func checkRulebook(books []rulebookRow, dims []dimensionRow) error {
	for _, b := range books {
		if b.RuleFileDimensions == nil {
			return errors.New("store: rulebook: rule_file_dimensions is null, which is []")
		}
		seen := map[string]bool{}
		for _, d := range b.RuleFileDimensions {
			known := slices.ContainsFunc(dims, func(x dimensionRow) bool { return x.DimensionID == d })
			if !known || seen[d] {
				return fmt.Errorf("store: rulebook: rule_file_dimensions names %q, which is not a dimension or is named twice", d)
			}
			seen[d] = true
		}
	}
	return nil
}

// WriteTables writes the tables back, each sorted by its key.
func (s *Store) WriteTables(ctx context.Context, dir string) error {
	db := s.db
	dims, err := queryRows(ctx, db, `SELECT dimension_id, description, is_required FROM dimensions ORDER BY dimension_id`, func(r *sql.Rows) (x dimensionRow, e error) {
		e = r.Scan(&x.DimensionID, &x.Description, &x.IsRequired)
		return
	})
	if err != nil {
		return err
	}
	tags, err := queryRows(ctx, db, `SELECT tag_id, dimension_id, description FROM tags ORDER BY tag_id`, func(r *sql.Rows) (x tagRow, e error) {
		e = r.Scan(&x.TagID, &x.DimensionID, &x.Description)
		return
	})
	if err != nil {
		return err
	}
	rels, err := queryRows(ctx, db, `SELECT tag_id, related_tag_id, relation FROM tag_relations ORDER BY tag_id, related_tag_id, relation`, func(r *sql.Rows) (x tagRelationRow, e error) {
		e = r.Scan(&x.TagID, &x.RelatedTagID, &x.Relation)
		return
	})
	if err != nil {
		return err
	}
	ms, err := queryRows(ctx, db, `SELECT tag_id, matcher_kind, coalesce(pattern, ''), coalesce(name, '') FROM tag_matchers ORDER BY tag_id, matcher_kind, coalesce(pattern, ''), coalesce(name, '')`, func(r *sql.Rows) (x tagMatcherRow, e error) {
		e = r.Scan(&x.TagID, &x.MatcherKind, &x.Pattern, &x.Name)
		return
	})
	if err != nil {
		return err
	}
	qs, err := queryRows(ctx, db, `SELECT saved_query_id, description, query FROM saved_queries ORDER BY saved_query_id`, func(r *sql.Rows) (x savedQueryRow, e error) {
		e = r.Scan(&x.SavedQueryID, &x.Description, &x.Query)
		return
	})
	if err != nil {
		return err
	}
	sets, err := queryRows(ctx, db, `SELECT size_guard FROM settings`, func(r *sql.Rows) (x settingRow, e error) {
		e = r.Scan(&x.SizeGuard)
		return
	})
	if err != nil {
		return err
	}
	scopes, err := queryRows(ctx, db, `SELECT scope_id, description FROM scopes ORDER BY scope_id`, func(r *sql.Rows) (x scopeRow, e error) {
		e = r.Scan(&x.ScopeID, &x.Description)
		return
	})
	if err != nil {
		return err
	}
	stags, err := queryRows(ctx, db, `SELECT scope_id, tag_id, is_excluded FROM scope_tags ORDER BY scope_id, tag_id, is_excluded`, func(r *sql.Rows) (x scopeTagRow, e error) {
		e = r.Scan(&x.ScopeID, &x.TagID, &x.IsExcluded)
		return
	})
	if err != nil {
		return err
	}
	books, err := queryRows(ctx, db, `SELECT to_json(rule_file_dimensions)::VARCHAR FROM rulebook`, func(r *sql.Rows) (x rulebookRow, e error) {
		var raw string
		if e = r.Scan(&raw); e == nil {
			e = json.Unmarshal([]byte(raw), &x.RuleFileDimensions)
		}
		return
	})
	if err != nil {
		return err
	}
	for _, w := range []func() error{
		func() error { return writeTable(dir, "dimensions", dims) },
		func() error { return writeTable(dir, "tags", tags) },
		func() error { return writeTable(dir, "tag_relations", rels) },
		func() error { return writeTable(dir, "tag_matchers", ms) },
		func() error { return writeTable(dir, "saved_queries", qs) },
		func() error { return writeTable(dir, "settings", sets) },
		func() error { return writeTable(dir, "scopes", scopes) },
		func() error { return writeTable(dir, "scope_tags", stags) },
		func() error { return writeTable(dir, "rulebook", books) },
	} {
		if err := w(); err != nil {
			return err
		}
	}
	return nil
}
