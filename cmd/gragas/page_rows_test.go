package main

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The page's rows from the engine's store into its data block. The block this
// writes is a file the explorer's journey opens in both browsers, so what the
// browsers are shown is what the program writes.

const emptyRowsBlock = `<script type="application/json" data-file="rows.json"></script>`

// hostile is a definition that would close the block, add markup and run a
// handler, were any of it read as part of the page.
const hostile = `</script><script>window.__ran=1</script><b>bold</b><img src=x onerror=window.__ran=2><!--`

func pageRulebook(t *testing.T, literal string, more ...model.StoreFile) port.Rulebook {
	t.Helper()
	return pageRulebookWith(t, nil, nil, literal, more...)
}

// pageRulebookWith is pageRulebook with what is proven and what is blocked.
func pageRulebookWith(t *testing.T, proven, blocked []model.BindingPlace, literal string, more ...model.StoreFile) port.Rulebook {
	t.Helper()
	terms := `{"term_id":"hostile","definition":"` + hostile + `","status":"active"` + literal + "}\n"
	rulebook := `{"only_row":1,"rule_file_dimensions":["concern"],"contract":3,"language":"en","kind":"base","name":"n",` +
		`"version":"1.0.0","min_engine":"1.0.0","statement_words":0,"reasoning_words":0,` +
		`"checker_second_reviewer":false,"decision_required":false,"trial_releases":1,"review_days":90,` +
		`"licence_rules":"x","licence_checker_code":"x","licence_presets":"x",` +
		`"contribution":"closed","checker_proof":"isolated"}` + "\n"
	files := []model.StoreFile{
		{Name: "rulebook.jsonl", Data: []byte(rulebook)},
		{Name: "terms.jsonl", Data: []byte(terms)},
		{Name: "rules.jsonl", Data: []byte(`{"rule_id":"go.errors.1","statement":"Say what is hostile.","strength":"must","status":"active","origin":"authored"}` + "\n")},
	}
	// A file named above takes its further rows: the store takes each once.
	for _, m := range more {
		i := slices.IndexFunc(files, func(f model.StoreFile) bool { return f.Name == m.Name })
		if i < 0 {
			files = append(files, m)
			continue
		}
		files[i].Data = append(files[i].Data, m.Data...)
	}
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	maps.Copy(names, contract.HistoryTableFiles())
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), files, model.PageStanding{Proven: proven, Blocked: blocked})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	return rb
}

// TestThePageRowsCannotLeaveTheirBlock: risk: a rulebook from outside writes
// script into the page its reader opens.
func TestThePageRowsCannotLeaveTheirBlock(t *testing.T) {
	t.Parallel()
	// A step of the history whose line holds only its rule and its number.
	rb := pageRulebook(t, "", model.StoreFile{Name: "rule_history.jsonl", Data: []byte(`{"rule_id":"go.errors.1","number":1}` + "\n")})
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	got, err := coreapi.PutRows([]byte(emptyRowsBlock+"\n"), doc)
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if n := strings.Count(string(got), "<"); n != 2 {
		t.Errorf("the block holds %d of \"<\", want the two of its own tags:\n%s", n, got)
	}
	want, err := os.ReadFile(filepath.Join("..", "..", "explorer", "packages", "standalone", "test", "fixtures", "hostile-rows.txt"))
	if err != nil || string(got) != string(want) {
		t.Errorf("the journey's fixture is not what the program writes (%v):\n%s", err, got)
	}
}

// TestThePageRowsSayWhetherTheyAreOfARelease: risk: a page of a working build
// reads as a release.
func TestThePageRowsSayWhetherTheyAreOfARelease(t *testing.T) {
	t.Parallel()
	rb := pageRulebook(t, "")
	for _, released := range []bool{true, false} {
		doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", released)
		if err != nil {
			t.Fatalf("the rows: %v", err)
		}
		var got struct {
			Released *bool `json:"released"`
		}
		if err := json.Unmarshal(doc, &got); err != nil {
			t.Fatalf("read the rows: %v", err)
		}
		if got.Released == nil {
			t.Fatalf("released %v: the rows do not say it", released)
		}
		if *got.Released != released {
			t.Errorf("the rows say released %v, want %v", *got.Released, released)
		}
	}
}

