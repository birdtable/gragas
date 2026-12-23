package model_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestTheDocumentsEngineIsTheFirstToWriteThisContract: a release names no
// oldest engine that can't read its documents. Whoever raises the contract
// adds its row here.
// Planted failure: DocumentsEngine left at an earlier contract's engine.
func TestTheDocumentsEngineIsTheFirstToWriteThisContract(t *testing.T) {
	t.Parallel()
	first := map[string]string{"2.1": "0.3.0", "2.3": "0.4.0", "2.5": "0.5.0", "2.6": "0.6.0"}
	want, ok := first[model.ContractVersion]
	if !ok {
		t.Fatalf("contract %s has no row naming the first gragas that writes it", model.ContractVersion)
	}
	if model.DocumentsEngine != want {
		t.Errorf("DocumentsEngine = %s, want %s, the first gragas of contract %s", model.DocumentsEngine, want, model.ContractVersion)
	}
}
