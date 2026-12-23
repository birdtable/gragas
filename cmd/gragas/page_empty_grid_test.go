package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// TestThePageRowsOfAReleaseWithAnEmptyProofGrid: risk: the journey of a release
// nothing was proven for reads rows the program does not write.
func TestThePageRowsOfAReleaseWithAnEmptyProofGrid(t *testing.T) {
	t.Parallel()
	cfg, dir, _, _ := tablesProject(t)
	for name, row := range map[string]string{
		"rules.jsonl":    `{"rule_id":"base.general.2","statement":"Say why.","strength":"must","status":"active","origin":"authored"}`,
		"tools.jsonl":    `{"tool_id":"t","description":"A tool.","hand_written_presets":false}`,
		"bindings.jsonl": `{"rule_id":"base.general.2","n":1,"tool_id":"t","target":"source","entry":"e","severity":"error","rung":3,"run_point":"commit"}`,
	} {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, werr := f.WriteString(row + "\n")
		if err := f.Close(); werr != nil || err != nil {
			t.Fatal(werr, err)
		}
	}
	w := testWorld(t, term.New(term.Options{Out: &bytes.Buffer{}}), cfg)
	host := w.Tree.(*hostfs.Tree)
	t.Cleanup(func() { _ = host.Close() })
	w.Tree = inFolder{Tree: w.Tree, dir: dir}
	w.Store = hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)
	root, err := w.Tree.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	contracts := jsonschema.Embedded(w.Assets, contractSchemas)
	// No proof/grid.json: nothing was proven.
	b, err := coreapi.AssembleBundle(t.Context(), w, coreapi.BundleAsk{Root: root, Contracts: contracts, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-22"}, Released: true, Derive: true})
	if err != nil {
		t.Fatal(err)
	}
	health, err := contract.EncodeHealth(b.Health)
	if err != nil {
		t.Fatalf("health: %v", err)
	}
	proof, err := contract.EncodeGrid(b.Grid)
	if err != nil {
		t.Fatalf("proof: %v", err)
	}
	got := dirRows(t, dir, []model.File{{Path: coreapi.FolderHealth, Data: health}, {Path: coreapi.FolderProof, Data: proof}}, nil)
	want, err := os.ReadFile(filepath.Join("..", "..", "explorer", "packages", "core", "test", "fixtures", "empty-grid-rows.txt"))
	if err != nil || strings.TrimSuffix(string(want), "\n") != string(got) {
		t.Errorf("the journey's fixture is not what the program writes (%v):\n%s", err, got)
	}
}