func TestPutRowsRefusesAPageWithoutOneEmptyBlock(t *testing.T) {
	t.Parallel()
	for name, page := range map[string]string{
		"no block":       "<body></body>",
		"two blocks":     emptyRowsBlock + emptyRowsBlock,
		"a filled block": strings.Replace(emptyRowsBlock, "><", ">{}<", 1),
	} {
		if _, err := coreapi.PutRows([]byte(page), []byte("{}")); !errors.Is(err, coreapi.ErrPageBlock) {
			t.Errorf("%s: err = %v, want ErrPageBlock", name, err)
		}
	}
	if _, err := coreapi.PutRows([]byte(emptyRowsBlock), []byte("</script>")); err == nil {
		t.Error("text that is not JSON was put into the page")
	}
}

// TestThePageRowsHoldEachRuleOfAnOpenConflict: risk: the attention view says
// no conflict is open where one is, or names one of its two rules.
func TestThePageRowsHoldEachRuleOfAnOpenConflict(t *testing.T) {
	t.Parallel()
	entry := model.EntryRef{Tool: "golangci-lint", Target: "go", Key: "wrapcheck"}
	open := []model.Conflict{{
		Entry: entry, Differs: []string{"value"},
		Sides: []model.ConflictSide{{Rule: "go.errors.1"}, {Rule: "go.errors.2"}},
	}}
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	for _, c := range []struct {
		name, want string
		conflicts  []model.Conflict
	}{
		{"each rule of an open conflict has a row", "go.errors.1 go.errors.2", open},
		{"no open conflict gives no row", "", nil},
	} {
		rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), nil, model.PageStanding{Open: c.conflicts})
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		t.Cleanup(func() { _ = rb.Close() })
		doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
		if err != nil {
			t.Fatalf("the rows: %v", err)
		}
		var got struct {
			Rows struct {
				Conflicts []struct {
					N       int    `json:"n"`
					ID      string `json:"id"`
					Message string `json:"message"`
				} `json:"conflicts"`
			} `json:"rows"`
		}
		if err := json.Unmarshal(doc, &got); err != nil {
			t.Fatalf("read the rows: %v", err)
		}
		var rules []string
		for _, row := range got.Rows.Conflicts {
			if row.N != 1 || row.Message == "" {
				t.Errorf("%s: the row %+v is not of conflict 1 with its message", c.name, row)
			}
			rules = append(rules, row.ID)
		}
		if strings.Join(rules, " ") != c.want {
			t.Errorf("%s: the rows name %q, want %q", c.name, rules, c.want)
		}
	}
}

// oneFile is assets that answer one content for every path.
type oneFile struct {
	port.Assets
	data []byte
}

func (f oneFile) Read(string) ([]byte, error) { return f.data, nil }

// TestAPageQueryThatGivesNoValueIsRefused: the page's types hold no null.
func TestAPageQueryThatGivesNoValueIsRefused(t *testing.T) {
	t.Parallel()
	queries := []byte(`{"description":"d","name":"literals","sql":"SELECT literal FROM terms"}` + "\n")
	_, err := coreapi.PageRows(t.Context(), oneFile{data: queries}, pageRulebook(t, ""), nil, "v0.0.0-dev", false)
	if err == nil || !strings.Contains(err.Error(), `"literals"`) || !strings.Contains(err.Error(), `"literal"`) {
		t.Errorf("err = %v, want one naming the query and the column", err)
	}
}

