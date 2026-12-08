package contract

import "github.com/birdtable/gragas/internal/model"

// proofText is the sentence SARIF shows beside the check of the proof kind k.
func proofText(k model.GateKind) string {
	switch k {
	case model.GateProofFailing:
		return "A binding's proof failed under a tool version"
	case model.GateProofNotRun:
		return "A binding's proof was not run under a version of the tested set, with why"
	case model.GateProofNoPair:
		return "A binding has no example pair to be proven on"
	case model.GateProofBelow:
		return "Checker code was proven below the proof level the governance requires"
	default:
		return ""
	}
}

// ProofChecks are the checks of the proof findings, one for each kind of
// model.ProofKinds, in that order, for a Tool that lists them.
func ProofChecks() []Check {
	kinds := model.ProofKinds()
	out := make([]Check, 0, len(kinds))
	for _, k := range kinds {
		out = append(out, Check{ID: model.ProofCheck(k), Text: proofText(k)})
	}
	return out
}

// ProofResults are the proof findings found (proof.Classify) as SARIF
// results: each under the check of its kind, at its rule's file and line,
// with its message and fix. A finding of a kind that is not a proof kind
// names no check, and EncodeFindings refuses it.
func ProofResults(found []model.GateFinding) []Result {
	return kindResults(found, model.ProofCheck)
}

// kindResults is found as SARIF results, each under the check checkOf names
// for its kind, at its file and line, with its message and fix.
func kindResults(found []model.GateFinding, checkOf func(model.GateKind) string) []Result {
	out := make([]Result, 0, len(found))
	for _, f := range found {
		out = append(out, Result{Check: checkOf(f.Kind), File: f.File, Line: f.Line, Msg: f.Msg, Fix: f.Fix})
	}
	return out
}
