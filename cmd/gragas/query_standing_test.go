package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// TestAQuerysStandingIsWhatStatusAndExplainSay: over a rulebook kept as tables
// whose grid records a pass for the one binding of go.a.1, rule_standing says
// of every rule what status says in the project that pins it, and what explain
// says of go.a.1 in the rulebook's own folder. The binding's n leaves a gap, as a
// table may.
// Risk: a query reads no grid and calls a proven rule planned, or places a
// pass by the binding's position in the list and not by its n.
func TestAQuerysStandingIsWhatStatusAndExplainSay(t *testing.T) {
	t.Parallel()
	dir, run := queryProject(t)
	writeFiles(t, dir, map[string]string{
		"book/tools.jsonl":    `{"tool_id":"linter","description":"d","hand_written_presets":false}` + "\n",
		"book/bindings.jsonl": `{"rule_id":"go.a.1","n":3,"tool_id":"linter","target":"source","entry":"k","entry_value":"error","severity":"error","rung":1,"run_point":"edit"}` + "\n",
	})
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{
		// A cell names the binding above by its rule and the digest of what decides it.
		Binding:     "go.a.1#a820e2a17ed51adcbb59f79dc8309c6f381153c42d36420db0c10ce109be906e",
		ToolVersion: "1.0.0", Result: model.TruthPass, Rung: 1, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	writeFiles(t, dir, map[string]string{"book/proof/grid.json": string(grid)})
	read := func(folder string, out any, args ...string) {
		t.Helper()
		code, said := run(folder, append(args, "--json")...)
		if err := json.Unmarshal([]byte(said), out); code != 0 || err != nil {
			t.Fatalf("%q in %s: exit %d, %v\n%s", args, folder, code, err, said)
		}
	}
	standings := func(folder string) []string {
		t.Helper()
		var doc struct{ Rows [][]any }
		read(folder, &doc, "query", "SELECT rule_id, standing FROM rule_standing ORDER BY rule_id")
		var got []string
		for _, r := range doc.Rows {
			got = append(got, fmt.Sprint(r...))
		}
		return got
	}

	var status struct {
		Standings []struct {
			Standing string
			Rules    []struct{ ID string }
		}
	}
	read(".", &status, "status")
	var said []string
	for _, s := range status.Standings {
		for _, r := range s.Rules {
			said = append(said, fmt.Sprint(r.ID, s.Standing))
		}
	}
	slices.Sort(said)
	want := []string{"go.a.1enforced", "go.a.2planned", "go.a.3planned"}
	if !slices.Equal(said, want) {
		t.Fatalf("status: %q, want %q", said, want)
	}
	if got := standings("."); !slices.Equal(got, said) {
		t.Errorf("the project's query: %q, status says %q", got, said)
	}

	var explained struct{ Rules []struct{ Standing string } }
	read("book", &explained, "explain", "go.a.1")
	if len(explained.Rules) != 1 || explained.Rules[0].Standing != "enforced" {
		t.Fatalf("explain: %v, want enforced", explained.Rules)
	}
	if got := standings("book"); !slices.Equal(got, want) {
		t.Errorf("the rulebook's query: %q, want %q", got, want)
	}

	// A standing read from the folder's grid says that the age of its proofs
	// was not compared; a query that reads none, and one of the release, do not.
	for _, c := range []struct {
		folder, sql string
		unaged      bool
	}{
		{"book", "SELECT standing FROM rule_standing", true},
		{"book", "SELECT rule_id FROM binding_proofs", true},
		{"book", "SELECT rule_id FROM rules_in_force", false},
		{"book", "SELECT rule_id FROM entry_conflicts", false},
		{".", "SELECT standing FROM rule_standing", false},
	} {
		var doc struct {
			NotChecked []string `json:"not_checked"`
		}
		read(c.folder, &doc, "query", c.sql)
		_, text := run(c.folder, "query", c.sql)
		if got, said := slices.Contains(doc.NotChecked, coreapi.NotCheckedQueryProofAge), strings.Contains(text, "not compared"); got != c.unaged || said != c.unaged {
			t.Errorf("%s in %s: not_checked %q and\n%s\nwant the age said: %v", c.sql, c.folder, doc.NotChecked, text, c.unaged)
		}
	}
}
