package project

import "github.com/birdtable/gragas/internal/model"

// Hold is how far a project holds one rule.
type Hold string

// The words. Each rule that applies gets exactly one.
const (
	// HoldHeld is a rule a tool's binding holds, with nothing missed.
	HoldHeld Hold = "held"
	// HoldHalf is a rule tools' bindings hold only in part.
	HoldHalf Hold = "half"
	// HoldReader is a rule with no tool's binding, which a reader judges.
	HoldReader Hold = "reader"
	// HoldOpen is a rule that nothing holds here.
	HoldOpen Hold = "open"
)

// The reasons HoldOf gives of its own for a rule that is open.
const (
	OpenUnbound = "the rulebook has no check for it"
	OpenWarns   = "its checks only warn"
)

// HoldOf is the rule's word, by the best of its bindings that holds here.
// notHeld says why a tool's binding does not hold in the project, "" where it
// does in every unit the rule applies in. why is set for an open rule only.
func HoldOf(r model.Rule, notHeld func(model.Binding) string) (word Hold, why string) {
	half, reader := false, false
	for _, b := range r.Bindings {
		if b.Rung >= model.MaxRung {
			reader = true
			continue
		}
		if b.Severity == model.SeverityOff {
			continue
		}
		reason := notHeld(b)
		if reason == "" && r.Status == model.Active && r.Strength == model.Must && b.Severity != "" && b.Severity != model.SeverityError {
			reason = OpenWarns
		}
		switch {
		case reason != "":
			if why == "" {
				why = reason
			}
		case b.Misses == "":
			return HoldHeld, ""
		default:
			half = true
		}
	}
	switch {
	case half:
		return HoldHalf, ""
	case why != "":
		return HoldOpen, why
	case reader:
		return HoldReader, ""
	}
	return HoldOpen, OpenUnbound
}

// NoTool is why no tool can judge r, "" where its bindings don't say.
func NoTool(r model.Rule) string {
	for _, b := range r.Bindings {
		if b.NoTool != "" {
			return b.NoTool
		}
	}
	return ""
}

// HoldSum is how many of the rules that apply to a project got each word.
type HoldSum struct {
	Held, Half, Reader int
	// NoTool are those of Reader no tool can judge.
	NoTool int
	// Open are the rules that are open, in the book's order.
	Open []OpenRule
}

// OpenRule is a rule nothing holds in the project, with why.
type OpenRule struct {
	Rule model.RuleID
	Why  string
}

// SumHolds counts each active and trial rule of rules that applies, once.
// notHeld is HoldOf's, for that rule.
func SumHolds(rules []model.Rule, applies func(model.Rule) bool, notHeld func(model.RuleID, model.Binding) string) HoldSum {
	out := HoldSum{Open: []OpenRule{}}
	for _, r := range rules {
		if r.Status != model.Active && r.Status != model.Trial || !applies(r) {
			continue
		}
		switch word, why := HoldOf(r, func(b model.Binding) string { return notHeld(r.ID, b) }); word {
		case HoldHeld:
			out.Held++
		case HoldHalf:
			out.Half++
		case HoldReader:
			out.Reader++
			if NoTool(r) != "" {
				out.NoTool++
			}
		case HoldOpen:
			out.Open = append(out.Open, OpenRule{r.ID, why})
		}
	}
	return out
}
