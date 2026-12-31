package contract

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestRowsOfTheShapeOfTheRulebooksOwnFactsLoadIntoTheirTables: the rulebook row
// of each kind, an owner, a base and the layers below, and a tested
// tool and plugin load. A kind that is none of the five, a contract, a count of
// trial releases or of review days below 1, a rulebook named twice as an owner, as the base or as a layer, and a
// tool tested twice are refused.
// Risk: a closed set drifts from the model's, or a key lets one fact be kept
// twice.
func TestRowsOfTheShapeOfTheRulebooksOwnFactsLoadIntoTheirTables(t *testing.T) {
	t.Parallel()
	own := func(kind string, contract int) row {
		return row{
			"only_row": 1, "rule_file_dimensions": []string{"concern"}, "contract": contract, "language": "en", "kind": kind, "name": "n",
			"version": "1.0.0", "min_engine": "1.0.0", "statement_words": 0, "reasoning_words": 0,
			"checker_second_reviewer": false, "decision_required": false, "trial_releases": 1, "review_days": 90,
			"licence_rules": "x", "licence_checker_code": "x", "licence_presets": "x",
			"contribution": "closed", "checker_proof": "isolated",
		}
	}
	layer := func(name string) row {
		return row{"other_rulebook": name, "version": "1.0.0", "fingerprint": "t2:aa"}
	}
	base := layer("base")
	base["publishers"] = []string{"acme"}
	base["only_row"] = 1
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
		{"rulebook_base", []row{base}, []row{base, base}, []string{"repeats the primary key"}},
		{"rulebook_bases", []row{layer("a"), layer("b")}, []row{layer("a"), layer("a")}, []string{"repeats the primary key"}},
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
		{"tested_adapters", []row{
			{"name": "vet", "version": "1.0.0"},
		}, []row{
			{"name": "vet", "version": "1.0.0"}, {"name": "vet", "version": "1.0.1"},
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
	for _, column := range []string{"trial_releases", "review_days"} {
		r := own("base", 1)
		r[column] = 0
		if got := loaded(tb, []row{r}); !strings.Contains(got, "at least 1") {
			t.Errorf("a %s of 0 loaded: %q", column, got)
		}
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
