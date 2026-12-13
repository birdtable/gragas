package store

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	lineA = `{"rule_id":"go.a.1","statement":"S.","strength":"must","status":"active","origin":"authored","definition":"d","pros":["p1"],"cons":[],"decision":null,"replaced_by_rule_id":null,"tag_ids":["a"],"scope_ids":["s1","s2"],"exemptions":[{"scope_id":"s2","reason":"generated code","sources":[{"source_id":"src2","location":"l. 9","says":"y"}]}],"sources":[{"source_id":"src1","backs":"check","location":null,"says":null},{"source_id":"src1","backs":"statement","location":"p. 3","says":"x"}],"relations":[{"rule_id":"go.b.1","relation":"see"}]}` + "\n"
	lineB = `{"rule_id":"go.b.1","statement":"T.","strength":"should","status":"active","origin":"authored","definition":"d","pros":[],"cons":["c1","c2"],"decision":"because","replaced_by_rule_id":null,"tag_ids":["b"],"scope_ids":null,"exemptions":null,"sources":null,"relations":null}` + "\n"

	dimensions = `{"dimension_id":"concern","description":"d","is_required":false}` + "\n" + `{"dimension_id":"part","description":"d","is_required":false}` + "\n"
	tags       = `{"tag_id":"a","dimension_id":"concern","description":"d"}` + "\n" + `{"tag_id":"b","dimension_id":"concern","description":"d"}` + "\n" + `{"tag_id":"go","dimension_id":"part","description":"d"}` + "\n"
	relations  = `{"tag_id":"a","related_tag_id":"go","relation":"implies"}` + "\n" + `{"tag_id":"b","related_tag_id":"go","relation":"implies"}` + "\n"
	scopes     = `{"scope_id":"s1","description":"d"}` + "\n" + `{"scope_id":"s2","description":"d"}` + "\n"
	rulebook   = `{"rule_file_dimensions":["part","concern"]}` + "\n"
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

// tableFiles are the table files a rulebook of these rules needs; a name in
// over replaces one.
func tableFiles(t *testing.T, over map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{"dimensions": dimensions, "tags": tags, "tag_relations": relations, "scopes": scopes, "rulebook": rulebook}
	maps.Copy(files, over)
	for name, content := range files {
		put(t, dir, name+".jsonl", content)
	}
	return dir
}

// openStore is an empty store, closed with the test.
func openStore(ctx context.Context, t *testing.T) *Store {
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
	return s
}

func loadRulebook(ctx context.Context, t *testing.T, rules string) *Store {
	t.Helper()
	s := openStore(ctx, t)
	if err := s.LoadRulebook(ctx, rules, tableFiles(t, nil)); err != nil {
		t.Fatalf("load: %v", err)
	}
	return s
}

func state(ctx context.Context, t *testing.T, s *Store) []string {
	t.Helper()
	var out []string
	for _, q := range []string{
		`SELECT rule_id || '|' || definition || '|' || array_to_string(pros, ',') || '|' || array_to_string(cons, ',') || '|' || coalesce(decision, '-') FROM rule_reasoning ORDER BY rule_id`,
		`SELECT rule_id || '#' || tag_id FROM rule_tags ORDER BY 1`,
		`SELECT rule_id || '>' || scope_id FROM rule_scopes ORDER BY 1`,
		`SELECT rule_id || '>' || scope_id || ':' || reason FROM exemptions ORDER BY 1`,
		`SELECT rule_id || '>' || scope_id || ':' || source_id || '/' || coalesce(location, '-') || '/' || coalesce(says, '-') FROM exemption_sources ORDER BY 1`,
		`SELECT rule_id || '~' || source_id || '/' || backs || '/' || coalesce(location, '-') || '/' || coalesce(says, '-') FROM rule_sources ORDER BY 1`,
		`SELECT rule_id || '=' || related_rule_id || '/' || relation FROM rule_relations ORDER BY 1`,
	} {
		out = append(out, column(ctx, t, s.db, q)...)
	}
	return out
}

func wantState() []string {
	return []string{
		"go.a.1|d|p1||-", "go.b.1|d||c1,c2|because",
		"go.a.1#a", "go.b.1#b",
		"go.a.1>s1", "go.a.1>s2",
		"go.a.1>s2:generated code",
		"go.a.1>s2:src2/l. 9/y",
		"go.a.1~src1/check/-/-", "go.a.1~src1/statement/p. 3/x",
		"go.a.1=go.b.1/see",
	}
}

