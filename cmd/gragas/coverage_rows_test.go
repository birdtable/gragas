package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/assets"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// provenCell is the text a grid holds for the first binding of base.general.2
// below: its rule and the digest of the binding. A stale one leaves the rule
// planned, which the test refuses.
const provenCell = "base.general.2#c28ab65662ddd7446d7b9afefaaafb9c364cbd1823baf0c6bec4fccdceb59f3f"

// coverageTables are the rows added to a new rulebook, which has
// base.general.1: a rule enforced by a proven entry, a rung-0 preset adopted
// whole, a rule reviewed by a person, a proposed and a retired one, an entry two
// rules hold, an off entry, an entry no rule names (in the upstream's set) and
// an imported rule, which has no entry.
func coverageTables() map[string][]string {
	rule := func(n, status, origin, more string) string {
		return `{"rule_id":"base.general.` + n + `","statement":"Say why.","strength":"must","status":"` + status + `","origin":"` + origin + `"` + more + `}`
	}
	entry := func(rule, n, tool, key, rung, severity, more string) string {
		return `{"rule_id":"base.general.` + rule + `","n":` + n + `,"tool_id":"` + tool + `","target":"source","entry":"` + key +
			`","severity":"` + severity + `","rung":` + rung + `,"run_point":"review"` + more + `}`
	}
	return map[string][]string{
		"rules.jsonl": {
			rule("2", "trial", "authored", ""), rule("3", "active", "authored", ""), rule("4", "proposed", "authored", ""),
			rule("5", "retired", "authored", ""), rule("6", "active", "imported", ""), rule("7", "active", "authored", ""),
		},
		"tools.jsonl": {
			`{"tool_id":"t","description":"A tool.","hand_written_presets":false}`,
			`{"tool_id":"review","description":"A reader.","hand_written_presets":false}`,
		},
		"example_pairs.jsonl": {`{"rule_id":"base.general.3","number":1,"target":"source"}`},
		"bindings.jsonl": {
			entry("2", "1", "t", "both", "3", "error", ""), entry("2", "2", "t", "preset", "0", "error", ""),
			entry("3", "1", "t", "both", "3", "error", ""), entry("3", "2", "review", "asked", "6", "error", `,"pair":1,"entry_value":"a person looks"`),
			entry("4", "1", "t", "proposed", "3", "error", ""),
			entry("5", "1", "t", "both", "3", "error", ""), entry("5", "2", "t", "retired", "3", "error", ""),
			entry("7", "1", "t", "quiet", "3", "off", `,"reason":"not here"`),
		},
	}
}

