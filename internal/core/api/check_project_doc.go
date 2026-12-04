package coreapi

import "github.com/birdtable/gragas/internal/model"

// ProjectDoc is the document of check --json below a pin: one document on
// stdout, as the rulebook's check is, with the findings as model.GateFinding
// (a kind, and entity, msg and fix), the sentences of what an exemption
// excuses, and the rows that say something was not checked. Each is a list,
// never null.
type ProjectDoc struct {
	Schema     int                 `json:"schema"`
	Contract   string              `json:"contract"`
	Command    string              `json:"command"`
	Word       string              `json:"word"`
	Findings   []model.GateFinding `json:"findings"`
	Exempt     []string            `json:"exempt"`
	NotChecked []model.NotChecked  `json:"not_checked"`
}

// ProjectDocOf is p as the document of a run that ended on word.
func ProjectDocOf(p model.ProjectCheck, word model.Word) ProjectDoc {
	return ProjectDoc{Schema: CheckSchema, Contract: model.ContractVersion, Command: "check", Word: string(word),
		Findings: append([]model.GateFinding{}, p.Findings...), Exempt: append([]string{}, p.Exempt...),
		NotChecked: append([]model.NotChecked{}, p.NotChecked...)}
}
