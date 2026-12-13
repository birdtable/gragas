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
	mustExec(ctx, t, db, `INSERT INTO tag_matchers (matcher_id, tag_id, matcher_kind, pattern) VALUES (101, 'file:go', 'path', '**/*.go'), (102, 'file:generated', 'path', '**/*.gen.go'), (103, 'technology:go', 'file_present', 'go.mod'), (104, 'kind:cli', 'file_present', 'cmd/**')`)
	mustExec(ctx, t, db, `INSERT INTO packages VALUES (1, '.')`)
	for _, tg := range []string{"technology:go", "kind:cli"} {
		mustExec(ctx, t, db, `INSERT INTO package_tags VALUES (1, ?, (SELECT matcher_id FROM tag_matchers WHERE tag_id = ?), 'the matcher''s file')`, tg, tg)
	}
	for _, p := range []string{"main.go", "cmd/tool/root.go", "cmd/tool/zz.gen.go", "Taskfile.yml"} {
		mustExec(ctx, t, db, `INSERT INTO files VALUES (?, 1)`, p)
	}
	// The files' tags are given by the Go matchers (core/project), one row each
	// naming its matcher and what it read.
	mustExec(ctx, t, db, `INSERT INTO file_tags VALUES
		('main.go', 'file:go', 101, 'main.go'), ('cmd/tool/root.go', 'file:go', 101, 'cmd/tool/root.go'),
		('cmd/tool/zz.gen.go', 'file:go', 101, 'cmd/tool/zz.gen.go'), ('cmd/tool/zz.gen.go', 'file:generated', 102, 'cmd/tool/zz.gen.go')`)
	for _, id := range []string{"r1", "r2", "r3"} {
		mustExec(ctx, t, db, `INSERT INTO rules (id, part, concern, statement, strength, status, origin, reasoning) VALUES (?, 'p', 'c', 's', 'must', 'active', 'authored', '{}')`, id)
	}
	// r1: a hand-written Go file of a Go program. r2: a command-line program (a package rule).
	// r3: any Go file, except a generated one by exemption.
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES (1, 'hand-written Go')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES (1, 'file:go', false), (1, 'technology:go', false), (1, 'file:generated', true)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES (2, 'a command-line program')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES (2, 'kind:cli', false)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES (3, 'any Go file')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES (3, 'file:go', false)`)
	mustExec(ctx, t, db, `INSERT INTO scopes VALUES (4, 'a generated file')`)
	mustExec(ctx, t, db, `INSERT INTO scope_tags VALUES (4, 'file:generated', false)`)
	mustExec(ctx, t, db, `INSERT INTO rule_scopes VALUES ('r1', 1), ('r2', 2), ('r3', 3)`)
	mustExec(ctx, t, db, `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('r3', 4, 'generated code is not written by hand')`)
	return s
}

// A scope that requires a file tag is judged for each file, and one with none for
// each package; an excluded tag and an exemption each remove a file.
// Risk: a root file is missed, a rule reaches a file it excludes, or a package
// rule is answered for every file.
func TestFileRulesAndPackageRulesDivideByTheScopesFileTags(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	s := project(ctx, t)
	q := `SELECT path FROM file_rules WHERE rule_id = ? ORDER BY path`
	if got := column(ctx, t, s.db, q, "r1"); !slices.Equal(got, []string{"cmd/tool/root.go", "main.go"}) {
		t.Errorf("r1 holds %v, want the two hand-written Go files, the root one among them", got)
	}
	if got := column(ctx, t, s.db, q, "r3"); !slices.Equal(got, []string{"cmd/tool/root.go", "main.go"}) {
		t.Errorf("r3 holds %v, want the generated file exempted", got)
	}
	if got := column(ctx, t, s.db, q, "r2"); len(got) != 0 {
		t.Errorf("a package rule answered for files: %v", got)
	}
	if got := column(ctx, t, s.db, `SELECT rule_id FROM package_rules WHERE package_id = 1 ORDER BY rule_id`); !slices.Equal(got, []string{"r2"}) {
		t.Errorf("the package holds %v, want only r2", got)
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
		"a scope tag of no tag":          `INSERT INTO scope_tags VALUES (1, 'no:tag', false)`,
		"a scope tag of no scope":        `INSERT INTO scope_tags VALUES (99, 'file:go', false)`,
		"an unmarked scope tag":          `INSERT INTO scope_tags VALUES (3, 'kind:cli', NULL)`,
		"a rule scope of no rule":        `INSERT INTO rule_scopes VALUES ('nope', 1)`,
		"an exemption with no reason":    `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('r1', 2, '')`,
		"an exemption of no rule":        `INSERT INTO exemptions (rule_id, scope_id, reason) VALUES ('nope', 2, 'why')`,
		"a path matcher with no pattern": `INSERT INTO tag_matchers (tag_id, matcher_kind) VALUES ('file:go', 'path')`,
		"a dependency matcher unnamed":   `INSERT INTO tag_matchers (tag_id, matcher_kind, name) VALUES ('technology:go', 'dependency', '')`,
		"a second settings row":          "INSERT INTO settings (size_guard) VALUES ('1MB'), ('2MB')",
		"an unknown relation":            `INSERT INTO tag_relations VALUES ('kind:cli', 'technology:go', 'likes')`,
	} {
		if _, err := s.db.ExecContext(ctx, q); err == nil {
			t.Errorf("%s went in", name)
		}
	}
	mustExec(ctx, t, s.db, `INSERT INTO scopes VALUES (50, 'nothing required')`)
	mustExec(ctx, t, s.db, `INSERT INTO scope_tags VALUES (50, 'file:generated', true)`)
	mustExec(ctx, t, s.db, `INSERT INTO scopes VALUES (51, 'no tag at all')`)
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
	mustExec(ctx, t, s.db, `INSERT INTO package_tags VALUES (2, 'technology:go', 103, 'go.mod')`)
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
