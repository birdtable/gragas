package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheProvenQueryOnThePagesProofRows: a grid's cells, named as the page
// names them and written as the page's rulebook writes them, answer the query
// with the bindings the shared cases name. A cell of a changed binding names
// none and has no row. Risk: the page
// shows a rule as enforced by a binding nothing proves.
func TestTheProvenQueryOnThePagesProofRows(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "internal", "core", "api", "testdata", "proven", "cases.json"))
	if err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	var file struct {
		Cases []struct {
			Bindings []struct {
				Tool  string `json:"tool"`
				Entry string `json:"entry"`
				Rung  int    `json:"rung"`
			} `json:"bindings"`
			Cells []struct {
				Binding int         `json:"binding"`
				Version string      `json:"version"`
				Rung    int         `json:"rung"`
				Result  model.Truth `json:"result"`
				Changed bool        `json:"changed"`
			} `json:"cells"`
		} `json:"cases"`
		Sets []struct {
			Name   string          `json:"name"`
			Tested []model.Version `json:"tested"`
			Proven []string        `json:"proven"`
		} `json:"sets"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("read the cases: %v", err)
	}
	if len(file.Cases) == 0 || len(file.Sets) == 0 {
		t.Fatal("the file holds no case or no tested set")
	}
	lines := map[string][]byte{}
	// every value of the cases is plain ASCII, which %q writes as JSON does
	row := func(table string, values map[string]any) {
		var members []string
		for _, name := range slices.Sorted(maps.Keys(values)) {
			format := "%q:%v"
			if _, text := values[name].(string); text {
				format = "%q:%q"
			}
			members = append(members, fmt.Sprintf(format, name, values[name]))
		}
		lines[table] = fmt.Appendf(lines[table], "{%s}\n", strings.Join(members, ","))
	}
	for _, tool := range []string{"linter", "other", "gragas"} {
		row("tools", map[string]any{"tool_id": tool, "description": "A made-up tool.", "hand_written_presets": false})
	}
	var cells []model.Cell
	var book model.Book
	for i, c := range file.Cases {
		id := fmt.Sprintf("go.case.%d", i+1)
		row("rules", map[string]any{"rule_id": id, "statement": "A made-up rule.", "strength": "must", "status": "active", "origin": "authored"})
		rule := model.Rule{ID: model.RuleID(id)}
		for n, b := range c.Bindings {
			rule.Bindings = append(rule.Bindings, model.Binding{
				Tool: b.Tool, Target: "go", Key: b.Entry, Rung: model.Rung(b.Rung), Severity: "error", RunPoint: "commit",
			})
			row("bindings", map[string]any{"rule_id": id, "n": n + 1, "tool_id": b.Tool, "target": "go", "entry": b.Entry, "severity": "error", "rung": b.Rung, "run_point": "commit"})
		}
		book.Rules = append(book.Rules, rule)
		for _, cell := range c.Cells {
			b := rule.Bindings[cell.Binding]
			if cell.Changed {
				b.Severity = "warning"
			}
			cells = append(cells, model.Cell{Binding: coreapi.CellBinding(b.Ref(rule.ID)), ToolVersion: cell.Version, Rung: cell.Rung, Result: cell.Result})
		}
	}
	// the query as core/link writes it, which this package may not import
	source, err := os.ReadFile(filepath.Join("..", "..", "internal", "core", "link", "views_proof.go"))
	if err != nil {
		t.Fatalf("read the query: %v", err)
	}
	_, after, _ := strings.Cut(string(source), "ProvenQuery = `")
	query, _, found := strings.Cut(after, "`")
	if !found {
		t.Fatal("views_proof.go holds no ProvenQuery")
	}
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	maps.Copy(names, contract.HistoryTableFiles())
	for _, set := range file.Sets {
		t.Run(set.Name, func(t *testing.T) {
			t.Parallel()
			var files []model.StoreFile
			for _, table := range slices.Sorted(maps.Keys(lines)) {
				files = append(files, model.StoreFile{Name: table + ".jsonl", Data: lines[table]})
			}
			var tested []byte
			for _, v := range set.Tested {
				tested = fmt.Appendf(tested, "{\"tool_id\":%q,\"version\":%q}\n", v.Name, v.Version)
			}
			if len(tested) > 0 {
				files = append(files, model.StoreFile{Name: "tested_tools.jsonl", Data: tested})
			}
			rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), files, model.PageStanding{Cells: coreapi.PageCells(book, cells)})
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			t.Cleanup(func() { _ = rb.Close() })
			rows, err := rb.Select(t.Context(), query)
			if err != nil {
				t.Fatalf("run the query: %v", err)
			}
			got := []string{}
			for _, r := range rows.Rows {
				got = append(got, fmt.Sprint(r[0], " ", r[1]))
			}
			slices.Sort(got)
			if !slices.Equal(got, set.Proven) {
				t.Errorf("the query proves %v, the cases name %v", got, set.Proven)
			}
		})
	}
}