// TestThePageRowsCountCoverageAsTheBundleDoes: risk: the page's coverage view,
// which only groups what its queries give, counts other rules or entries than
// the engine does.
func TestThePageRowsCountCoverageAsTheBundleDoes(t *testing.T) {
	t.Parallel()
	cfg, dir, _, _ := tablesProject(t)
	// the rows of the rule tables go into the rule lines together, so that a
	// binding's rule is there when it is written
	ruleRowsOf := map[string]string{}
	for name, rows := range coverageTables() {
		if isRows(name) {
			ruleRowsOf[name] = readIn(t, dir, name) + strings.Join(rows, "\n") + "\n"
			continue
		}
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := f.WriteString(strings.Join(rows, "\n") + "\n")
		if err := f.Close(); werr != nil || err != nil {
			t.Fatal(werr, err)
		}
	}
	writeRows(t, dir, ruleRowsOf)
	writeIn(t, dir, "upstream/t.flat.json", `{"version":1,"tool":"t","sets":[{"preset":"preset","entries":["member","unexplained"]}],"observed":["member","unexplained"]}`)
	w := testWorld(t, term.New(term.Options{Out: &bytes.Buffer{}}), cfg)
	host := w.Tree.(*hostfs.Tree)
	t.Cleanup(func() { _ = host.Close() })
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	grid, err := contract.EncodeGrid(model.ProofGrid{Cells: []model.Cell{{Binding: provenCell, ToolVersion: "1.0.0", Result: "pass", Rung: 3, Level: model.RunPair}}})
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, "proof/grid.json", string(grid))
	contracts := jsonschema.Embedded(w.Assets, contractSchemas)
	b, err := coreapi.AssembleBundle(t.Context(), w, coreapi.BundleAsk{Root: root, Contracts: contracts, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-22"}, Released: true, Derive: true})
	if err != nil {
		t.Fatal(err)
	}
	data, err := coreapi.EncodeBundle(w, b, contracts)
	if err != nil {
		t.Fatal(err)
	}
	var bundle coverageLists
	if err := json.Unmarshal(data, &bundle); err != nil {
		t.Fatal(err)
	}
	rows := coverageRows(t, dir, []model.BindingPlace{{Rule: "base.general.2", N: 1}})

	// The book has each case, or the comparison below proves less than it says.
	standings := map[string]string{}
	for _, r := range rows.Rules {
		standings[r.ID] = r.Standing
	}
	want := map[string]string{}
	for _, r := range bundle.Rules {
		want[r.ID] = r.Standing
	}
	if !maps.Equal(standings, want) {
		t.Errorf("standings = %v, the bundle says %v", standings, want)
	}
	for id, standing := range map[string]string{"base.general.2": "enforced", "base.general.3": "reviewed", "base.general.4": "proposed", "base.general.5": "retired"} {
		if want[id] != standing {
			t.Fatalf("%s is %q, the case wants %q", id, want[id], standing)
		}
	}
	rows.same(t, bundle)
}

// coverageLists is what the coverage view read of a bundle.
type coverageLists struct {
	Rules []struct {
		ID       string `json:"id"`
		Standing string `json:"standing"`
		Origin   string `json:"origin"`
	} `json:"rules"`
	Bindings []struct {
		Rule     string `json:"rule"`
		Tool     string `json:"tool"`
		Key      string `json:"key"`
		Severity string `json:"severity"`
	} `json:"bindings"`
	Coverage struct {
		Held   []string `json:"rules_to_bindings"`
		Traced []string `json:"bindings_to_rules"`
	} `json:"coverage"`
}

// coveragePage is the rows.json lists the coverage view reads in their place.
type coveragePage struct {
	Rules    []struct{ ID, Standing string } `json:"rules"`
	Held     []struct{ ID string }           `json:"rules-held"`
	Imported []struct{ ID string }           `json:"rules-imported"`
	Entries  []struct {
		ID, Tool, Entry string
		Traced          bool
	} `json:"coverage-entries"`
}

// coverageRows is the page's rows of the tables in dir.
func coverageRows(t *testing.T, dir string, proven []model.BindingPlace) coveragePage {
	t.Helper()
	var got struct {
		Rows coveragePage `json:"rows"`
	}
	if err := json.Unmarshal(dirRows(t, dir, nil, proven), &got); err != nil {
		t.Fatal(err)
	}
	return got.Rows
}

// dirRows is the rows.json of the tables in dir beside a release's files.
func dirRows(t *testing.T, dir string, release []model.File, proven []model.BindingPlace) []byte {
	t.Helper()
	names := contract.TableFiles()
	var files []model.StoreFile
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, model.StoreFile{Name: name, Data: data})
	}
	maps.Copy(names, contract.StandingTableFiles())
	rb, err := coreapi.PageRulebook(t.Context(), hoststore.New(names, nil), files, model.PageStanding{Proven: proven})
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	t.Cleanup(func() { _ = rb.Close() })
	doc, err := coreapi.PageRows(t.Context(), assets.New(), rb, release, "v0.0.0-dev", true)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

// same compares the page's lists with the bundle's: which rules are held, which
// are imported, and each entry a binding that is on names, traced or not.
func (p coveragePage) same(t *testing.T, b coverageLists) {
	t.Helper()
	var held, imported, wantImported, entries, wantEntries []string
	for _, r := range p.Held {
		held = append(held, r.ID)
	}
	for _, r := range p.Imported {
		imported = append(imported, r.ID)
	}
	for _, r := range b.Rules {
		if r.Origin == "imported" {
			wantImported = append(wantImported, r.ID)
		}
	}
	for _, e := range p.Entries {
		entries = append(entries, fmt.Sprintf("%s/%s %s %t", e.Tool, e.Entry, e.ID, e.Traced))
	}
	for _, x := range b.Bindings {
		unit := x.Tool + "/" + x.Key
		if x.Severity != "off" {
			wantEntries = append(wantEntries, fmt.Sprintf("%s %s %t", unit, x.Rule, slices.Contains(b.Coverage.Traced, unit)))
		}
	}
	for name, pair := range map[string][2][]string{
		"rules-held":       {held, b.Coverage.Held},
		"rules-imported":   {imported, wantImported},
		"coverage-entries": {entries, wantEntries},
	} {
		got, want := slices.Sorted(slices.Values(pair[0])), slices.Compact(slices.Sorted(slices.Values(pair[1])))
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s = %v, the bundle says %v", name, got, want)
		}
	}
}
