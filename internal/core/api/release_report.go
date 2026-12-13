package coreapi

// ReleaseReport is release's answer under --json: the plan, and whether
// the folder was written.
type ReleaseReport struct {
	Version     string         `json:"version"`
	Previous    string         `json:"previous,omitempty"`
	Level       string         `json:"level,omitempty"`
	Folder      string         `json:"folder"`
	Fingerprint string         `json:"fingerprint"`
	Inputs      []ReleaseInput `json:"inputs"`
	Files       []string       `json:"files"`
	Written     bool           `json:"written"`
}

// ReportOf is the plan as release answers it under --json, for the folder
// it names, not yet written.
func (p ReleasePlan) ReportOf(folder string) ReleaseReport {
	r := ReleaseReport{Version: p.Version, Previous: p.Previous, Level: p.Level, Folder: folder,
		Fingerprint: p.Fingerprint, Inputs: p.Inputs}
	for _, f := range p.Files {
		r.Files = append(r.Files, f.Path)
	}
	return r
}
