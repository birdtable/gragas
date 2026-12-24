package coreapi

import (
	"fmt"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// validateCheckText is the sentence SARIF shows beside model.ValidateCheck.
const validateCheckText = "The validate check: the rulebook's files are written as the format needs (not a rulebook rule)"

// ValidationSARIF is v as one SARIF document of the contract (cli.output.2):
// every finding, then every notice at level note, each with the file and line
// the loader read it at. The listing's limit is the screen's, so SARIF holds
// all of them. tag is the engine's release tag (v1.2.3): SARIF names its
// version without the v, and none for a build past a tag or with no tag.
func ValidationSARIF(v model.Validation, tag string) ([]byte, error) {
	tool := contract.Tool{Name: "gragas", Version: sarifVersion(tag), Checks: []contract.Check{{ID: model.ValidateCheck, Text: validateCheckText}}}
	data, err := contract.EncodeFindings(tool, validationResults(v))
	if err != nil {
		return nil, fmt.Errorf("encode the SARIF findings: %w", err)
	}
	return data, nil
}

// gateCheckText is the sentence SARIF shows beside GateCheck.
const gateCheckText = "The rulebook's gate: its history, pins, governance and trials held to the merge base (not a rulebook rule)"

// GateCheck is the id every finding of the rulebook's gate carries in SARIF,
// whatever its kind: the kind is in the message's words.
const GateCheck = model.EnginePart + ".gate.1"

// CheckSARIF is check in a rulebook as one SARIF document of the contract
// (cli.output.2): validate's findings and notices under the validate check,
// the gate's under GateCheck, and the proof grid's under the check of each
// proof kind (contract.ProofResults), each at the file and line it is about.
// Every one is written, whatever the listing's limit.
func CheckSARIF(c model.RulebookCheck, tag string) ([]byte, error) {
	checks := append([]contract.Check{{ID: model.ValidateCheck, Text: validateCheckText}, {ID: GateCheck, Text: gateCheckText}}, contract.ProofChecks()...)
	tool := contract.Tool{Name: "gragas", Version: sarifVersion(tag), Checks: checks}
	results := validationResults(c.Validation)
	for _, g := range c.Gate {
		results = append(results, contract.Result{Check: GateCheck, File: g.File, Line: g.Line, Msg: string(g.Kind) + ": " + g.Msg, Fix: g.Fix})
	}
	data, err := contract.EncodeFindings(tool, append(results, contract.ProofResults(c.Proof)...))
	if err != nil {
		return nil, fmt.Errorf("encode the SARIF findings: %w", err)
	}
	return data, nil
}

// ProjectSARIF is check below a pin as one SARIF document of the contract
// (cli.output.2): each finding under the check of its kind
// (contract.ProjectChecks), at the file and line it is about. Every one is
// written, whether it fails the check or is only printed. tag is as for ValidationSARIF.
func ProjectSARIF(p model.ProjectCheck, tag string) ([]byte, error) {
	tool := contract.Tool{Name: "gragas", Version: sarifVersion(tag), Checks: contract.ProjectChecks()}
	data, err := contract.EncodeFindings(tool, contract.ProjectResults(MaskedProject(p).Findings))
	if err != nil {
		return nil, fmt.Errorf("encode the SARIF findings: %w", err)
	}
	return data, nil
}

// validationResults is every finding of v, then every notice at level note.
func validationResults(v model.Validation) []contract.Result {
	results := make([]contract.Result, 0, len(v.Findings)+len(v.Notices))
	for _, f := range v.Findings {
		results = append(results, contract.Result{Check: model.ValidateCheck, File: f.File, Line: f.Line, Msg: f.Msg, Fix: f.Fix})
	}
	for _, n := range v.Notices {
		results = append(results, contract.Result{Check: model.ValidateCheck, File: n.File, Line: n.Line, Msg: n.Msg, Notice: true})
	}
	return results
}

// sarifVersion is the engine's release tag (v1.2.3) as SARIF names it,
// without the v; a build past a tag or with no tag is passed as is, and the
// encoder writes no version that is not one.
func sarifVersion(tag string) string {
	if len(tag) > 1 && tag[0] == 'v' {
		return tag[1:]
	}
	return tag
}

// LinkSARIF is the link's findings among found as one SARIF document of the
// contract (cli.output.2): each link kind listed once as a check, by
// model.LinkCheck with the kind as its text, and a result for each finding
// under its kind's check, with its file, message and fix. A finding of a kind
// that is not the link's is left out. tag is as for ValidationSARIF.
func LinkSARIF(found []model.GateFinding, tag string) ([]byte, error) {
	version := tag
	if len(tag) > 1 && tag[0] == 'v' {
		version = tag[1:]
	}
	tool := contract.Tool{Name: "gragas", Version: version}
	for _, k := range model.LinkKinds() {
		tool.Checks = append(tool.Checks, contract.Check{ID: model.LinkCheck(k), Text: "The link check: " + string(k)})
	}
	results := []contract.Result{}
	for _, f := range found {
		if id := model.LinkCheck(f.Kind); id != "" {
			results = append(results, contract.Result{Check: id, File: f.File, Line: f.Line, Msg: f.Msg, Fix: f.Fix})
		}
	}
	data, err := contract.EncodeFindings(tool, results)
	if err != nil {
		return nil, fmt.Errorf("encode the SARIF findings: %w", err)
	}
	return data, nil
}
