package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
)

// ProjectDoc is the document of check --json below a pin: one document on
// stdout, as the rulebook's check is, with the findings as model.GateFinding
// (a kind, and entity, msg and fix), the sentences of what an exemption
// excuses, and the rows that say something was not checked. Each is a list,
// never null. What the project's own settings add to the placed files is there
// when there is any.
type ProjectDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	// PrivateRulebooks is absent where no followed rulebook is private.
	PrivateRulebooks []model.PrivateRulebook `json:"private_rulebooks,omitempty"`
	Findings         []DocFinding            `json:"findings"`
	Exempt           []string                `json:"exempt"`
	NotChecked       []model.NotChecked      `json:"not_checked"`
	// NotInstalled is absent where the release is installed, or need not be.
	NotInstalled *model.NotInstalled `json:"nothing_installed,omitempty"`
	// NotJudged is the last line's own number (model.ProjectCheck.NotJudged).
	NotJudged int `json:"not_judged"`
	// MustNotInCI is model.ProjectCheck.MustNotInCI, absent for none.
	MustNotInCI int              `json:"must_rules_not_known_in_ci,omitzero"`
	Own         []model.OwnEntry `json:"own,omitempty"`
	// Suppressed is absent where not counted (model.ProjectCheck.Suppressed).
	Suppressed []model.SuppressedRule `json:"suppressed,omitzero"`
	// ProjectChecks is absent for a project with no checks file.
	ProjectChecks []model.HeldRow `json:"project_checks,omitzero"`
	// FileSets is absent for a project whose check judged no file set.
	FileSets []model.FileSetRow `json:"file_sets,omitempty"`
	// Given is absent for a project whose check held no exception by an owner.
	Given []string `json:"given,omitempty"`
	// RunShown is ProjectCheck.RunShown.
	RunShown []string `json:"run_shown,omitempty"`
	// Recorded is absent for a project whose book has no rule that a recorded run shows.
	Recorded []model.RecordedRow `json:"recorded,omitempty"`
	// RecordedNotChecked is how many rules no recorded run could show, absent for none.
	RecordedNotChecked int `json:"recorded_not_checked,omitzero"`
}

// DocFinding is a finding as the document holds it, with whether it is one that
// ends the check on findings or one it only lists (S40).
type DocFinding struct {
	model.GateFinding
	Fails bool `json:"fails"`
}

// ProjectDocOf is p as the document of a run that ended on word.
func ProjectDocOf(p model.ProjectCheck, word model.Word) ProjectDoc {
	p = MaskedProject(p)
	found := make([]DocFinding, len(p.Findings))
	for i, f := range p.Findings {
		found[i] = DocFinding{GateFinding: f, Fails: f.Fails()}
	}
	return ProjectDoc{Schema: CheckSchema, Contract: model.ContractVersion, Command: "check", Word: string(word),
		PrivateRulebooks: slices.Clone(p.PrivateRulebooks),
		Findings:         found, NotInstalled: p.NotInstalled, NotJudged: p.NotJudged(), MustNotInCI: p.MustNotInCI, Exempt: append([]string{}, p.Exempt...),
		NotChecked: append([]model.NotChecked{}, p.NotChecked...), Own: slices.Clone(p.Own),
		Suppressed:    slices.Clone(p.Suppressed),
		ProjectChecks: slices.Clone(p.ProjectChecks), FileSets: slices.Clone(p.FileSets), Given: slices.Clone(p.Given), RunShown: slices.Clone(p.RunShown),
		Recorded: slices.Clone(p.Recorded), RecordedNotChecked: len(model.RecordedUnchecked(p.Recorded))}
}
