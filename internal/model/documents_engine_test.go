package model_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheDocumentsEngineIsTheFirstToWriteThisContract: a release names no
// oldest engine that can't read its documents. Whoever raises the contract
// adds its row here.
// Planted failure: DocumentsEngine left at an earlier contract's engine.
func TestTheDocumentsEngineIsTheFirstToWriteThisContract(t *testing.T) {
	t.Parallel()
	first := map[string]string{"2.1": "0.3.0", "2.3": "0.4.0", "2.5": "0.5.0", "2.6": "0.6.0", "3.0": "0.7.0", "3.1": "0.9.0", "3.2": "0.13.0", "3.3": "0.13.0"}
	want, ok := first[model.ContractVersion]
	if !ok {
		t.Fatalf("contract %s has no row naming the first gragas that writes it", model.ContractVersion)
	}
	if model.DocumentsEngine != want {
		t.Errorf("DocumentsEngine = %s, want %s, the first gragas of contract %s", model.DocumentsEngine, want, model.ContractVersion)
	}
}

// TestAReleaseIsNotOlderThanTheDocumentsEngine: once changie has batched every
// change, its newest version is the one about to be tagged, and a gragas older
// than DocumentsEngine would refuse every rulebook release and name a version
// that does not exist.
// Planted failure: the release batched under a number below DocumentsEngine.
func TestAReleaseIsNotOlderThanTheDocumentsEngine(t *testing.T) {
	t.Parallel()
	pending, err := filepath.Glob("../../.changes/unreleased/*.yaml")
	if err != nil || len(pending) > 0 {
		return // the next version is not named yet
	}
	batched, err := filepath.Glob("../../.changes/v*.md")
	if err != nil || len(batched) == 0 {
		t.Fatalf("no batched version found: %v", err)
	}
	newest := "0.0.0"
	for _, p := range batched {
		if v := strings.TrimSuffix(filepath.Base(p)[1:], ".md"); model.VersionWhole(v) && model.CompareVersions(v, newest) > 0 {
			newest = v
		}
	}
	if model.CompareVersions(newest, model.DocumentsEngine) < 0 {
		t.Errorf("the release batched is %s, older than DocumentsEngine %s", newest, model.DocumentsEngine)
	}
}