// TestTheProvenQueryAsksNoTestedVersionOfACheckTakenFromABase: in a release on
// a base, a binding on a check the base gave is proven by the cells the release
// holds, whatever the rulebook's own tested set says, and any other binding
// still needs a cell under each tested version of its tool. Risk: the page
// shows a base's rule unproven, or an own one proven that no run judged.
func TestTheProvenQueryAsksNoTestedVersionOfACheckTakenFromABase(t *testing.T) {
	t.Parallel()
	source, err := os.ReadFile(filepath.Join("..", "..", "internal", "core", "link", "views_proof.go"))
	if err != nil {
		t.Fatalf("read the query: %v", err)
	}
	_, after, _ := strings.Cut(string(source), "ProvenQuery = `")
	query, _, found := strings.Cut(after, "`")
	if !found {
		t.Fatal("views_proof.go holds no ProvenQuery")
	}
	names := contract.TableFiles()
	maps.Copy(names, contract.StandingTableFiles())
	maps.Copy(names, contract.HistoryTableFiles())
	// rules 1 to 3 bind: a check taken, a check of its own, a check taken
	// with no release below
	bound := []string{"theirs", "ours", "theirs"}
	for name, c := range map[string]struct {
		bases string
		want  []string
	}{
		"on a base": {bases: `{"other_rulebook":"company","version":"0.9.0","fingerprint":"h1:x"}` + "\n", want: []string{"go.case.1 1", "go.case.3 1"}},
		"on none":   {want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lines := map[string]string{
				"tools.jsonl": `{"tool_id":"linter","description":"A made-up tool.","hand_written_presets":false}` + "\n",
				"checkers.jsonl": `{"name":"theirs","tool":"linter","publisher":"them","licence":"MIT","from":"company"}` + "\n" +
					`{"name":"ours","tool":"linter","publisher":"us","licence":"MIT"}` + "\n",
				"tested_tools.jsonl": `{"tool_id":"linter","version":"2.0.0"}` + "\n",
			}
			if c.bases != "" {
				lines["rulebook_bases.jsonl"] = c.bases
				lines["rulebook_base.jsonl"] = `{"other_rulebook":"company","version":"0.9.0","source":"https://example.com/base.git","fingerprint":"h1:x","publishers":[]}` + "\n"
			}
			var book model.Book
			var cells []model.Cell
			for i, checker := range bound {
				id := fmt.Sprintf("go.case.%d", i+1)
				rule := model.Rule{ID: model.RuleID(id), Bindings: []model.Binding{{Tool: "linter", Target: "go", Key: checker, Rung: 1, Severity: "error", RunPoint: "commit"}}}
				book.Rules = append(book.Rules, rule)
				cells = append(cells, model.Cell{Binding: coreapi.CellBinding(rule.Bindings[0].Ref(rule.ID)), ToolVersion: "1.0.0", Rung: 1, Result: model.TruthPass})
				lines["rules.jsonl"] += fmt.Sprintf(`{"rule_id":%q,"statement":"A made-up rule.","strength":"must","status":"active","origin":"authored"}`, id) + "\n"
				lines["bindings.jsonl"] += fmt.Sprintf(`{"rule_id":%q,"n":1,"tool_id":"linter","target":"go","entry":%q,"checker":%q,"severity":"error","rung":1,"run_point":"commit"}`, id, checker, checker) + "\n"
			}
			var files []model.StoreFile
			for _, table := range slices.Sorted(maps.Keys(lines)) {
				files = append(files, model.StoreFile{Name: table, Data: []byte(lines[table])})
			}
			rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), files, model.PageStanding{Cells: coreapi.PageCells(book, cells)})
			if err != nil {
				t.Fatalf("load: %v", err)
			}
			t.Cleanup(func() { _ = rb.Close() })
			rows, err := rb.Select(t.Context(), query)
			if err != nil {
				t.Fatalf("run the query: %v", err)
			}
			got := []string{}
			for _, r := range rows.Rows {
				got = append(got, fmt.Sprint(r[0], " ", r[1]))
			}
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("the query proves %v, want %v", got, c.want)
			}
		})
	}
}
