package contract

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestRowsOfTheShapeOfTheRulebooksOwnFactsLoadIntoTheirTables: the rulebook row
// of each kind, an owner, an extended and an imported rulebook, and a tested
// tool and plugin load. A kind that is none of the five, a contract below 1, a
// rulebook named twice as an owner, as the one extended or as an import, and a
// tool tested twice are refused.
// Risk: a closed set drifts from the model's, or a key lets one fact be kept
// twice.
func TestRowsOfTheShapeOfTheRulebooksOwnFactsLoadIntoTheirTables(t *testing.T) {
	t.Parallel()
	own := func(kind string, contract int) row {
		return row{
			"only_row": 1, "rule_file_dimensions": []string{"concern"}, "contract": contract, "kind": kind, "name": "n",
			"version": "1.0.0", "min_engine": "1.0.0", "statement_words": 0, "reasoning_words": 0,
			"checker_second_reviewer": false, "decision_required": false, "trial_releases": 1, "review_days": 90,
			"licence_rules": "x", "licence_checker_code": "x", "licence_presets": "x",
			"contribution": "closed", "checker_proof": "isolated",
		}
	}
	refer := func(name string) row {
		return row{"other_rulebook": name, "version": "1.0.0", "content_hash": "t2:aa", "takes": []string{"go:style"}}
	}
	cases := []struct {
		table string
		good  []row
		bad   []row
		want  []string
	}{
		{"rulebook_owners", []row{
			{"owner_id": "sam", "checker_publishers": true},
			{"owner_id": "kim", "checker_publishers": false},
		}, []row{
			{"owner_id": "sam", "checker_publishers": true}, {"owner_id": "sam", "checker_publishers": false},
		}, []string{"repeats the primary key"}},
		{"rulebook_extends", []row{refer("base")}, []row{refer("base"), refer("base")}, []string{"repeats the primary key"}},
		{"rulebook_imports", []row{refer("a"), refer("b")}, []row{refer("a"), refer("a")}, []string{"repeats the primary key"}},
		{"tested_tools", []row{
			{"tool_id": "lint", "version": "1.2.3"},
		}, []row{
			{"tool_id": "lint", "version": "1.2.3"}, {"tool_id": "lint", "version": "1.2.4"},
		}, []string{"repeats the primary key"}},
		{"tested_plugins", []row{
			{"name": "go", "version": "1.0.0"},
		}, []row{
			{"name": "go", "version": "1.0.0"}, {"name": "go", "version": "1.0.1"},
		}, []string{"repeats the primary key"}},
	}
	for _, c := range cases {
		tb := tableNamed(t, c.table)
		if got := loaded(tb, c.good); got != "" {
			t.Errorf("%s refused rows of the shape of a rulebook: %s", c.table, got)
		}
		if got := loaded(tb, c.bad); !strings.Contains(got, c.want[0]) {
			t.Errorf("%s loaded the bad rows, or refused them for another reason: %q, want %q", c.table, got, c.want[0])
		}
	}
	tb := tableNamed(t, "rulebook")
	for _, kind := range model.IdentityKinds() {
		if got := loaded(tb, []row{own(string(kind), 1)}); got != "" {
			t.Errorf("a rulebook of kind %s was refused: %s", kind, got)
		}
	}
	if got := loaded(tb, []row{own("blog", 1)}); !strings.Contains(got, "the CHECK allows") {
		t.Errorf("a kind that is none of the five loaded: %q", got)
	}
	if got := loaded(tb, []row{own("base", 0)}); !strings.Contains(got, "at least 1") {
		t.Errorf("a contract of 0 loaded: %q", got)
	}
}

// extendsHeld is whether q refuses a second row of rulebook_extends: it reads
// that table, counts it against 1, and answers the rows it finds.
func extendsHeld(q string) bool {
	return strings.Contains(q, "FROM rulebook_extends") && strings.Contains(q, "SELECT COUNT(*) FROM rulebook_extends) > 1")
}

// TestARulebookExtendsAtMostOneRulebook: the check refuses a second row of
// rulebook_extends, and a check broken by hand (the bound moved to 0, or the
// count read from another table) is not taken for it.
// Risk: the check is loosened and a rulebook with two parents loads clean.
func TestARulebookExtendsAtMostOneRulebook(t *testing.T) {
	t.Parallel()
	q := checkNamed(TableChecks(), "a rulebook extends at most one rulebook")
	if q == "" {
		t.Fatal("no check refuses a second row of rulebook_extends")
	}
	if !extendsHeld(q) {
		t.Errorf("the check is %q: it must count rulebook_extends against 1", q)
	}
	if extendsHeld(strings.Replace(q, "> 1", "> 0", 1)) {
		t.Error("a check that refuses the one row too was taken for the one that holds")
	}
	if extendsHeld(strings.ReplaceAll(q, "rulebook_extends", "rulebook_imports")) {
		t.Error("a check that reads another table was taken for the one that holds")
	}
}

// TestATestedToolIsATool: tested_tools is bound to tools by a foreign key, and
// the rulebook's kind, contract and the one row are CHECKs of their columns.
// Risk: a rulebook names a tool it was tested on that the rulebook does not
// have.
func TestATestedToolIsATool(t *testing.T) {
	t.Parallel()
	tb := tableNamed(t, "tested_tools")
	found := false
	for _, fk := range tb.ForeignKeys {
		if fk.Ref == "tools" && len(fk.Columns) == 1 && fk.Columns[0] == "tool_id" {
			found = true
		}
	}
	if !found {
		t.Errorf("tested_tools has no foreign key to tools over tool_id: %v", tb.ForeignKeys)
	}
	for _, g := range []struct{ table, column, holds string }{
		{"rulebook", "kind", "kind IN ("},
		{"rulebook", "contract", "contract >= 1"},
		{"rulebook", "contribution", "contribution IN ("},
		{"rulebook", "checker_proof", "checker_proof IN ("},
	} {
		check, ok := checkOf(Tables(), g.table, g.column)
		if !ok || !strings.Contains(check, g.holds) {
			t.Errorf("%s.%s has the CHECK %q, which must hold %q", g.table, g.column, check, g.holds)
		}
	}
}

// TestEveryColumnOfTheRulebooksOwnTablesHasAComment: the comment rule of
// tables.go holds for the file of the rulebook's own tables, and a plant is
// found there as it is in tables.go.
// Risk: a column is added to the rulebook's facts with no word on what it holds.
func TestEveryColumnOfTheRulebooksOwnTablesHasAComment(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"tables_rulebook.go", "tables_bindings.go"} {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := uncommented(t, name, string(src)); len(got) != 0 {
			t.Errorf("%s: no comment on %v", name, got)
		}
	}
	plant := "package p\nimport \"github.com/birdtable/go-sql/ddl\"\nfunc bare() ddl.Table {\n\treturn ddl.Table{Columns: []ddl.Column{\n\t\t{Name: \"b\"},\n\t}}\n}\n"
	if got := uncommented(t, "plant.go", plant); len(got) != 2 {
		t.Errorf("the plant has a table and a column with no comment, found %v", got)
	}
}