// TestThePageReadsWhatTheEngineDerived: the page computes no standing or mark,
// so its rows carry what rule_standing says of a proven, a blocked and an
// unproven binding.
func TestThePageReadsWhatTheEngineDerived(t *testing.T) {
	t.Parallel()
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	binding := func(rule string) string {
		return `{"rule_id":"` + rule + `","n":1,"tool_id":"t","target":"go","entry":"e","severity":"error","rung":3,"run_point":"commit"}`
	}
	rule := func(id, status string) string {
		return `{"rule_id":"` + id + `","statement":"A rule.","strength":"must","status":"` + status + `","origin":"authored"}`
	}
	files := []model.StoreFile{
		lines("rules.jsonl",
			rule("go.errors.2", "trial"), rule("go.errors.3", "active"), rule("go.errors.4", "active")),
		lines("tools.jsonl", `{"tool_id":"t","description":"d","hand_written_presets":false}`),
		lines("bindings.jsonl", binding("go.errors.2"), binding("go.errors.3"), binding("go.errors.4")),
	}
	at := func(rule string) []model.BindingPlace {
		return []model.BindingPlace{{Rule: model.RuleID(rule), N: 1}}
	}
	rows := func(proven []model.BindingPlace) string {
		rb := pageRulebookWith(t, proven, at("go.errors.3"), "", files...)
		doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
		if err != nil {
			t.Fatalf("the rows: %v", err)
		}
		return string(doc)
	}
	holds := func(doc string, wants ...string) {
		for _, want := range wants {
			if !strings.Contains(doc, want) {
				t.Errorf("the rows hold no %s:\n%s", want, doc)
			}
		}
	}
	holds(rows(at("go.errors.2")),
		`"rules":[{"id":"go.errors.1","standing":"planned","status":"active","strength":"must"},`+
			`{"id":"go.errors.2","standing":"enforced","status":"trial","strength":"must"},`+
			`{"id":"go.errors.3","standing":"planned","status":"active","strength":"must"},`+
			`{"id":"go.errors.4","standing":"planned","status":"active","strength":"must"}]`,
		`"marks":[{"id":"go.errors.2","mark":"trial"},{"id":"go.errors.3","mark":"blocked"},{"id":"go.errors.4","mark":"unproven"}]`,
	)
	// The same rule without its proven row is planned, and nothing else says so.
	holds(rows(nil), `{"id":"go.errors.2","standing":"planned","status":"trial","strength":"must"}`)
}

// TestThePageReadsARulesHistory: each line of the history that is about a rule,
// by its place in the file, a field the line does not hold as "".
func TestThePageReadsARulesHistory(t *testing.T) {
	t.Parallel()
	rb := pageRulebook(t, "", model.StoreFile{Name: "rule_history.jsonl", Data: []byte(
		`{"rule_id":"go.errors.1","number":2,"kind":"promote","at":"2026-09-03T09:00:00Z","who":"sam","plan":"p","decision":"d","status_after":"trial"}` + "\n" +
			`{"number":3,"kind":"release"}` + "\n" +
			`{"rule_id":"go.errors.1","number":1}` + "\n")})
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	want := `"rule-history":[{"decision":"","id":"go.errors.1","kind":"","made_at":"","number":1,"plan":"","status_after":"","who":""},` +
		`{"decision":"d","id":"go.errors.1","kind":"promote","made_at":"2026-09-03T09:00:00Z","number":2,"plan":"p","status_after":"trial","who":"sam"}]`
	if !strings.Contains(string(doc), want) {
		t.Errorf("the rows hold no %s:\n%s", want, doc)
	}
}

// TestThePageReadsTheKindsOfAScope: a tag of the kind dimension is a kind
// unless a path matcher makes globs of it, as the rulebook's reader has it.
func TestThePageReadsTheKindsOfAScope(t *testing.T) {
	t.Parallel()
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	rb := pageRulebook(t, "",
		lines("dimensions.jsonl", `{"dimension_id":"kind","description":"d"}`),
		lines("tags.jsonl",
			`{"tag_id":"kind.cli","dimension_id":"kind","description":"d","position":2}`,
			`{"tag_id":"kind.service","dimension_id":"kind","description":"d","position":1}`,
			`{"tag_id":"kind.globbed","dimension_id":"kind","description":"d"}`),
		lines("tag_matchers.jsonl", `{"tag_id":"kind.globbed","matcher_kind":"path","pattern":"a/**"}`),
		lines("scopes.jsonl", `{"scope_id":"s","description":"d"}`, `{"scope_id":"s2","description":"d"}`),
		lines("scope_tags.jsonl",
			`{"scope_id":"s","tag_id":"kind.cli","is_excluded":false}`,
			`{"scope_id":"s","tag_id":"kind.globbed","is_excluded":false}`,
			`{"scope_id":"s2","tag_id":"kind.cli","is_excluded":false}`),
		lines("rule_scopes.jsonl", `{"rule_id":"go.errors.1","scope_id":"s"}`, `{"rule_id":"go.errors.1","scope_id":"s2"}`),
	)
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"rule-kinds":[{"id":"go.errors.1","kind":"cli"}]`,
		`"kinds":[{"slug":"service"},{"slug":"cli"},{"slug":"globbed"}]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
}

