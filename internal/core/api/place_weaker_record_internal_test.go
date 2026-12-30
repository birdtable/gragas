package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestAPlanOverAnUnapprovedPluginSeesNoLines: no plugin of a release is run
// before all of them are approved, so nothing was compared and no record may
// be written from it.
// Risk: an empty record is written, which no later init adds a line to.
func TestAPlanOverAnUnapprovedPluginSeesNoLines(t *testing.T) {
	t.Parallel()
	seen := &weakerSeen{}
	w := weakerLines{own: ownSettings{release: &pluginsYes{open: []model.PluginRef{{Name: "standin", Version: "1.0.0"}}}}, seen: seen}
	if got := w.section(t.Context()); got != nil || !seen.failed {
		t.Errorf("the section %+v, failed %v; want none and failed", got, seen.failed)
	}
}
