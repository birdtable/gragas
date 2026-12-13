package store

import (
	"context"
	"database/sql"
	"slices"
	"testing"
)

func mustExec(ctx context.Context, t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(ctx, q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func column(ctx context.Context, t *testing.T, db *sql.DB, q string, args ...any) []string {
	t.Helper()
	rows, err := db.QueryContext(ctx, q, args...)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := errJoin(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	return out
}

func errJoin(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

// project is a small project: a Go command-line program with a generated file,
// three rules scoped by tags, and one package-level rule.
func project(ctx context.Context, t *testing.T) *Store {
	t.Helper()
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	db := s.db
	for _, d := range []string{"file", "technology", "kind"} {
		mustExec(ctx, t, db, `INSERT INTO dimensions (dimension_id, description) VALUES (?, ?)`, d, "the "+d+" dimension")
	}
	for _, tg := range [][2]string{{"file:go", "file"}, {"file:generated", "file"}, {"technology:go", "technology"}, {"kind:cli", "kind"}} {
		mustExec(ctx, t, db, `INSERT INTO tags VALUES (?, ?, ?)`, tg[0], tg[1], "tag "+tg[0])
	}
	if err := s.AddMatcher(ctx, "file:go", "path", "**/*.go"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddMatcher(ctx, "file:generated", "path", "**/*.gen.go"); err != nil {
		t.Fatal(err)
	}
	mustExec(ctx, t, db, `INSERT INTO packages VALUES (1, '.')`)
	for _, tg := range []string{"technology:go", "kind:cli"} {
		mustExec(ctx, t, db, `INSERT INTO package_tags VALUES (1, ?, 'declared')`, tg)
	}
	for _, p := range []string{"main.go", "cmd/tool/root.go", "cmd/tool/zz.gen.go", "Taskfile.yml"} {
		mustExec(ctx, t, db, `INSERT INTO files VALUES (?, 1)`, p)
	}
	if err := s.TagFiles(ctx); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"r1", "r2", "r3"} {
		mustExec(ctx, t, db, `INSERT INTO rules (rule_id, statement, strength, status, origin) VALUES (?, 's', 'must', 'active', 'authored')`, id)
	}
	// r1: a hand-written Go file of a Go program. r2: a command-line program (a package rule).
	// r3: any Go file, except a generated one by exemption.
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES ('s1', 'hand-written Go')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES ('s1', 'file:go', false), ('s1', 'technology:go', false), ('s1', 'file:generated', true)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES ('s2', 'a command-line program')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES ('s2', 'kind:cli', false)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES ('s3', 'any Go file')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES ('s3', 'file:go', false)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES ('s4', 'a generated file')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES ('s4', 'file:generated', false)`)
	mustExec(ctx, t, db, `INSERT INTO rule_scopes VALUES ('r1', 's1'), ('r2', 's2'), ('r3', 's3')`)
	mustExec(ctx, t, db, `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('r3', 's4', 'generated code is not written by hand')`)
	return s
}

// A scope that requires a file tag is judged for each file, and one with none
// for each package; file_rules holds both, a row for each scope that held with
// its level, and package_rules holds the package ones for an ask with no file.
// An excluded tag and an exemption each remove a file.
// Risk: a package rule is missing from the file, a rule that holds through two
// scopes has one row or the wrong level, a root file is missed, or a rule
// reaches a file it excludes.
func TestFileRulesHoldFileAndPackageScopesWithTheirLevel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	// r6 holds through the any-Go-file scope (s3, per file) and the program scope (s2, per package).
	mustExec(ctx, t, s.db, `INSERT INTO rules (rule_id, statement, strength, status, origin) VALUES ('r6', 's', 'must', 'active', 'authored')`)
	mustExec(ctx, t, s.db, `INSERT INTO rule_scopes VALUES ('r6', 's3'), ('r6', 's2')`)
	q := `SELECT path || ' ' || scope_id || ' ' || level FROM file_rules WHERE rule_id = ? ORDER BY path, scope_id`
	for rule, want := range map[string][]string{
		"r1": {"cmd/tool/root.go s1 file", "main.go s1 file"},
		"r3": {"cmd/tool/root.go s3 file", "main.go s3 file"},
		"r2": {"Taskfile.yml s2 package", "cmd/tool/root.go s2 package", "cmd/tool/zz.gen.go s2 package", "main.go s2 package"},
		"r6": {"Taskfile.yml s2 package", "cmd/tool/root.go s2 package", "cmd/tool/root.go s3 file", "cmd/tool/zz.gen.go s2 package", "cmd/tool/zz.gen.go s3 file", "main.go s2 package", "main.go s3 file"},
	} {
		if got := column(ctx, t, s.db, q, rule); !slices.Equal(got, want) {
			t.Errorf("%s holds %v, want %v", rule, got, want)
		}
	}
	if got := column(ctx, t, s.db, `SELECT rule_id FROM package_rules WHERE package_id = 1 ORDER BY rule_id`); !slices.Equal(got, []string{"r2", "r6"}) {
		t.Errorf("the package holds %v, want r2 and r6", got)
	}
}

// The patterns mean what the harnesses mean: a * stops at a /, and **/ matches
// no directory or more, so a root file is matched.
// Risk: DuckDB's GLOB (no / separator) answers false for a root go.mod against
// **/go.mod and true for a/b/c.go against *.go.
func TestAPatternMeansWhatTheHarnessesMean(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"**/go.mod", "go.mod", true},
		{"**/go.mod", "a/go.mod", true},
		{"**/go.mod", "a/b/go.mod", true},
		{"**/go.mod", "ago.mod", false},
		{"**/go.mod", "a/xgo.mod", false},
		{"*.go", "c.go", true},
		{"*.go", "a/b/c.go", false},
		{"cmd/*/main.go", "cmd/x/main.go", true},
		{"cmd/*/main.go", "cmd/x/y/main.go", false},
		{"docs/**", "docs/a/b.md", true},
		{"docs/**", "doc/a.md", false},
		{"docs/é.md", "docs/é.md", true},
		{"docs/*.md", "docs/日本.md", true},
		{"docs/é.md", "docs/Ã©.md", false},
		{"a?c", "abc", true},
		{"a?c", "a/c", false},
		{"a.c", "abc", false},
	} {
		var got bool
		if err := s.db.QueryRowContext(ctx, `SELECT regexp_full_match(?, ?)`, c.path, GlobRegex(c.pattern)).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%q against %q is %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

// The tables refuse what the model forbids: a tag of no dimension, a link to
// nothing, an exemption with no reason, a matcher with no pattern, and a scope
// with no tag to require.
// Risk: a bad row is stored and answers wrongly later.
func TestTheSchemaRefusesWhatTheModelForbids(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	for name, q := range map[string]string{
		"a tag of no dimension":          `INSERT INTO tags VALUES ('x:y', 'nowhere', 'd')`,
		"a scope tag of no tag":          `INSERT INTO scope_tags VALUES ('s1', 'no:tag', false)`,
		"a scope tag of no scope":        `INSERT INTO scope_tags VALUES ('s99', 'file:go', false)`,
		"an unmarked scope tag":          `INSERT INTO scope_tags VALUES ('s3', 'kind:cli', NULL)`,
		"reasoning of no rule":           `INSERT INTO rule_reasoning (rule_id, definition, pros, cons) VALUES ('nope', 'd', [], [])`,
		"reasoning with no definition":   `INSERT INTO rule_reasoning (rule_id, definition, pros, cons) VALUES ('r1', '', [], [])`,
		"a rule scope of no rule":        `INSERT INTO rule_scopes VALUES ('nope', 's1')`,
		"an exemption with no reason":    `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('r1', 's2', '')`,
		"an exemption of no rule":        `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('nope', 's2', 'why')`,
		"a path matcher with no pattern": `INSERT INTO tag_matchers (tag_id, matcher_kind) VALUES ('file:go', 'path')`,
		"a dependency matcher unnamed":   `INSERT INTO tag_matchers (tag_id, matcher_kind, name) VALUES ('technology:go', 'dependency', '')`,
		"a second settings row":          "INSERT INTO settings (size_guard) VALUES ('1MB'), ('2MB')",
		"an unknown relation":            `INSERT INTO tag_relations VALUES ('kind:cli', 'technology:go', 'likes')`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err == nil {
			t.Errorf("%s went in", name)
		}
	}
	mustExec(ctx, t, s.db, `INSERT INTO scopes VALUES ('s50', 'nothing required')`)
	mustExec(ctx, t, s.db, `INSERT INTO scope_tags VALUES ('s50', 'file:generated', true)`)
	mustExec(ctx, t, s.db, `INSERT INTO scopes VALUES ('s51', 'no tag at all')`)
	got, err := s.Check(ctx)
	if err != nil || len(got) != 2 {
		t.Errorf("Check found %v, %v; want the two scopes that require no tag", got, err)
	}
}

// A package that lacks a tag of a required dimension is named, never answered
// partly; a required dimension no project can declare, a tag whose matchers are
// of two levels and an implies row that crosses levels are each found.
// Risk: a package with no kind silently loses its rules, or a refusal that has
// no way out.
func TestCheckNamesWhatAProjectMustDeclareAndWhatCrossesLevels(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	if got, err := s.Check(ctx); err != nil || len(got) != 0 {
		t.Fatalf("a sound project has findings %v, %v", got, err)
	}
	mustExec(ctx, t, s.db, `UPDATE dimensions SET is_required = true WHERE dimension_id = 'kind'`)
	mustExec(ctx, t, s.db, `INSERT INTO packages VALUES (2, 'internal/x')`)
	mustExec(ctx, t, s.db, `INSERT INTO package_tags VALUES (2, 'technology:go', 'detected')`)
	mustExec(ctx, t, s.db, `INSERT INTO tag_relations VALUES ('file:go', 'kind:cli', 'implies')`)
	mustExec(ctx, t, s.db, `INSERT INTO tag_matchers (tag_id, matcher_kind, name) VALUES ('file:go', 'declared', 'go')`)
	got, err := s.Check(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"tag file:go has path matchers and package matchers",
		"implies file:go -> kind:cli crosses from one level to the other",
		"dimension kind is required but no declared matcher gives a tag of it",
		"package internal/x declares no tag of the required dimension kind",
	}
	for _, w := range want {
		if !slices.Contains(got, w) {
			t.Errorf("Check did not find %q in %v", w, got)
		}
	}
}

// What a tag implies is followed to the end: concern implies part implies layer.
// Risk: rule_tags carries only the concern and the closure gives nothing.
func TestImpliesIsFollowedThroughTheClosure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	mustExec(ctx, t, s.db, `INSERT INTO tag_relations VALUES ('file:go', 'technology:go', 'implies'), ('technology:go', 'kind:cli', 'implies')`)
	mustExec(ctx, t, s.db, `INSERT INTO rule_tags VALUES ('r1', 'file:go')`)
	got := column(ctx, t, s.db, `SELECT c.implied_tag_id FROM rule_tags rt JOIN tag_closure c USING (tag_id) WHERE rt.rule_id = 'r1' ORDER BY 1`)
	if !slices.Equal(got, []string{"kind:cli", "technology:go"}) {
		t.Errorf("r1 implies %v, want both levels of the chain", got)
	}
}

// reservedNames are the tables, views and columns of the database whose name
// is a word DuckDB reserves, as "table", "table.column".
func reservedNames(ctx context.Context, t *testing.T, db *sql.DB) []string {
	t.Helper()
	return column(ctx, t, db, `
WITH reserved AS (SELECT keyword_name AS w FROM duckdb_keywords() WHERE keyword_category = 'reserved')
SELECT table_name FROM information_schema.tables WHERE table_schema = 'main' AND lower(table_name) IN (SELECT w FROM reserved)
UNION ALL SELECT table_name || '.' || column_name FROM information_schema.columns WHERE table_schema = 'main' AND lower(column_name) IN (SELECT w FROM reserved)
ORDER BY 1`)
}

// No table or column is named by a word DuckDB reserves (D37): a name that
// needs quoting is one more thing a query written by hand gets wrong.
// Risk: a column called where, order or group is added, and every query that
// names it must be quoted, or fails at the first writer who forgets.
func TestNoTableOrColumnIsNamedByAReservedWord(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := openStore(ctx, t)
	if got := reservedNames(ctx, t, s.db); len(got) != 0 {
		t.Errorf("the schema names %v, which DuckDB reserves", got)
	}
	// The plant: a column named where is found, so the check can fail.
	mustExec(ctx, t, s.db, `CREATE TABLE planted ("where" VARCHAR)`)
	if got := reservedNames(ctx, t, s.db); !slices.Equal(got, []string{"planted.where"}) {
		t.Errorf("a column named where was found as %v, want planted.where", got)
	}
}