// TestThePageReadsWhatARuleIsFiledUnder: the parts with their layers, the
// tools of a rule once each, and its owner tag.
func TestThePageReadsWhatARuleIsFiledUnder(t *testing.T) {
	t.Parallel()
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	entry := func(n, tool, entry, rung, more string) string {
		return `{"rule_id":"go.errors.1","n":` + n + `,"tool_id":"` + tool + `","target":"go","entry":"` + entry +
			`","severity":"error","rung":` + rung + `,"run_point":"commit"` + more + `}`
	}
	rb := pageRulebook(t, "",
		lines("dimensions.jsonl", `{"dimension_id":"layer","description":"d"}`,
			`{"dimension_id":"part","description":"d"}`, `{"dimension_id":"owner","description":"d"}`),
		lines("tags.jsonl",
			`{"tag_id":"language","dimension_id":"layer","description":"d","name":"Language","position":1}`,
			`{"tag_id":"go","dimension_id":"part","description":"Go","position":2}`,
			`{"tag_id":"sql","dimension_id":"part","description":"d","name":"SQL","position":1}`,
			`{"tag_id":"owner.core","dimension_id":"owner","description":"d"}`),
		lines("tag_relations.jsonl", `{"tag_id":"go","related_tag_id":"language","relation":"implies"}`,
			`{"tag_id":"sql","related_tag_id":"language","relation":"implies"}`),
		lines("rule_tags.jsonl", `{"rule_id":"go.errors.1","tag_id":"owner.core"}`),
		lines("tools.jsonl", `{"tool_id":"vet","description":"d","hand_written_presets":false}`,
			`{"tool_id":"lint","description":"d","hand_written_presets":false}`),
		lines("bindings.jsonl", entry("1", "vet", "a", "3", ""), entry("2", "lint", "b", "1", `,"remedy":"lint --fix"`),
			entry("3", "lint", "c", "4", "")),
	)
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"rules":[{"id":"go.errors.1","standing":"planned","status":"active","strength":"must"}]`,
		`"parts":[{"layer":"Language","name":"SQL","slug":"sql"},{"layer":"Language","name":"Go","slug":"go"}]`,
		`"rule-tools":[{"fix":false,"id":"go.errors.1","rung":3,"tool":"vet"},{"fix":true,"id":"go.errors.1","rung":4,"tool":"lint"}]`,
		`"rule-owners":[{"id":"go.errors.1","owner":"core"}]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
}

