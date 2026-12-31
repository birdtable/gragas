package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAnUpgradeMakesNoAgentFileOfAPrivateRulebook: where the pin does not say
// private, an upgrade plans no agent file, names those written before and
// leaves the lock's list of them.
//
// Risk: the files are planned from the release's tables, which hold the texts.
// Planted: the rulebook's flag passed over.
func TestAnUpgradeMakesNoAgentFileOfAPrivateRulebook(t *testing.T) {
	t.Parallel()
	book := model.Book{}
	book.Identity.Private = true
	lock := model.LockRecord{Written: []model.WrittenFile{{Path: "AGENTS.md", Plugin: "helper"}}}
	w := &upgradeWrite{r: upgradeRead{lock: &lock, say: func(s string) string { return s }}}
	if err := w.harnesses(t.Context(), pinnedRelease{built: &book}); err != nil {
		t.Fatalf("harnesses = %v", err)
	}
	if w.folders != nil || len(w.agents.targets) != 0 {
		t.Errorf("planned %v in %v, want nothing", w.agents.targets, w.folders)
	}
	if len(w.kept) != 1 || !strings.Contains(w.kept[0], "is private") || !strings.Contains(w.kept[0], "AGENTS.md") {
		t.Errorf("said %q, want the reason and AGENTS.md", w.kept)
	}
}
