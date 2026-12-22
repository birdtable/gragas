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

func pageRulebook(t *testing.T, literal string) port.Rulebook {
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
	rb, err := hoststore.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), nil, nil, files)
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
	doc, err := coreapi.PageRows(t.Context(), assets.New(), pageRulebook(t, ""), "v0.0.0-dev")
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
	_, err := coreapi.PageRows(t.Context(), oneFile{data: queries}, pageRulebook(t, ""), "v0.0.0-dev")
	if err == nil || !strings.Contains(err.Error(), `"literals"`) || !strings.Contains(err.Error(), `"literal"`) {
		t.Errorf("err = %v, want one naming the query and the column", err)
	}
}
