package coreapi

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const cutMarker = "zqcutmark"

const cutLayer = `{"name":"under","version":"1.0.0","allow":[{"rule":"a.b.1","project":"p","reason":"` + cutMarker + `","until":""}],"unknown":"` + cutMarker + `"}`

// cutBook is one rulebook's tables with a row of every published table, each
// text of it holding the marker, and a rule, a scope, a tag and a dimension
// that stand on each other.
func cutBook(name string) namedTables {
	ids := map[string]string{
		"id": `"a.b.1"`, "rule_id": `"a.b.1"`, "scope_id": `"s1"`, "tag_id": `"t1"`, "related_tag_id": `"t2"`,
		"dimension_id": `"d1"`, "matcher_id": `1`, "number": `1`, "position": `1`,
		"scopes": `["s1"]`, "tags": `["t1"]`,
		// a layer below, with a line of allow and a key no layer has
		"base": cutLayer, "bases": "[" + cutLayer + "]",
	}
	files := map[string][]string{}
	all := slices.Concat(contract.Tables(), contract.LineTables(), contract.StandingTables(), contract.HistoryTables())
	for _, table := range all {
		files[table.Name] = []string{cutRow(table, ids)}
	}
	// a second tag, the one t1 implies, and a key no table has
	files["tags"] = append(files["tags"], `{"tag_id":"t2","dimension_id":"d1","description":"`+cutMarker+`","unknown":"`+cutMarker+`"}`)
	files["no_table"] = []string{`{"note":"` + cutMarker + `"}`}
	return tablesOf(name, files)
}

func cutRow(table contract.Table, ids map[string]string) string {
	cells := make([]string, len(table.Columns))
	for i, c := range table.Columns {
		v, ok := ids[c.Name]
		if !ok {
			v = `"` + cutMarker + `"`
		}
		cells[i] = `"` + c.Name + `":` + v
	}
	return "{" + strings.Join(cells, ",") + "}"
}

// cutPasses are the columns a cut may give a value of the rulebook's in: a
// path, a name, a setting of the rulebook, none of which Shown holds back.
func cutPasses() map[string][]string {
	return map[string][]string{
		"rule_lines":    {"strength", "status", "origin", "files"},
		"scope_tags":    {"is_excluded"},
		"tag_relations": {"relation"},
		"tag_matchers":  {"matcher_kind", "pattern", "name"},
		"dimensions":    {"when_missing"},
		"rulebook_file": {
			"contract", "language", "kind", "name", "version", "min_engine", "docs_url", "explorer_url", "docs_profile",
			"rule_file_dimensions", "statement_words", "reasoning_words", "contribution", "checker_second_reviewer",
			"checker_proof", "decision_required", "trial_releases", "review_days", "presets_in_tree", "private",
			"agents_max_file_bytes", "review_max_file_bytes", "require", "licence_rules", "licence_checker_code",
			"licence_presets", "owners", "tested_tools", "tested_plugins", "tested_adapters",
		},
	}
}

// TestACutRulebookGivesNoTextFromAnyTable: a marker in every column of every
// table of a private rulebook passes only in the columns named here, and
// the same tables uncut hold it in every table.
//
// Risk: a table or a column added later is written into a public project.
func TestACutRulebookGivesNoTextFromAnyTable(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "a.b.1", Books: []string{"x"}, Held: true}}
	for _, cut := range []bool{false, true} {
		books := []namedTables{cutBook("x")}
		books[0].cut = cut
		if err := cutPrivate(books, rules); err != nil {
			t.Fatal(err)
		}
		if !cut {
			for _, f := range books[0].files {
				// a table of two keys holds no text
				if f.Name != "rule_scopes.jsonl" && f.Name != "rule_tags.jsonl" && !strings.Contains(string(f.Data), cutMarker) {
					t.Errorf("the control: %s holds no marker before the cut", f.Name)
				}
			}
			continue
		}
		seen := map[string]bool{}
		for _, f := range books[0].files {
			table := strings.TrimSuffix(f.Name, ".jsonl")
			seen[table] = true
			rows, err := rowsIn(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range rows {
				for column, v := range row {
					if strings.Contains(string(v), cutMarker) && !slices.Contains(cutPasses()[table], column) {
						t.Errorf("%s.%s holds a text: %s", table, column, v)
					}
				}
			}
		}
		for _, want := range []string{"rule_lines", "scopes", "scope_tags", "tags", "tag_relations", "tag_matchers", "dimensions", "rulebook_file"} {
			if !seen[want] {
				t.Errorf("the cut gives no %s, which a rule stands on", want)
			}
		}
		if len(seen) != 8 {
			t.Errorf("the cut gives %d tables, want 8: %v", len(seen), seen)
		}
	}
}

