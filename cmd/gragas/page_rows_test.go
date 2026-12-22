package main

import (
	"errors"
	"os"
	"path/filepath"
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
	files = append(files, more...)
	rb, err := hoststore.New(contract.TableFiles()).Load(t.Context(), contract.Tables(), nil, nil, files)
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), pageRulebook(t, ""), "v0.0.0-dev", nil)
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
	_, err := coreapi.PageRows(t.Context(), oneFile{data: queries}, pageRulebook(t, ""), "v0.0.0-dev", nil)
	if err == nil || !strings.Contains(err.Error(), `"literals"`) || !strings.Contains(err.Error(), `"literal"`) {
		t.Errorf("err = %v, want one naming the query and the column", err)
	}
}

// TestThePageReadsWhatTheEngineDerived: the page computes no standing or mark,
// so its rows carry what link.Derive found, and a kind is the scope's.
func TestThePageReadsWhatTheEngineDerived(t *testing.T) {
	t.Parallel()
	held := []model.Held{{Rule: "go.errors.1", Standing: model.StandingPlanned, Marks: []model.Mark{model.MarkTrial, model.MarkUnproven}}}
	doc, err := coreapi.PageRows(t.Context(), assets.New(), pageRulebook(t, ""), "v0.0.0-dev", held)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"standing":[{"id":"go.errors.1","standing":"planned"}]`,
		`"marks":[{"id":"go.errors.1","mark":"trial"},{"id":"go.errors.1","mark":"unproven"}]`,
		`"rule-kinds":[]`,
		`"kinds":[]`,
	} {
		if !strings.Contains(string(doc), want) {
			t.Errorf("the rows hold no %s:\n%s", want, doc)
		}
	}
	taken := []byte(`{"description":"d","name":"marks","sql":"SELECT rule_id AS id FROM rules"}` + "\n")
	if _, err := coreapi.PageRows(t.Context(), oneFile{data: taken}, pageRulebook(t, ""), "v0.0.0-dev", held); err == nil {
		t.Error("a page query took the name of a computed set")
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, "v0.0.0-dev", nil)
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, "v0.0.0-dev", nil)
	if err != nil {
		t.Fatalf("the rows: %v", err)
	}
	for _, want := range []string{
		`"rules":[{"id":"go.errors.1","status":"active","strength":"must"}]`,
		`"parts":[{"layer":"Language","name":"SQL","place":1,"slug":"sql"},{"layer":"Language","name":"Go","place":2,"slug":"go"}]`,
		`"rule-tools":[{"fix":false,"id":"go.errors.1","rung":3,"tool":"vet"},{"fix":true,"id":"go.errors.1","rung":4,"tool":"lint"}]`,
		`"rule-owners":[{"id":"go.errors.1","owner":"core"}]`,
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, "v0.0.0-dev", nil)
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
