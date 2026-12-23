package contract

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-sql/ddl"
)

// row is one row of a table, by column; a missing column is NULL.
type row map[string]any

// loaded checks rows against the declared table the way a database would hold
// them: a key column is not NULL and no two rows share a key, a UNIQUE index
// refuses two rows that agree on every column of it and holds back no row with
// a NULL in it (NULLs repeat), an enum CHECK refuses a value it does not list
// and n >= 1 refuses a smaller n. It answers the first refusal, "" when none.
func loaded(tb ddl.Table, rows []row) string {
	keys := map[string]bool{}
	seen := map[string]bool{}
	for i, r := range rows {
		k, ok := keyOf(r, tb.PrimaryKey)
		if !ok {
			return fmt.Sprintf("row %d has NULL in the primary key of %s", i, tb.Name)
		}
		if keys[k] {
			return fmt.Sprintf("row %d repeats the primary key %s of %s", i, k, tb.Name)
		}
		keys[k] = true
		for _, c := range tb.Columns {
			if msg := refusedByCheck(c, r[c.Name]); msg != "" {
				return fmt.Sprintf("row %d: %s.%s %s", i, tb.Name, c.Name, msg)
			}
		}
		for _, ix := range tb.Indexes {
			if !ix.Unique {
				continue
			}
			k, ok := keyOf(r, ix.Columns)
			if !ok {
				continue
			}
			if seen[ix.Name+k] {
				return fmt.Sprintf("row %d repeats the UNIQUE %s: %s", i, ix.Name, k)
			}
			seen[ix.Name+k] = true
		}
	}
	return ""
}

// keyOf is the values of columns joined, and false when one is NULL.
func keyOf(r row, columns []string) (string, bool) {
	var parts []string
	for _, c := range columns {
		v, ok := r[c]
		if !ok || v == nil {
			return "", false
		}
		parts = append(parts, fmt.Sprint(v))
	}
	return strings.Join(parts, "\x00"), true
}

// refusedByCheck is why the CHECK of c refuses v, "" when it does not. Only
// three forms are read: a list of values, not empty, and n >= 1.
func refusedByCheck(c ddl.Column, v any) string {
	if v == nil {
		if !c.Nullable {
			return "is NULL"
		}
		return ""
	}
	if rest, ok := strings.CutPrefix(c.Check, c.Name+" IN ("); ok {
		list := strings.TrimSuffix(rest, ")")
		var allowed []string
		for w := range strings.SplitSeq(list, ",") {
			allowed = append(allowed, strings.Trim(strings.TrimSpace(w), "'"))
		}
		if s, ok := v.(string); !ok || !slices.Contains(allowed, s) {
			return fmt.Sprintf("holds %v, the CHECK allows %v", v, allowed)
		}
	}
	if c.Check == c.Name+" <> ''" && v == "" {
		return "is empty"
	}
	if c.Check == c.Name+" >= 1" {
		if n, ok := v.(int); !ok || n < 1 {
			return fmt.Sprintf("holds %v, the CHECK wants at least 1", v)
		}
	}
	return ""
}

func tableNamed(t *testing.T, name string) ddl.Table {
	t.Helper()
	for _, tb := range Tables() {
		if tb.Name == name {
			return tb
		}
	}
	t.Fatalf("no table %q", name)
	return ddl.Table{}
}

// TestRowsOfTheShapeOfTheRulebookLoadIntoRuleSources: the citations of a
// public rulebook, as rows. One rule cites one source at two places (two
// rows, kept); a rule cites a source with no place (kept once); a statement
// and a check each cite one source at one place. A copy of one reference, the
// same place twice, is refused, and so is a backs that is neither statement
// nor check, a position below 1 and a position used twice for one rule.
// Risk: the key or the UNIQUE changes so that a real citation no longer loads,
// or a doubled one loads clean.
func TestRowsOfTheShapeOfTheRulebookLoadIntoRuleSources(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "rule_sources")
	good := []row{
		{"rule_id": "react.lint.1", "n": 1, "source_id": "eslint-docs", "backs": "statement", "location": "rules/exhaustive-deps"},
		{"rule_id": "react.lint.1", "n": 2, "source_id": "eslint-docs", "backs": "statement", "location": "rules/rules-of-hooks"},
		{"rule_id": "react.lint.1", "n": 3, "source_id": "react-docs", "backs": "check"},
		{"rule_id": "web.accessibility.6", "n": 1, "source_id": "wcag", "backs": "check", "location": "2.4.7", "says": "Focus Visible"},
	}
	if got := loaded(tb, good); got != "" {
		t.Fatalf("rows of the shape of the rulebook are refused: %s", got)
	}
	for _, c := range []struct {
		name string
		bad  row
		want string
	}{
		{"the same place twice", row{"rule_id": "react.lint.1", "n": 4, "source_id": "eslint-docs", "backs": "statement", "location": "rules/rules-of-hooks"}, "UNIQUE rule_sources_reference"},
		{"a position used twice", row{"rule_id": "react.lint.1", "n": 2, "source_id": "other", "backs": "check", "location": "x"}, "primary key"},
		{"a backs that is neither", row{"rule_id": "react.lint.1", "n": 4, "source_id": "other", "backs": "rule", "location": "x"}, "the CHECK allows"},
		{"a position below 1", row{"rule_id": "react.lint.1", "n": 0, "source_id": "other", "backs": "check", "location": "x"}, "at least 1"},
		{"no backs", row{"rule_id": "react.lint.1", "n": 4, "source_id": "other", "location": "x"}, "is NULL"},
	} {
		got := loaded(tb, append(slices.Clone(good), c.bad))
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: the load answered %q, want a refusal naming %q", c.name, got, c.want)
		}
	}
}