// TestAJoinWithACutRulebookKeepsThePublicOnesRows: in both orders of the pin a
// rule both hold has the public rulebook's row, once; the private rule stands
// once with no text of its own; a scope both mean the same by keeps the public
// one's words and name.
//
// Risk: the private rulebook first, and the public one's rows are left to it
// and lost.
func TestAJoinWithACutRulebookKeepsThePublicOnesRows(t *testing.T) {
	t.Parallel()
	book := func(name string, cut bool, rules ...string) namedTables {
		lines := make([]string, len(rules))
		for i, id := range rules {
			lines[i] = `{"id":"` + id + `","statement":"` + name + ` says ` + id + `","scopes":["s1"]}`
		}
		out := tablesOf(name, map[string][]string{
			"rule_lines": lines,
			"scopes":     {`{"scope_id":"s1","description":"` + name + ` words"}`},
			"scope_tags": {`{"scope_id":"s1","tag_id":"go","is_excluded":false}`},
		})
		out.cut = cut
		return out
	}
	for name, order := range map[string][]string{"private first": {"hidden", "open"}, "public first": {"open", "hidden"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			books := []namedTables{book(order[0], order[0] == "hidden", "a.b.2"), book(order[1], order[1] == "hidden", "a.b.2")}
			for i := range books {
				if books[i].cut {
					books[i] = book("hidden", false, "a.b.1", "a.b.2")
					books[i].cut = true
				}
			}
			rules := []model.Rule{{ID: "a.b.1", Books: []string{"hidden"}, Held: true}, {ID: "a.b.2", Books: order}}
			if err := cutPrivate(books, rules); err != nil {
				t.Fatal(err)
			}
			files, err := joinTables(books, rules)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]string{}
			for _, f := range files {
				got[f.Name] = string(f.Data)
			}
			lines := got["rule_lines.jsonl"]
			for want, n := range map[string]int{`"statement":"open says a.b.2"`: 1, `"id":"a.b.2"`: 1, `"id":"a.b.1"`: 1, "hidden says": 0} {
				if strings.Count(lines, want) != n {
					t.Errorf("the rules hold %s other than %d times:\n%s", want, n, lines)
				}
			}
			if scopes := got["scopes.jsonl"]; !strings.Contains(scopes, "open words") || strings.Count(scopes, "\n") != 1 {
				t.Errorf("the scope is not the public one alone:\n%s", scopes)
			}
		})
	}
}

