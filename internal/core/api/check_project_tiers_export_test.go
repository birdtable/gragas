package coreapi

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
)

// TierFindings is the findings the check of a project says of the tier contract
// in repo.
func TierFindings(repo fs.FS, rd Readers, t TierTable, today string) []model.GateFinding {
	ask := ProjectAsk{Readers: rd, Tiers: t}
	judged := tierInput{repo: repo, ask: ask, words: rd.Words.read, sources: sourcesOf(rd.Rows), date: today}.judge()
	out, _ := judged.addTo(model.ProjectCheck{}, repo, ask, nil)
	return out.Findings
}

// TierEntries is the cmds entries the finding of key prints.
func TierEntries(t TierTable, key string) []string { return t.table.Entries(key, nil) }
