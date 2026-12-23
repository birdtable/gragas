package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// statFS is an fs.FS that can be stat'ed, by the FS's own Stat or an open.
type statFS struct{ fs.FS }

func (s statFS) Stat(name string) (fs.FileInfo, error) {
	info, err := fs.Stat(s.FS, name)
	if err != nil {
		return nil, fmt.Errorf("stat %s: %w", name, err)
	}
	return info, nil
}

// exemptionFindings holds the exemptions file to the book's active rules and
// to today. No file is none; a file that cannot be read is a finding. mask goes
// over each word a finding quotes, before the word is escaped.
func exemptionFindings(repo fs.FS, b model.Book, today string, mask func(string) string) []model.GateFinding {
	data, err := fs.ReadFile(repo, project.ExemptionsFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return []model.GateFinding{gateFinding(model.GateExemption, project.ExemptionsFile, project.ExemptionsFile, 0, mask(project.ExemptionsFile+": cannot be read: "+err.Error()), "")}
	}
	active := map[string]bool{}
	for _, r := range b.Rules {
		if r.Status == model.Active {
			active[string(r.ID)] = true
		}
	}
	var out []model.GateFinding
	for _, f := range project.CheckExemptions(data, active, today, statFS{repo}).Findings {
		f.Mask(mask)
		out = append(out, gateFinding(model.GateExemption, f.String(), f.Path, f.Line, f.Msg, ""))
	}
	return out
}
