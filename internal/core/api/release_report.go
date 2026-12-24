package coreapi

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ReleaseShown is a release's plan, and the folder it is written to, as the
// run's names list lets them be said. It is for a screen and a document alone:
// the folder and the records are written from the plan itself.
type ReleaseShown struct {
	Plan   ReleasePlan
	Folder string
	say    func(string) string
}

// MaskRelease is plan and folder as the names list lets them be said, a path
// part by part and the folder's words apart too, for one that is named and not
// shown. Of the plan it says the versions, the owner's inputs, the paths of the
// files, what is told and what it is refused over, and leaves every other line
// as it is. A list that cannot be read is an error that is not ready, and there
// is nothing to show.
func MaskRelease(owned port.Owned, namesFile string, plan ReleasePlan, folder string) (ReleaseShown, error) {
	say, err := planWords(owned, namesFile)
	if err != nil {
		return ReleaseShown{}, err
	}
	out := ReleaseShown{Plan: plan, Folder: saidSentence(saidFolder(folder, say), say), say: say}
	p := &out.Plan
	p.Version, p.Previous, p.Identity = say(plan.Version), say(plan.Previous), saidBy("/", plan.Identity, say)
	p.Told = eachSaid(plan.said, say)
	p.Refused = slices.Clone(plan.Refused)
	for i, r := range p.Refused {
		p.Refused[i].Subject, p.Refused[i].Why = saidSentence(r.Subject, say), saidSentence(r.Why, say)
	}
	p.Inputs = slices.Clone(plan.Inputs)
	for i, in := range p.Inputs {
		p.Inputs[i].At, p.Inputs[i].From = saidBy("/", in.At, say), saidFolder(in.From, say)
	}
	p.Files = make([]model.File, len(plan.Files))
	for i, f := range plan.Files {
		p.Files[i].Path = saidBy("/", f.Path, say)
	}
	return out, nil
}

// Path is the path of a file as the names list lets it be said.
func (r ReleaseShown) Path(name string) string { return saidBy("/", name, r.say) }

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
	Names       string         `json:"names,omitempty"`
	Written     bool           `json:"written"`
}

// ReportOf is the plan as release answers it under --json, for the folder
// it names, not yet written.
func (p ReleasePlan) ReportOf(folder string) ReleaseReport {
	r := ReleaseReport{Version: p.Version, Previous: p.Previous, Level: p.Level, Folder: folder,
		Fingerprint: p.Fingerprint, Inputs: p.Inputs, Names: p.Names}
	for _, f := range p.Files {
		r.Files = append(r.Files, f.Path)
	}
	return r
}

// MaskTag is what release tag answers of plan, as the names list lets it be
// said and with each login hidden: Tag, the folder in Named, Fingerprint and
// Names, the other fields empty. A list that cannot be read is an error that
// is not ready, and there is nothing to show.
func MaskTag(owned port.Owned, namesFile string, plan TagPlan) (TagPlan, error) {
	say, err := planWords(owned, namesFile)
	if err != nil {
		return TagPlan{}, err
	}
	return TagPlan{Tag: say(plan.Tag), Named: saidSentence(saidFolder(SaidPath(plan.Named), say), say),
		Fingerprint: say(plan.Fingerprint), Names: plan.Names}, nil
}
