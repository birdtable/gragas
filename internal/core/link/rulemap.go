package link

import (
	"slices"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// MapMark is the mark of one row of a rule map (S28): what the bindings of the
// rule arrived at ask against the bindings of the rule left, in the words of
// the plugin of each tool, which rankFor answers (nil for a tool none serves).
// ok is false where the two cannot be compared, and the caller takes the mark
// the author declared.
//
// A binding at severity off holds nothing, as the coverage view reads it (Derive): it is
// neither asked of the rule left nor of the arrival, so it is skipped on both sides, and a
// rule whose only bindings are off has none.
//
// Bindings pair by tool, target and key, in the order each rule holds them. A
// binding of the rule left that the arrival lacks asks less; one the arrival
// adds asks more. A paired binding is ranked by its value, as the plugin ranks
// it, and by its severity in the engine's order; a change of options, rung or
// run point cannot be compared. The steps combine as the observation's do:
// one weaker step makes the arrival weaker, whatever else is unknown; else
// one step that cannot be compared leaves the mark unknown; else one tighter
// step makes it tighter; else it is the same. Two rules with no binding
// between them cannot be compared.
func MapMark(rankFor func(tool string) Rank, left, arrived []model.Binding) (mark model.MapMark, ok bool) {
	left, arrived = nonOff(left), nonOff(arrived)
	if len(left) == 0 && len(arrived) == 0 {
		return "", false
	}
	var asksLess, unknown, asksMore bool
	step := func(n int) {
		switch n {
		case looser:
			asksLess = true
		case tighter:
			asksMore = true
		}
	}
	taken := make([]bool, len(arrived))
	for _, l := range left {
		i := pairOf(l, arrived, taken)
		if i < 0 {
			asksLess = true
			continue
		}
		taken[i] = true
		a := arrived[i]
		if a.Rung != l.Rung || a.RunPoint != l.RunPoint || stable(a.Options) != stable(l.Options) {
			unknown = true
			continue
		}
		var r Rank
		if rankFor != nil {
			r = rankFor(l.Tool)
		}
		switch rankOf(r, l.Key, l.Value, a.Value) {
		case plugin.WordWeaker:
			asksLess = true
		case plugin.WordTighter:
			asksMore = true
		case plugin.WordSame:
		default:
			unknown = true
		}
		step(sign(severityRank(a.Severity) - severityRank(l.Severity)))
	}
	for _, t := range taken {
		if !t {
			asksMore = true
		}
	}
	switch {
	case asksLess:
		return model.MapWeaker, true
	case unknown:
		return "", false
	case asksMore:
		return model.MapTighter, true
	}
	return model.MapSame, true
}

// pairOf is the index of the first binding of arrived not yet taken that has
// b's tool, target and key, or -1.
func pairOf(b model.Binding, arrived []model.Binding, taken []bool) int {
	for i, a := range arrived {
		if !taken[i] && a.Tool == b.Tool && a.Target == b.Target && a.Key == b.Key {
			return i
		}
	}
	return -1
}

// nonOff is the bindings that hold something: those not at severity off.
func nonOff(bs []model.Binding) []model.Binding {
	var out []model.Binding
	for _, b := range bs {
		if b.Severity != model.SeverityOff {
			out = append(out, b)
		}
	}
	return out
}

// Hints are the rules of arrived, in their order, that use a linter setting of
// left: a binding of the same tool, target and key, neither of them off. It is
// no mapping: the caller says it as a hint and moves nothing by it (S28).
func Hints(left model.Rule, arrived []model.Rule) []model.RuleID {
	held := nonOff(left.Bindings)
	var out []model.RuleID
	for _, a := range arrived {
		bs := nonOff(a.Bindings)
		if a.Status == model.Retired {
			continue
		}
		taken := make([]bool, len(bs))
		if slices.ContainsFunc(held, func(b model.Binding) bool { return pairOf(b, bs, taken) >= 0 }) {
			out = append(out, a.ID)
		}
	}
	return out
}
