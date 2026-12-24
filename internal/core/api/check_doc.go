package coreapi

import "github.com/birdtable/gragas/internal/model"

// CheckSchema is the schema number of Check, the document check in a
// rulebook writes under --json.
const CheckSchema = 1

// Check is check's document under --json in a rulebook. Validate is
// validate's own document of the working folder; Gate the gate's findings,
// in the order of their kinds; NotAvailable each value this build cannot
// give, null with the ticket that adds it. Base is the merge base's full
// name, "" when the run ended before it was found. NoneKept is PresetReport's
// none_kept: the rulebook keeps no generated preset in its tree, so Presets
// counts no comparison.
type Check struct {
	Schema       int                 `json:"schema"`
	Contract     string              `json:"contract"`
	Command      string              `json:"command"`
	Word         string              `json:"word"`
	BaseRef      string              `json:"base_ref"`
	Base         string              `json:"base"`
	Releases     int                 `json:"releases"`
	Presets      int                 `json:"presets"`
	NoneKept     bool                `json:"none_kept,omitempty"`
	Validate     Validation          `json:"validate"`
	Gate         []model.GateFinding `json:"gate"`
	Proof        []model.GateFinding `json:"proof"`
	NotAvailable []model.Unavailable `json:"not_available"`
}

// CheckDoc is c as the document, listing at most limit of validate's
// findings. Every gate finding is listed: a gate finding is a commit's or a
// line's, and there are as many as the branch made.
func CheckDoc(c model.RulebookCheck, limit int) Check {
	v := ValidationDoc(c.Validation, limit, "")
	v.Command = "check"
	return Check{Schema: CheckSchema, Contract: model.ContractVersion, Command: "check", Word: string(c.Word()),
		BaseRef: c.BaseRef, Base: c.Base, Releases: c.Releases, Presets: c.Presets, NoneKept: c.NoPresetsKept, Validate: v,
		Gate: append([]model.GateFinding{}, c.Gate...), Proof: append([]model.GateFinding{}, c.Proof...), NotAvailable: append([]model.Unavailable{}, c.Unavailable...)}
}
