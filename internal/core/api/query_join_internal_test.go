package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// tablesOf is one rulebook's table files, each given as its lines.
func tablesOf(name string, files map[string][]string) namedTables {
	out := namedTables{name: name}
	for file, lines := range files {
		out.files = append(out.files, model.StoreFile{Name: file + ".jsonl", Data: []byte(strings.Join(lines, "\n") + "\n")})
	}
	return out
}

// TestTheJoinKeepsBothSidesOfAKeyTwoRulebooksHoldApart: what two rulebooks
// say of one key is kept and each side names its rulebook; what they say alike
// is one row.
//
// Risk: a later rulebook's source, decision, term, scope or history row stands
// for the earlier one's, or is dropped unseen.
func TestTheJoinKeepsBothSidesOfAKeyTwoRulebooksHoldApart(t *testing.T) {
	t.Parallel()
	book := func(name, word string) namedTables {
		return tablesOf(name, map[string][]string{
			"rules":        {`{"rule_id":"a.b.1","statement":"` + word + `"}`},
			"sources":      {`{"source_id":"own","kind":"own-decision","locator":"decision:d1"}`},
			"decisions":    {`{"decision_id":"d1","cited_rules":["a.b.1"],"cited_sources":["own"],"cited_bindings":["a.b.1 lint k"]}`},
			"terms":        {`{"term_id":"same","definition":"d"}`, `{"term_id":"apart","definition":"` + word + `"}`},
			"scopes":       {`{"scope_id":"s","description":"d"}`},
			"scope_tags":   {`{"scope_id":"s","tag_id":"part:` + word + `","is_excluded":false}`},
			"rule_history": {`{"number":1,"rule_id":"a.b.1","note":"` + word + `"}`},
		})
	}
	// both hold a.b.1 with other contents, so the joined book writes it twice
	rules := []model.Rule{{ID: "a.b.1", Books: []string{"x"}}, {ID: "y:a.b.1", Books: []string{"y"}}}
	files, err := joinTables([]namedTables{book("x", "one"), book("y", "two")}, rules)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Name] = string(f.Data)
	}
	for file, want := range map[string][]string{
		"sources.jsonl":      {`"source_id":"own"`, `"source_id":"y:own"`, `"locator":"decision:y:d1"`},
		"decisions.jsonl":    {`"decision_id":"y:d1"`, `"cited_rules":["y:a.b.1"]`, `"cited_sources":["y:own"]`, `"cited_bindings":["y:a.b.1 lint k"]`},
		"terms.jsonl":        {`"term_id":"apart"`, `"term_id":"y:apart"`},
		"scopes.jsonl":       {`"scope_id":"s"`, `"scope_id":"y:s"`},
		"rule_history.jsonl": {`"number":1`, `"number":2`},
	} {
		for _, w := range want {
			if !strings.Contains(got[file], w) {
				t.Errorf("%s lacks %s:\n%s", file, w, got[file])
			}
		}
	}
	if n := strings.Count(got["terms.jsonl"], `"term_id":"same"`); n != 1 || strings.Contains(got["terms.jsonl"], "y:same") {
		t.Errorf("a term both say alike is not one row:\n%s", got["terms.jsonl"])
	}
}