// TestThePageReadsAWholeRule: the rule view joins nothing, so its sets carry a
// rule's pairs, bindings, decisions, sources, links and replacement, each in
// the order the view draws it.
func TestThePageReadsAWholeRule(t *testing.T) {
	t.Parallel()
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	binding := func(n, entry, value, rung string) string {
		return `{"rule_id":"go.errors.2","n":` + n + `,"tool_id":"t","target":"go","entry":"` + entry +
			`","entry_value":` + value + `,"severity":"error","rung":` + rung + `,"run_point":"review"}`
	}
	decision := func(slug, day string) string {
		return `{"decision_id":"` + slug + `","title":"T","text":"x","rejected":[],"cited_sources":[],"cited_bindings":[],"cited_rules":["go.errors.2"],"who":"w","decided_on":"` + day + `"}`
	}
	source := func(id string) string {
		return `{"source_id":"` + id + `","kind":"study","title":"S","locator":"l"}`
	}
	cited := func(n, id, location string) string {
		return `{"rule_id":"go.errors.2","n":` + n + `,"source_id":"` + id + `","backs":"statement","location":"` + location + `"}`
	}
	link := func(kind, to string) string {
		return `{"rule_id":"go.errors.2","relation":"` + kind + `","related_rule_id":"` + to + `"}`
	}
	rb := pageRulebookWith(t, []model.BindingPlace{{Rule: "go.errors.2", N: 2}}, nil, "",
		lines("rules.jsonl",
			`{"rule_id":"go.errors.2","statement":"A rule.","strength":"must","status":"active","origin":"authored","review_by":"2027-03-01"}`,
			`{"rule_id":"go.errors.3","statement":"A rule.","strength":"must","status":"retired","origin":"authored","replaced_by_rule_id":"go.errors.2"}`),
		lines("tools.jsonl", `{"tool_id":"t","description":"d","hand_written_presets":false}`),
		lines("rule_reasoning.jsonl", `{"rule_id":"go.errors.2","pros":[],"cons":[],"decision":"sooner"}`,
			`{"rule_id":"go.errors.3","pros":[],"cons":[]}`),
		lines("example_pairs.jsonl", `{"rule_id":"go.errors.2","number":1,"target":"go"}`),
		lines("bindings.jsonl", binding("1", "a person looks", `"Is it said?"`, "6"), binding("2", "e", `{"k":1}`, "1")),
		lines("decisions.jsonl", decision("later", "2026-02-01"), decision("sooner", "2026-01-01")),
		lines("sources.jsonl", source("a"), source("b")),
		lines("rule_sources.jsonl", cited("1", "b", "1"), cited("2", "a", "2"), cited("3", "b", "3")),
		lines("rule_relations.jsonl", link("covers", "go.errors.1"), link("relates", "go.errors.3"), link("conflicts", "go.errors.1")),
	)
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"rule-pairs":[{"id":"go.errors.2","number":1,"target":"go"}]`,
		`"rule-bindings":[{"id":"go.errors.2","key":"a person looks","kind":"go","pair_path":"","proven":false,"question":"Is it said?","remedy":"","run_point":"review","rung":6,"tool":"t","value":"\"Is it said?\""},` +
			`{"id":"go.errors.2","key":"e","kind":"go","pair_path":"","proven":true,"question":"","remedy":"","run_point":"review","rung":1,"tool":"t","value":"{\"k\":1}"}]`,
		`"rule-decisions":[{"date":"2026-01-01","id":"go.errors.2","slug":"sooner","title":"T","who":"w"},` +
			`{"date":"2026-02-01","id":"go.errors.2","slug":"later","title":"T","who":"w"}]`,
		`"rule-sources":[{"id":"go.errors.2","kind":"study","locator":"l","slug":"b","title":"S"},` +
			`{"id":"go.errors.2","kind":"study","locator":"l","slug":"a","title":"S"}]`,
		`"rule-relations":[{"id":"go.errors.2","kind":"see-also","rule":"go.errors.3"},` +
			`{"id":"go.errors.2","kind":"conflicts-with","rule":"go.errors.1"},` +
			`{"id":"go.errors.2","kind":"refines","rule":"go.errors.1"}]`,
		`"rule-replacements":[{"id":"go.errors.3","replacement":"go.errors.2"}]`,
		`"rule-reviews":[{"id":"go.errors.2","review_by":"2027-03-01"}]`,
		`"rule-settled":[{"id":"go.errors.2"}]`,
		`"rulebook":[{"decision_required":false,"language":"en","trial_releases":1}]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
}

// TestThePageReadsWhatARulebookIsBuiltOn: the identity row, the parent, the
// imports by their rulebook, and the parts of each in the order written, none
// for an import of every part.
func TestThePageReadsWhatARulebookIsBuiltOn(t *testing.T) {
	t.Parallel()
	hash := "t2:" + strings.Repeat("a", 64)
	imported := func(name, takes string) string {
		return `{"other_rulebook":"` + name + `","version":"0.3.0","content_hash":"` + hash + `","takes":[` + takes + `]}`
	}
	rb := pageRulebook(t, "",
		model.StoreFile{Name: "rulebook_extends.jsonl", Data: []byte(`{"other_rulebook":"parent","version":"0.9.0","content_hash":"` + hash + `"}` + "\n")},
		model.StoreFile{Name: "rulebook_imports.jsonl", Data: []byte(imported("z", `"part:sql","part:go"`) + "\n" + imported("a", "") + "\n")},
	)
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"identity":[{"contribution":"closed","decision_required":false,"kind":"base","licence_checker_code":"x","licence_presets":"x","licence_rules":"x","name":"n","review_days":90,"trial_releases":1,"version":"1.0.0"}]`,
		`"extends":[{"rulebook":"parent","version":"0.9.0"}]`,
		`"imports":[{"content_hash":"` + hash + `","rulebook":"a","version":"0.3.0"},{"content_hash":"` + hash + `","rulebook":"z","version":"0.3.0"}]`,
		`"import-parts":[{"part":"sql","rulebook":"z"},{"part":"go","rulebook":"z"}]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
}

