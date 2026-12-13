package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	lineA  = `{"id":"go.a.1","part":"go","concern":"a","statement":"S.","strength":"must","status":"active","origin":"authored","reasoning":{"definition":"d"},"sources":null,"relations":null,"scope":["s1","s2"],"exemptions":[{"scope":"s2","reason":"generated code"}],"bindings":null,"pairs":null,"replaced_by":null}` + "\n"
	lineB  = `{"id":"go.b.1","part":"go","concern":"b","statement":"T.","strength":"should","status":"active","origin":"authored","reasoning":{"definition":"d"},"sources":null,"relations":null,"scope":null,"exemptions":null,"bindings":null,"pairs":null,"replaced_by":null}` + "\n"
	scopes = `{"scope_id":"s1","description":"d"}` + "\n" + `{"scope_id":"s2","description":"d"}` + "\n"
)

func put(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func loadRulebook(ctx context.Context, t *testing.T, rules string) *Store {
	t.Helper()
	tables := t.TempDir()
	put(t, tables, "scopes.jsonl", scopes)
	s, err := Open(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := s.LoadRulebook(ctx, rules, tables); err != nil {
		t.Fatalf("load: %v", err)
	}
	return s
}

func state(ctx context.Context, t *testing.T, s *Store) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT id || '|' || part || '|' || concern FROM rules ORDER BY id`,
		`SELECT rule_id || '>' || scope_id FROM rule_scopes ORDER BY 1`,
		`SELECT rule_id || '>' || scope_id || ':' || reason FROM exemptions ORDER BY 1`,
	} {
		out = append(out, column(ctx, t, s.db, q)...)
	}
	return out
}

// Rule lines hold scope ids and exemptions as {scope, reason}; the load splits
// them into rule_scopes and exemptions, the write joins them back byte for
// byte, and the file a line sits in is never read: the same lines under other
// folder and file names load to equal tables.
// Risk: a rule's part or concern taken from its path makes a moved file a
// different rulebook, and a lost exemption turns a rule on where it was off.
func TestRuleLinesSplitIntoScopesAndExemptionsAndNoFileNameIsRead(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rules := t.TempDir()
	put(t, rules, "go/a.jsonl", lineA)
	put(t, rules, "go/b.jsonl", lineB)
	s := loadRulebook(ctx, t, rules)
	want := []string{"go.a.1|go|a", "go.b.1|go|b", "go.a.1>s1", "go.a.1>s2", "go.a.1>s2:generated code"}
	if got := state(ctx, t, s); !slices.Equal(got, want) {
		t.Fatalf("tables = %v, want %v", got, want)
	}
	back := t.TempDir()
	if err := s.WriteRules(ctx, back); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"go/a.jsonl": lineA, "go/b.jsonl": lineB} {
		got, err := os.ReadFile(filepath.Join(back, name))
		if err != nil || string(got) != content {
			t.Errorf("%s written back as %q (%v), want %q", name, got, err, content)
		}
	}
	moved := t.TempDir()
	put(t, moved, "zz/whatever.jsonl", lineB+lineA)
	if got := state(ctx, t, loadRulebook(ctx, t, moved)); !slices.Equal(got, want) {
		t.Errorf("the same lines under other names gave %v, want %v", got, want)
	}
}

// A rule line with a second spelling, or an exemption without a reason or a
// scope, is refused.
func TestARuleLineWithASecondSpellingIsRefused(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for name, line := range map[string]string{
		"an empty scope list":      strings.Replace(lineA, `["s1","s2"]`, `[]`, 1),
		"scope ids out of order":   strings.Replace(lineA, `["s1","s2"]`, `["s2","s1"]`, 1),
		"a scope that is not one":  strings.Replace(lineA, `["s1","s2"]`, `["s1","s9"]`, 1),
		"an exemption with no why": strings.Replace(lineA, `"generated code"`, `""`, 1),
		"an exemption's old form":  strings.Replace(lineA, `{"scope":"s2","reason":"generated code"}`, `"s2"`, 1),
	} {
		rules := t.TempDir()
		put(t, rules, "go/a.jsonl", line)
		tables := t.TempDir()
		put(t, tables, "scopes.jsonl", scopes)
		s, err := Open(ctx, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.LoadRulebook(ctx, rules, tables); err == nil {
			t.Errorf("%s was loaded", name)
		}
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}
}

// A concern whose last rule is deleted has no file after the write, so its
// rules do not come back at the next load.
// Risk: a deleted rule returns at load from the file that was never removed.
func TestDeletingAConcernsLastRuleLeavesNoFileAndNoRuleComesBack(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	rules := t.TempDir()
	put(t, rules, "go/a.jsonl", lineA)
	put(t, rules, "go/b.jsonl", lineB)
	s := loadRulebook(ctx, t, rules)
	mustExec(ctx, t, s.db, `DELETE FROM exemptions WHERE rule_id = 'go.b.1'`)
	mustExec(ctx, t, s.db, `DELETE FROM rules WHERE id = 'go.b.1'`)
	if err := s.WriteRules(ctx, rules); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(rules, "go", "b.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("go/b.jsonl is still there (%v)", err)
	}
	want := []string{"go.a.1|go|a", "go.a.1>s1", "go.a.1>s2", "go.a.1>s2:generated code"}
	if got := state(ctx, t, loadRulebook(ctx, t, rules)); !slices.Equal(got, want) {
		t.Errorf("after the delete, the load gave %v, want %v", got, want)
	}
}

// A rule file spelled in another case is the file just written where the disk
// folds case, and it is not removed as stale.
// Risk: Go/A.jsonl is overwritten by the write of go/a.jsonl, then removed, and
// the concern's rules are gone with a nil error.
func TestARuleFileSpelledInAnotherCaseIsNotRemovedAsStale(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	probe := t.TempDir()
	put(t, probe, "x", "")
	if _, err := os.Stat(filepath.Join(probe, "X")); err != nil {
		t.Log("the disk tells case apart: the case this guards cannot arise here")
		return
	}
	rules := t.TempDir()
	put(t, rules, "Go/A.jsonl", lineA)
	s := loadRulebook(ctx, t, rules)
	if err := s.WriteRules(ctx, rules); err != nil {
		t.Fatal(err)
	}
	want := []string{"go.a.1|go|a", "go.a.1>s1", "go.a.1>s2", "go.a.1>s2:generated code"}
	if got := state(ctx, t, loadRulebook(ctx, t, rules)); !slices.Equal(got, want) {
		t.Errorf("after the write, the load gave %v, want %v", got, want)
	}
}