// TestTheJoinRecordsARowTwoRulebooksKeyAlikeAndSayApart: a tool's row stays
// the earlier rulebook's, and row_rulebooks holds both with their contents;
// the lists of the rulebook's own row are joined item by item.
//
// Risk: the later rulebook's contents are dropped with no word of them.
func TestTheJoinRecordsARowTwoRulebooksKeyAlikeAndSayApart(t *testing.T) {
	t.Parallel()
	book := func(name, word string) namedTables {
		return tablesOf(name, map[string][]string{
			"tools":         {`{"tool_id":"lint","description":"` + word + `"}`},
			"rulebook_file": {`{"name":"` + name + `","owners":[{"owner_id":"` + word + `"},{"owner_id":"both","name":"` + word + `"}],"checker_modules":[{"checker":"` + word + `"}]}`},
		})
	}
	files, err := joinTables([]namedTables{book("x", "one"), book("y", "two")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range files {
		got[f.Name] = string(f.Data)
	}
	if tools := got["tools.jsonl"]; !strings.Contains(tools, "one") || strings.Contains(tools, "two") {
		t.Errorf("tools is not the earlier rulebook's row:\n%s", tools)
	}
	if own := got["rulebook_file.jsonl"]; !strings.Contains(own, `"owner_id":"one"`) || !strings.Contains(own, `"owner_id":"two"`) {
		t.Errorf("an owner is gone from the joined list:\n%s", own)
	}
	if own := got["rulebook_file.jsonl"]; !strings.Contains(own, `"checker":"one"`) || !strings.Contains(own, `"checker":"two"`) {
		t.Errorf("a checker is gone from the joined list:\n%s", own)
	}
	said := got[rowRulebooksTable+".jsonl"]
	for _, w := range []string{
		`{"content":{"description":"one","tool_id":"lint"},"row_id":"lint","rulebook":"x","table_name":"tools"}`,
		`{"content":{"description":"two","tool_id":"lint"},"row_id":"lint","rulebook":"y","table_name":"tools"}`,
		`{"content":{"name":"two","owner_id":"both"},"row_id":"both","rulebook":"y","table_name":"rulebook_owners"}`,
	} {
		if !strings.Contains(said, w) {
			t.Errorf("row_rulebooks lacks %s:\n%s", w, said)
		}
	}
}

// TestTheJoinedBaseIsTheFirstRulebooks: the joined row has the base and the
// layers below it of the first rulebook, or none where the first has none, and
// a later rulebook's are in row_rulebooks with its row.
//
// Risk: the tables of one rulebook's base hold another's layers, or a later
// rulebook's base is dropped with no word of it.
func TestTheJoinedBaseIsTheFirstRulebooks(t *testing.T) {
	t.Parallel()
	const later = `"base":{"name":"under-y"},"bases":[{"name":"below-y"}]`
	for name, first := range map[string]string{
		"the first has a base":  `,"base":{"name":"under-x"},"bases":[{"name":"below-x"}]`,
		"the first has no base": "",
	} {
		files, err := joinTables([]namedTables{
			tablesOf("x", map[string][]string{"rulebook_file": {`{"name":"x"` + first + `}`}}),
			tablesOf("y", map[string][]string{"rulebook_file": {`{"name":"y",` + later + `}`}}),
		}, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := map[string]string{}
		for _, f := range files {
			got[f.Name] = string(f.Data)
		}
		own := got["rulebook_file.jsonl"]
		if strings.Contains(own, "under-y") || strings.Contains(own, "below-y") {
			t.Errorf("%s: the joined row has the later rulebook's base:\n%s", name, own)
		}
		if has := first != ""; strings.Contains(own, "under-x") != has || strings.Contains(own, "below-x") != has {
			t.Errorf("%s: the joined row is not the first rulebook's:\n%s", name, own)
		}
		if said := got[rowRulebooksTable+".jsonl"]; !strings.Contains(said, "under-y") || !strings.Contains(said, "below-y") {
			t.Errorf("%s: row_rulebooks lacks the later rulebook's base:\n%s", name, said)
		}
	}
}

// TestTheJoinedTablesOfSeveralAreHeldToNoRulebooksChecks: a project on one
// rulebook loads its tables under a rulebook's checks, one on several under
// none.
//
// Risk: two rulebooks that each build on a base are refused at every load, as
// one rulebook with two.
func TestTheJoinedTablesOfSeveralAreHeldToNoRulebooksChecks(t *testing.T) {
	t.Parallel()
	if got := checksOf(project.Loaded{}); len(got) == 0 {
		t.Error("a project on one rulebook is held to no check")
	}
	several := project.Loaded{Pin: model.Pin{More: []model.PinEntry{{Rulebook: "second"}}}}
	if got := checksOf(several); len(got) != 0 {
		t.Errorf("a project on several is held to %d checks of one rulebook", len(got))
	}
}

// TestARuleTwoLaterRulebooksShareIsWrittenOnce: a rule the third rulebook
// shares with the second, and not with the first, is written under the second's
// name, in its row and in what the third's rows say of it.
//
// Risk: the third's row stands under the bare id, a second time or as the
// first rulebook's rule, or its references name the first rulebook's rule.
func TestARuleTwoLaterRulebooksShareIsWrittenOnce(t *testing.T) {
	t.Parallel()
	book := func(name string) namedTables {
		return tablesOf(name, map[string][]string{
			"rules":      {`{"rule_id":"a.b.2","statement":"shared"}`},
			"rule_lines": {`{"id":"a.b.2","aliases":["a.b.old"]}`},
			"decisions":  {`{"decision_id":"d","cited_rules":["a.b.2"],"cited_bindings":["a.b.2 lint k"]}`},
		})
	}
	shared := model.Rule{ID: "y:a.b.2", Aliases: []model.RuleID{"y:a.b.old"}, Books: []string{"y", "z"}}
	for name, c := range map[string]struct {
		first []string
		rules []model.Rule
		rows  int
	}{
		"the first has no such rule": {nil, []model.Rule{shared}, 1},
		"the first has another": {[]string{`{"rule_id":"a.b.2","statement":"other"}`},
			[]model.Rule{{ID: "a.b.2", Books: []string{"x"}}, shared}, 2},
	} {
		files, err := joinTables([]namedTables{tablesOf("x", map[string][]string{"rules": c.first}), book("y"), book("z")}, c.rules)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := map[string]string{}
		for _, f := range files {
			got[f.Name] = string(f.Data)
		}
		if rows := strings.Count(got["rules.jsonl"], `"rule_id"`); rows != c.rows || strings.Count(got["rules.jsonl"], `"rule_id":"y:a.b.2"`) != 1 {
			t.Errorf("%s: %d rows of rules, want %d with y:a.b.2 once:\n%s", name, rows, c.rows, got["rules.jsonl"])
		}
		if want := `{"aliases":["y:a.b.old"],"id":"y:a.b.2"}` + "\n"; got["rule_lines.jsonl"] != want {
			t.Errorf("%s: the lines are %s, want %s", name, got["rule_lines.jsonl"], want)
		}
		for _, w := range []string{
			`"cited_bindings":["y:a.b.2 lint k"],"cited_rules":["y:a.b.2"],"decision_id":"y:d"`,
			`"cited_bindings":["y:a.b.2 lint k"],"cited_rules":["y:a.b.2"],"decision_id":"z:d"`,
		} {
			if !strings.Contains(got["decisions.jsonl"], w) {
				t.Errorf("%s: decisions lack %s:\n%s", name, w, got["decisions.jsonl"])
			}
		}
	}
}

// TestTheSmallerLimitOfAnAgentFileHolds: of the limits the rulebooks set for a
// file for agents the smallest holds, and one that sets none leaves another's.
//
// Risk: the files are written past the limit a rulebook sets, and check agrees.
func TestTheSmallerLimitOfAnAgentFileHolds(t *testing.T) {
	t.Parallel()
	book := func(name, limit string) namedTables {
		return tablesOf(name, map[string][]string{"rulebook_file": {`{"name":"` + name + `"` + limit + `}`}})
	}
	const key = `,"agents_max_file_bytes":`
	for name, c := range map[string]struct{ first, second, want string }{
		"the first sets none":   {"", key + "8192", "8192"},
		"the second sets none":  {key + "8192", "", "8192"},
		"the second is smaller": {key + "9000", key + "8192", "8192"},
		"the first is smaller":  {key + "8192", key + "9000", "8192"},
	} {
		files, err := joinTables([]namedTables{book("x", c.first), book("y", c.second)}, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, f := range files {
			if f.Name == "rulebook_file.jsonl" && !strings.Contains(string(f.Data), key[1:]+c.want) {
				t.Errorf("%s: the joined row is %s, want the limit %s", name, f.Data, c.want)
			}
		}
	}
}
