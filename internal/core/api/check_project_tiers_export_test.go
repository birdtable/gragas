package coreapi

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TierFindings is the findings the check of a project says of the tier contract
// in repo.
func TierFindings(repo fs.FS, rd Readers, t TierTable, today string) []model.GateFinding {
	ask := ProjectAsk{Readers: rd, Tiers: t}
	judged := tierInput{repo: repo, ask: ask, words: rd.Words.read, sources: sourcesOf(rd.Rows), date: today}.judge()
	out, _ := judged.addTo(model.ProjectCheck{}, repo, ask, nil, []string{"gates"})
	return out.Findings
}

// TierEntries is the cmds entries the finding of key prints.
func TierEntries(t TierTable, key string) []string {
	_, lines := t.table.Paste(key, nil)
	return lines
}

// PresetLines is presetLines with the shipped words.
func PresetLines(out model.ProjectCheck, t TierTable, manifests map[string]plugin.Tool) model.ProjectCheck {
	return presetLines(out, t, manifests, runWords{}, func(s string) string { return s })
}

// TierSystems is the systems the table knows.
func TierSystems(t TierTable) []string { return t.table.Known }