// TestRowsOfTheShapeOfTheRulebookLoadIntoExemptionSources: the same for the
// sources of an exemption, which have no backs.
// Risk: the exemption's key drops the scope, so two exemptions of one rule
// cannot cite one source, or its UNIQUE drops the place.
func TestRowsOfTheShapeOfTheRulebookLoadIntoExemptionSources(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "exemption_sources")
	good := []row{
		{"rule_id": "go.lint.2", "scope_id": "s1", "n": 1, "source_id": "gate", "location": "a"},
		{"rule_id": "go.lint.2", "scope_id": "s1", "n": 2, "source_id": "gate", "location": "b"},
		{"rule_id": "go.lint.2", "scope_id": "s2", "n": 1, "source_id": "gate", "location": "a"},
		{"rule_id": "go.lint.2", "scope_id": "s2", "n": 2, "source_id": "other"},
	}
	if got := loaded(tb, good); got != "" {
		t.Fatalf("rows of an exemption are refused: %s", got)
	}
	bad := row{"rule_id": "go.lint.2", "scope_id": "s1", "n": 3, "source_id": "gate", "location": "a"}
	if got := loaded(tb, append(slices.Clone(good), bad)); !strings.Contains(got, "UNIQUE exemption_sources_reference") {
		t.Errorf("a doubled place loaded: %q", got)
	}
}

// TestACopyWithNoPlaceLoadsPastTheUniqueAndIsOnlyTheCheckQuerysToRefuse: two
// references to one source with no place both pass the UNIQUE, because NULLs
// repeat, so the refusal is the check query's; the rows prove the gap the
// query closes.
// Risk: the UNIQUE is taken for enough, and the query goes.
func TestACopyWithNoPlaceLoadsPastTheUniqueAndIsOnlyTheCheckQuerysToRefuse(t *testing.T) {
	t.Parallel()
	doubled := []row{
		{"rule_id": "r", "n": 1, "source_id": "s", "backs": "check"},
		{"rule_id": "r", "n": 2, "source_id": "s", "backs": "check"},
	}
	if got := loaded(tableNamed(t, "rule_sources"), doubled); got != "" {
		t.Fatalf("the UNIQUE refused a copy with no place (%s): the check query would have nothing to do", got)
	}
	if q := checkNamed(TableChecks(), "a rule cites a source once without a place"); q == "" {
		t.Error("no check query refuses a copy with no place")
	}
}

// TestTheFileOfEachTableIsDeclaredOnce: every published table has a file, no two
// share one, and each is the table's name and .jsonl.
// Risk: a table is added with no file, or two tables read one file.
func TestTheFileOfEachTableIsDeclaredOnce(t *testing.T) {
	t.Parallel()
	files := TableFiles()
	seen := map[string]string{}
	for _, tb := range Tables() {
		f, ok := files[tb.Name]
		if !ok {
			t.Errorf("table %s has no file", tb.Name)
			continue
		}
		if f != tb.Name+".jsonl" {
			t.Errorf("table %s reads %q, want %s.jsonl", tb.Name, f, tb.Name)
		}
		if other, dup := seen[f]; dup {
			t.Errorf("tables %s and %s read one file %s", other, tb.Name, f)
		}
		seen[f] = tb.Name
	}
	if len(files) != len(Tables())+len(LineTables()) {
		t.Errorf("%d files for %d tables", len(files), len(Tables())+len(LineTables()))
	}
}

// TestEveryForeignKeyHasAReferenceQuery: References gives one query a foreign
// key, so DuckDB, which holds none, can still find a link to nothing.
// Risk: a key is declared and no query follows it.
func TestEveryForeignKeyHasAReferenceQuery(t *testing.T) {
	t.Parallel()
	refs, err := References()
	if err != nil {
		t.Fatal(err)
	}
	var keys int
	for _, tb := range Tables() {
		keys += len(tb.ForeignKeys)
	}
	if len(refs) != keys || keys == 0 {
		t.Errorf("%d reference queries for %d foreign keys", len(refs), keys)
	}
}
