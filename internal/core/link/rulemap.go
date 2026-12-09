package link

import (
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

// Guess is the rule of arrived that the rule left most likely becomes when no
// rule map says (a preset diff, S28): the one whose bindings share the most
// tool, target and key pairs with left's, the first in arrived's order on a
// tie, and the mark MapMark gives the two. ok is false when no rule of
// arrived shares a binding with left. A guess is never a mapping: the caller
// marks it one.
func Guess(rankFor func(tool string) Rank, left model.Rule, arrived []model.Rule) (id model.RuleID, mark model.MapMark, ok bool) {
	held := nonOff(left.Bindings)
	best := 0
	for _, a := range arrived {
		bs := nonOff(a.Bindings)
		taken := make([]bool, len(bs))
		shared := 0
		for _, b := range held {
			if i := pairOf(b, bs, taken); i >= 0 {
				taken[i] = true
				shared++
			}
		}
		if shared > best {
			best, id = shared, a.ID
			mark, _ = MapMark(rankFor, left.Bindings, a.Bindings)
		}
	}
	return id, mark, best > 0
}
