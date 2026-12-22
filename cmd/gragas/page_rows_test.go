package main

import (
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
	rulebook := `{"only_row":1,"rule_file_dimensions":["concern"],"contract":2,"language":"en","kind":"base","name":"n",` +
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
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names), files, proven, blocked)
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), pageRulebook(t, ""), nil, "v0.0.0-dev")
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
	_, err := coreapi.PageRows(t.Context(), oneFile{data: queries}, pageRulebook(t, ""), nil, "v0.0.0-dev")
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
		doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev")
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev")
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev")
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, nil, "v0.0.0-dev")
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