// TestACutRuleSaysNothingShownDoesNot: each value the cut gives of a private
// rule is the shown book's of that rule, or the word that a text stood there.
//
// Risk: the cut and Shown come apart, and a text passes by one of them.
func TestACutRuleSaysNothingShownDoesNot(t *testing.T) {
	t.Parallel()
	whole := model.Book{
		Identity: model.RulebookIdentity{Name: "hidden", Private: true},
		Rules: []model.Rule{{ID: "go.errors.1", Statement: cutMarker, Strength: model.Must, Status: model.Active, Origin: model.Authored,
			Reasoning: &model.Reasoning{Definition: cutMarker}, Scope: &model.RuleScope{Paths: []string{"pkg/**"}}}},
	}
	shown := model.Whole(whole).Shown(false)
	rule := shown.Rules[0]
	var line string
	for path, text := range porttest.BookFiles(whole) {
		if strings.Contains(path, "/rules/") {
			line = text
		}
	}
	books := []namedTables{tablesOf("hidden", map[string][]string{"rule_lines": {strings.TrimSpace(line)}})}
	books[0].cut = true
	if err := cutPrivate(books, []model.Rule{{ID: rule.ID, Books: []string{"hidden"}, Held: true}}); err != nil {
		t.Fatal(err)
	}
	rows, err := rowsIn(books[0].files[0])
	if err != nil || len(rows) != 1 {
		t.Fatalf("cut rows %v, %v", rows, err)
	}
	want := map[string]string{
		"id": string(rule.ID), "statement": model.HeldText, "strength": string(rule.Strength),
		"status": string(rule.Status), "origin": string(rule.Origin),
	}
	for column, v := range rows[0] {
		switch column {
		case "scopes", "tags":
			// ids of rows, which the cut gives as far as these name them
			continue
		}
		if got := text(v); got != want[column] || column != "statement" && got == "" {
			t.Errorf("%s holds %s, and the shown rule has %q", column, v, want[column])
		}
	}
	if len(rows[0]) != 7 {
		t.Errorf("the row has other columns: %v", rows[0])
	}
}

// TestAJoinReadsNoPairOfACutRulebook: the pairs of a join are read from no cut
// rulebook's release, and a rule shared with one has a public rulebook's pair,
// in both orders of the pin.
//
// Planted failure: a private rule's example is read for it, or a rule the
// private rulebook holds first takes its pair.
func TestAJoinReadsNoPairOfACutRulebook(t *testing.T) {
	t.Parallel()
	rules := []model.Rule{{ID: "go.a.1"}, {ID: "go.a.2", Held: true}, {ID: "second:go.a.3", Held: true}, {ID: "second:go.a.4"}}
	for name, c := range map[string]struct {
		cut  []bool
		want map[model.RuleID]string
	}{
		"private second": {cut: []bool{false, true}, want: map[model.RuleID]string{"go.a.1": "first go.a.1"}},
		"private first":  {cut: []bool{true, false}, want: map[model.RuleID]string{"go.a.1": "second go.a.1", "second:go.a.4": "second go.a.4"}},
		"both private":   {cut: []bool{true, true}, want: map[model.RuleID]string{}},
	} {
		names := []string{"first", "second"}
		pairs := joinPairs(rules, names, c.cut, func(i int) pairsFunc {
			return func(id model.RuleID, n int) (*model.RulePair, error) {
				return &model.RulePair{Number: n, Good: model.PairText{Text: names[i] + " " + string(id)}}, nil
			}
		})
		got := map[model.RuleID]string{}
		for _, r := range rules {
			pair, err := pairs(r.ID, 1)
			if err != nil {
				t.Fatal(err)
			}
			if pair != nil {
				got[r.ID] = pair.Good.Text
			}
		}
		if !maps.Equal(got, c.want) {
			t.Errorf("%s: read %v, want %v", name, got, c.want)
		}
	}
}

// Planted failure: a rule that a later public rulebook holds, or shares with a
// private one, has its pair read from a rulebook that does not hold it.
func TestAJoinReadsAPairFromARulebookThatHoldsTheRule(t *testing.T) {
	t.Parallel()
	names, cut := []string{"first", "second", "third"}, []bool{false, true, false}
	rules := []model.Rule{{ID: "go.a.1", Books: []string{"third"}}, {ID: "second:go.a.2", Books: []string{"second", "third"}}, {ID: "go.a.3", Books: []string{"second"}}}
	pairs := joinPairs(rules, names, cut, func(i int) pairsFunc {
		return func(id model.RuleID, n int) (*model.RulePair, error) {
			return &model.RulePair{Number: n, Good: model.PairText{Text: names[i] + " " + string(id)}}, nil
		}
	})
	got := map[model.RuleID]string{}
	for _, r := range rules {
		pair, err := pairs(r.ID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if pair != nil {
			got[r.ID] = pair.Good.Text
		}
	}
	if want := map[model.RuleID]string{"go.a.1": "third go.a.1", "second:go.a.2": "third go.a.2"}; !maps.Equal(got, want) {
		t.Errorf("read %v, want %v", got, want)
	}
}