// Rule lines hold every link a rule owns and the load splits them into tables;
// the write joins them back byte for byte into the file the rule's tags name,
// and the file a line sat in is never read: the same lines under other folder
// and file names load to equal tables.
// Risk: a rule's place taken from its path makes a moved file a different
// rulebook, and a lost exemption turns a rule on where it was off.
func TestRuleLinesSplitIntoLinkTablesAndNoFileNameIsRead(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rules := t.TempDir()
	put(t, rules, "x/y.jsonl", lineA)
	put(t, rules, "z.jsonl", lineB)
	s := loadRulebook(ctx, t, rules)
	if got := state(ctx, t, s); !slices.Equal(got, wantState()) {
		t.Fatalf("tables = %v, want %v", got, wantState())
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
	put(t, moved, "zz/q/whatever.jsonl", lineB+lineA)
	if got := state(ctx, t, loadRulebook(ctx, t, moved)); !slices.Equal(got, wantState()) {
		t.Errorf("the same lines under other names gave %v, want %v", got, wantState())
	}
}

// A rule line with a second spelling, a link that points at nothing, or a
// field the line does not have is refused.
// Risk: a rule loads from a line the writer would write differently, so a
// merge or a hand edit is a silent change, or a link to nothing is dropped.
func TestARuleLineWithASecondSpellingOrALinkToNothingIsRefused(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	twoSources := `[{"source_id":"src2","backs":"statement","location":"p. 3","says":"x"},{"source_id":"src1","backs":"statement","location":"p. 3","says":"x"}]`
	for name, line := range map[string]string{
		"an empty scope list":                   strings.Replace(lineA, `["s1","s2"]`, `[]`, 1),
		"scope ids out of order":                strings.Replace(lineA, `["s1","s2"]`, `["s2","s1"]`, 1),
		"a scope that is not one":               strings.Replace(lineA, `["s1","s2"]`, `["s1","s9"]`, 1),
		"an exemption with no why":              strings.Replace(lineA, `"generated code"`, `""`, 1),
		"an exemption's old form":               strings.Replace(lineA, `{"scope_id":"s2","reason":"generated code","sources":[{"source_id":"src2","location":"l. 9","says":"y"}]}`, `"s2"`, 1),
		"an empty tag list":                     strings.Replace(lineA, `["a"]`, `[]`, 1),
		"a tag that is not one":                 strings.Replace(lineA, `["a"]`, `["zz"]`, 1),
		"pros that are null":                    strings.Replace(lineA, `"pros":["p1"]`, `"pros":null`, 1),
		"an empty con":                          strings.Replace(lineB, `["c1","c2"]`, `["c1",""]`, 1),
		"sources out of order":                  strings.Replace(lineA, `[{"source_id":"src1","backs":"check","location":null,"says":null},{"source_id":"src1","backs":"statement","location":"p. 3","says":"x"}]`, twoSources, 1),
		"an empty location":                     strings.Replace(lineA, `"location":"p. 3"`, `"location":""`, 1),
		"an empty says":                         strings.Replace(lineA, `"says":"x"`, `"says":""`, 1),
		"an empty source list":                  strings.Replace(lineA, `[{"source_id":"src1","backs":"check","location":null,"says":null},{"source_id":"src1","backs":"statement","location":"p. 3","says":"x"}]`, `[]`, 1),
		"a source that says nothing":            strings.Replace(lineA, `"says":"x"`, `"says":""`, 1),
		"a source that backs nothing":           strings.Replace(lineA, `"backs":"statement"`, `"backs":"hope"`, 1),
		"an exemption's empty sources":          strings.Replace(lineA, `"sources":[{"source_id":"src2","location":"l. 9","says":"y"}]`, `"sources":[]`, 1),
		"an exemption source that says nothing": strings.Replace(lineA, `"says":"y"`, `"says":""`, 1),
		"an exemption's sources out of order":   strings.Replace(lineA, `[{"source_id":"src2","location":"l. 9","says":"y"}]`, `[{"source_id":"src3","location":"l. 9","says":"y"},{"source_id":"src2","location":"l. 9","says":"y"}]`, 1),
		"a relation to no rule":                 strings.Replace(lineA, `"rule_id":"go.b.1"`, `"rule_id":"go.zz.1"`, 1),
		"a relation of no kind":                 strings.Replace(lineA, `"relation":"see"`, `"relation":""`, 1),
		"a field of the old line":               strings.Replace(lineA, `"definition":"d",`, `"definition":"d","concern":"a",`, 1),
	} {
		rules := t.TempDir()
		put(t, rules, "go/a.jsonl", line)
		put(t, rules, "go/b.jsonl", lineB)
		s := openStore(ctx, t)
		if err := s.LoadRulebook(ctx, rules, tableFiles(t, nil)); err == nil {
			t.Errorf("%s was loaded", name)
		}
	}
}

// A rule goes in the file its tags name, by the dimensions the rulebook row
// lists: the tag of each, the part through the concern's implies. An empty
// list puts every rule in rules.jsonl. A rule with no tag or two tags of a
// listed dimension, or a tag that cannot be a name in a path, is refused at
// the write, naming the rule.
// Risk: a rule is written to a file chosen by guess, two rules' tags clash in
// one file, or a tag id walks out of the folder.
func TestARuleIsWrittenToTheFileItsTagsNameAndAnAmbiguousOneIsRefused(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rules := t.TempDir()
	put(t, rules, "any.jsonl", lineA+lineB)

	empty := openStore(ctx, t)
	if err := empty.LoadRulebook(ctx, rules, tableFiles(t, map[string]string{"rulebook": `{"rule_file_dimensions":[]}` + "\n"})); err != nil {
		t.Fatal(err)
	}
	flat := t.TempDir()
	if err := empty.WriteRules(ctx, flat); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(filepath.Join(flat, "rules.jsonl")); err != nil || string(got) != lineA+lineB {
		t.Errorf("rules.jsonl = %q (%v), want both lines", got, err)
	}

	for name, mutate := range map[string]string{
		"a rule with no tag of the dimension": `DELETE FROM rule_tags WHERE tag_id = 'b'`,
		"a rule with two tags of one":         `INSERT INTO rule_tags VALUES ('go.b.1', 'a')`,
	} {
		s := loadRulebook(ctx, t, rules)
		mustExec(ctx, t, s.db, mutate)
		if err := s.WriteRules(ctx, t.TempDir()); err == nil || !strings.Contains(err.Error(), "go.b.1") {
			t.Errorf("%s: write gave %v, want a refusal naming go.b.1", name, err)
		}
	}
	for _, bad := range []string{"..", "g/o", "g" + string(rune(0x5c)) + "o", "."} {
		s := loadRulebook(ctx, t, rules)
		mustExec(ctx, t, s.db, `DELETE FROM tag_relations`)
		mustExec(ctx, t, s.db, `INSERT INTO tags VALUES (?, 'part', 'd')`, bad)
		mustExec(ctx, t, s.db, `INSERT INTO tag_relations VALUES ('a', ?, 'implies'), ('b', 'go', 'implies')`, bad)
		if err := s.WriteRules(ctx, t.TempDir()); err == nil || !strings.Contains(err.Error(), "go.a.1") {
			t.Errorf("tag %q: write gave %v, want a refusal naming go.a.1", bad, err)
		}
	}
}

// A rulebook row that lists a dimension that is not one, or the same one
// twice, or no list, is refused at load.
// Risk: the rule files are placed by a dimension that does not exist.
func TestARulebookRowThatNamesNoDimensionIsRefused(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rules := t.TempDir()
	put(t, rules, "any.jsonl", lineB)
	for name, row := range map[string]string{
		"a dimension that is not one": `{"rule_file_dimensions":["colour"]}`,
		"one dimension twice":         `{"rule_file_dimensions":["part","part"]}`,
		"a null list":                 `{"rule_file_dimensions":null}`,
	} {
		s := openStore(ctx, t)
		if err := s.LoadRulebook(ctx, rules, tableFiles(t, map[string]string{"rulebook": row + "\n"})); err == nil {
			t.Errorf("%s was loaded", name)
		}
	}
}

// A file whose last rule is deleted is gone after the write, so its rules do
// not come back at the next load.
// Risk: a deleted rule returns at load from the file that was never removed.
func TestDeletingAFilesLastRuleLeavesNoFileAndNoRuleComesBack(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	rules := t.TempDir()
	put(t, rules, "go/a.jsonl", lineA)
	put(t, rules, "go/b.jsonl", strings.Replace(lineB, `"scope_ids":null`, `"scope_ids":["s1"]`, 1))
	s := loadRulebook(ctx, t, rules)
	mustExec(ctx, t, s.db, `DELETE FROM rule_relations`)
	for _, table := range []string{"rule_tags", "rule_scopes", "exemption_sources", "exemptions", "rule_sources"} {
		mustExec(ctx, t, s.db, `DELETE FROM `+table+` WHERE rule_id = 'go.b.1'`)
	}
	mustExec(ctx, t, s.db, `DELETE FROM rule_reasoning WHERE rule_id = 'go.b.1'`)
	mustExec(ctx, t, s.db, `DELETE FROM rules WHERE rule_id = 'go.b.1'`)
	if err := s.WriteRules(ctx, rules); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(rules, "go", "b.jsonl")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("go/b.jsonl is still there (%v)", err)
	}
	want := []string{"go.a.1|d|p1||-", "go.a.1#a", "go.a.1>s1", "go.a.1>s2", "go.a.1>s2:generated code", "go.a.1>s2:src2/l. 9/y", "go.a.1~src1/check/-/-", "go.a.1~src1/statement/p. 3/x"}
	if got := state(ctx, t, loadRulebook(ctx, t, rules)); !slices.Equal(got, want) {
		t.Errorf("after the delete, the load gave %v, want %v", got, want)
	}
}

// A rule file spelled in another case is the file just written where the disk
// folds case, and it is not removed as stale.
// Risk: Go/A.jsonl is overwritten by the write of go/a.jsonl, then removed, and
// the rules are gone with a nil error.
func TestARuleFileSpelledInAnotherCaseIsNotRemovedAsStale(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	probe := t.TempDir()
	put(t, probe, "x", "")
	if _, err := os.Stat(filepath.Join(probe, "X")); err != nil {
		t.Log("the disk tells case apart: the case this guards cannot arise here")
		return
	}
	rules := t.TempDir()
	put(t, rules, "Go/A.jsonl", lineA+lineB)
	s := loadRulebook(ctx, t, rules)
	if err := s.WriteRules(ctx, rules); err != nil {
		t.Fatal(err)
	}
	if got := state(ctx, t, loadRulebook(ctx, t, rules)); !slices.Equal(got, wantState()) {
		t.Errorf("after the write, the load gave %v, want %v", got, wantState())
	}
}