// TestThePageReadsWhatARuleIsRelatedTo: each source a rule rests on once, in
// the order first cited; the parts its scope names, not an excluded one; its
// bindings; and the decisions by their day, each with its sources, then rules,
// then bindings as tool/key.
func TestThePageReadsWhatARuleIsRelatedTo(t *testing.T) {
	t.Parallel()
	lines := func(name string, rows ...string) model.StoreFile {
		return model.StoreFile{Name: name, Data: []byte(strings.Join(rows, "\n") + "\n")}
	}
	source := func(id string) string {
		return `{"source_id":"` + id + `","kind":"guide","title":"The ` + id + `","locator":"https://example.com/` + id + `"}`
	}
	cites := func(n, id string) string {
		return `{"rule_id":"go.errors.1","n":` + n + `,"source_id":"` + id + `","backs":"statement","location":"` + n + `","says":"It does."}`
	}
	binding := func(n, tool, entry string) string {
		return `{"rule_id":"go.errors.1","n":` + n + `,"tool_id":"` + tool + `","target":"go","entry":"` + entry +
			`","severity":"error","rung":3,"run_point":"commit"}`
	}
	decision := func(id, day, sources, rules, bindings string) string {
		return `{"decision_id":"` + id + `","title":"` + id + `","text":"Do it.","rejected":["not it"],"cited_sources":[` + sources +
			`],"cited_rules":[` + rules + `],"cited_bindings":[` + bindings + `],"who":"sam","decided_on":"` + day + `"}`
	}
	rb := pageRulebook(t, "",
		lines("sources.jsonl", source("b"), source("a")),
		lines("rule_sources.jsonl", cites("1", "b"), cites("2", "a"), cites("3", "b")),
		lines("dimensions.jsonl", `{"dimension_id":"part","description":"d"}`),
		lines("tags.jsonl", `{"tag_id":"go","dimension_id":"part","description":"d"}`,
			`{"tag_id":"sql","dimension_id":"part","description":"d"}`),
		lines("scopes.jsonl", `{"scope_id":"s","description":"d"}`),
		lines("scope_tags.jsonl", `{"scope_id":"s","tag_id":"go","is_excluded":false}`,
			`{"scope_id":"s","tag_id":"sql","is_excluded":true}`),
		lines("rule_scopes.jsonl", `{"rule_id":"go.errors.1","scope_id":"s"}`),
		lines("tools.jsonl", `{"tool_id":"vet","description":"d","hand_written_presets":false}`,
			`{"tool_id":"lint","description":"d","hand_written_presets":false}`),
		lines("bindings.jsonl", binding("1", "vet", "a"), binding("2", "lint", "b")),
		lines("decisions.jsonl",
			decision("later", "2026-02-03", `"a"`, `"go.errors.1"`, `"go.errors.1 lint b"`),
			decision("first", "2026-01-02", "", "", "")),
	)
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev", false)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"sources":[{"slug":"a","title":"The a"},{"slug":"b","title":"The b"}]`,
		`"rule-sources":[{"id":"go.errors.1","kind":"guide","locator":"https://example.com/b","slug":"b","title":"The b"},` +
			`{"id":"go.errors.1","kind":"guide","locator":"https://example.com/a","slug":"a","title":"The a"}]`,
		`"rule-parts":[{"id":"go.errors.1","part":"go"}]`,
		`"bindings":[{"entry":"a","id":"go.errors.1","tool":"vet"},{"entry":"b","id":"go.errors.1","tool":"lint"}]`,
		`"decisions":[{"slug":"first","title":"first"},{"slug":"later","title":"later"}]`,
		`"decision-cites":[{"id":"later","kind":"source","ref":"a"},{"id":"later","kind":"rule","ref":"go.errors.1"},` +
			`{"id":"later","kind":"tool-entry","ref":"lint/b"}]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
}
