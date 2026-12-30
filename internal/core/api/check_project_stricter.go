package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// ownDifferences takes from found each finding that an entry differs from the
// rulebook's rule where the difference is the project's own stricter lines
// (stricter), and judges that entry held.
func ownDifferences(found []model.GateFinding, tool *audit.Result, stricter map[builtEntry]bool, as func(audit.Finding) model.GateFinding) []model.GateFinding {
	for _, f := range tool.Findings {
		if !stricter[builtEntry{f.Tool, f.Rule, f.File}] {
			continue
		}
		for i, j := range tool.Judged {
			if j.Rule != f.Rule || j.Tool != f.Tool || j.Key != f.Key || j.Why != whyDiffers {
				continue
			}
			tool.Judged[i].Why = ""
			said := as(f)
			found = slices.DeleteFunc(found, func(g model.GateFinding) bool {
				return g.Kind == said.Kind && g.File == said.File && g.Msg == said.Msg
			})
		}
	}
	return found
}

// listRecorded marks as only listed each finding of found that an entry is
// weaker where the project's recorded lines alone make it so (recorded).
func listRecorded(found []model.GateFinding, tool []audit.Finding, recorded map[builtEntry]bool, as func(audit.Finding) model.GateFinding) {
	for _, f := range tool {
		if !recorded[builtEntry{f.Tool, f.Rule, f.File}] {
			continue
		}
		said := as(f)
		for i, g := range found {
			if g.Kind == said.Kind && g.File == said.File && g.Msg == said.Msg {
				found[i].Advisory, found[i].Recorded = true, true
			}
		}
	}
}

// goneSaidOnce puts the rules nothing holds, with a placed file gone, on the
// finding that says the file is to be placed again, and takes their own finding
// away. With no such finding, theirs stays.
func goneSaidOnce(found []model.GateFinding, tool []audit.Finding, as func(audit.Finding) model.GateFinding) []model.GateFinding {
	for _, f := range tool {
		rules := f.Unheld()
		if rules == "" {
			continue
		}
		own := as(f)
		at := slices.IndexFunc(found, func(g model.GateFinding) bool {
			return g.Kind != own.Kind && g.File == own.File && g.Fix == placeAgain
		})
		if at < 0 {
			continue
		}
		found[at].Msg += ", so " + rules
		found = slices.DeleteFunc(found, func(g model.GateFinding) bool { return g.Kind == own.Kind && g.File == own.File && g.Msg == own.Msg })
	}
	return found
}
