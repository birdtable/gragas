// This file is a release's health (docs/spec.md S29, S11): seven numbers the
// engine computes from a rulebook and its proof and publishes at every
// release, so no one edits them. It is pure over its inputs: it reads no file,
// calls no port and reads no clock, so the release date and every date it
// judges come in as values (S57), and the same inputs give the same numbers.
// What other contexts derive (the coverage, each rule's standing) comes in as
// values too, since no context imports another (arch.ports.8). Signals are
// never an input (S29): health names no project, even indirectly.

package release

import (
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// The seven numbers of S29, in its order. The model holds the one list of them
// and of the reasons each may be absent for, which the contract checks by.
const (
	HealthRulesHeld        = model.HealthRulesHeld
	HealthEntriesExplained = model.HealthEntriesExplained
	HealthProofPassRate    = model.HealthProofPassRate
	HealthCompleteness     = model.HealthCompleteness
	HealthReviewCurrency   = model.HealthReviewCurrency
	HealthAttentionSize    = model.HealthAttentionSize
	HealthDaysToActive     = model.HealthDaysToActive
)

// HealthNames are the seven numbers, in S29's order.
func HealthNames() []string { return model.HealthNames() }

// NoRules is the reason every number of a rulebook with no rule carries: it is
// shown as "no rules", never as zero.
const NoRules = model.HealthNoRules

// HealthTruth is what other contexts derived from the rulebook and its proof,
// handed in as values.
type HealthTruth struct {
	// Coverage is the two directions of the rulebook: the rules a binding holds
	// and the entries a rule explains.
	Coverage model.Coverage
	// Held is each rule's derived standing and marks, which say a binding is
	// blocked or unproven. Attention is derived from it and the book, not from
	// the attention listing, whose kinds are not the contract's seven.
	Held []model.Held
	// ProofComplete is a grid that holds every cell prove wrote: none was
	// left out as older than what it was proven on. Without it the pass
	// rate has no value, or it would be the share of what is left.
	ProofComplete bool
}

// HealthNumber is one of the seven numbers. A number that cannot be
// established has no Value and says why in Reason (cli.output.9); one that
// can has no Reason.
type HealthNumber struct {
	// Name is one of HealthNames. Display only.
	Name string
	// Value is the number, or nil. A ratio is the exact decimal of Num over Den
	// to four places, rounded half to even; no number is shown finer than its
	// source resolves (cli.output.10): a count and a median of whole days are
	// integers. Display only.
	Value *float64
	// Num and Den are the counts a ratio divides; both are 0 for a number that
	// is not a ratio. Display only.
	Num, Den int
	// Reason is why Value is nil. Display only.
	Reason string
}

// HealthSet is one set of the seven numbers, labelled. An overlay publishes
// two, its own and the resolved chain (S54); a rulebook publishes one.
type HealthSet struct {
	// Label names the set: "release" for the one a rulebook publishes.
	Label string
	// Resolved says the set is the resolved chain an overlay presents.
	Resolved bool
	// NoRules says the rulebook has no rule, so every number says "no rules".
	NoRules bool
	// Numbers are the seven, in S29's order.
	Numbers []HealthNumber
}

// Published are the set's numbers as a bundle holds them.
func (s HealthSet) Published() []model.BundleNumber {
	out := make([]model.BundleNumber, 0, len(s.Numbers))
	for _, n := range s.Numbers {
		out = append(out, model.BundleNumber{Name: n.Name, Value: n.Value, Reason: n.Reason})
	}
	return out
}

// Health is a release's health: the sets it publishes, one for a rulebook.
type Health struct {
	Sets []HealthSet
}

// The labels of the two sets: the one every rulebook publishes, and the one an
// overlay publishes of its resolved chain.
const (
	HealthLabel         = "release"
	HealthLabelResolved = "resolved"
)

// ratioPlaces is how many places a ratio is written to.
const ratioPlaces = 4

// HealthOf computes the seven numbers of the release dated date (YYYY-MM-DD, an
// authored input) from truth, the proof grid, the book and its history.
//
// Live rules are those with status active or trial: a proposed rule is not yet
// a rule of the release and a retired one no longer is.
func HealthOf(truth HealthTruth, grid model.ProofGrid, book model.Book, history []model.HistoryEntry, date string) Health {
	set := HealthSet{Label: HealthLabel}
	if len(book.Rules) == 0 {
		return Health{Sets: []HealthSet{set.withNoRules()}}
	}
	live, active := inForce(book.Rules)
	set.Numbers = []HealthNumber{
		rulesHeld(truth.Coverage, live),
		entriesExplained(truth.Coverage),
		proofPassRate(grid, truth.ProofComplete),
		completeness(active, history),
		reviewCurrency(live, date),
		attentionSize(book.Rules, truth.Held, history, date),
		daysToActive(history),
	}
	return Health{Sets: []HealthSet{set}}
}

// ResolvedHealthOf computes the second set of an overlay's release (S54), over
// the effective book: the overlay's rules and those it takes from its parent,
// with the coverage and the grid of both. A release holds its rules and its
// proof and no history, so a number that needs the history has no value here
// and says so. It is never the overlay's part of the history, which would count
// every rule of the parent as one without a decision.
func ResolvedHealthOf(truth HealthTruth, grid model.ProofGrid, effective model.Book, date string) HealthSet {
	set := HealthSet{Label: HealthLabelResolved, Resolved: true}
	if len(effective.Rules) == 0 {
		return set.withNoRules()
	}
	live, _ := inForce(effective.Rules)
	unread := func(name string) HealthNumber { return HealthNumber{Name: name, Reason: model.HealthNoHistory} }
	set.Numbers = []HealthNumber{
		rulesHeld(truth.Coverage, live),
		entriesExplained(truth.Coverage),
		proofPassRate(grid, truth.ProofComplete),
		unread(HealthCompleteness),
		reviewCurrency(live, date),
		unread(HealthAttentionSize),
		unread(HealthDaysToActive),
	}
	return set
}

// withNoRules is the set of a book with no rule: every number says so.
func (s HealthSet) withNoRules() HealthSet {
	s.NoRules = true
	for _, n := range HealthNames() {
		s.Numbers = append(s.Numbers, HealthNumber{Name: n, Reason: NoRules})
	}
	return s
}

// inForce are the live rules, active or trial, and the active ones of them.
func inForce(rules []model.Rule) (live, active []model.Rule) {
	for _, r := range rules {
		switch r.Status {
		case model.Active:
			active = append(active, r)
			live = append(live, r)
		case model.Trial:
			live = append(live, r)
		case model.Proposed, model.Retired:
		}
	}
	return live, active
}

// ratio is a number that divides num by den: nil with the reason when den is 0.
func ratio(name string, num, den int, empty string) HealthNumber {
	n := HealthNumber{Name: name, Num: num, Den: den}
	if den == 0 {
		n.Reason = empty
		return n
	}
	v := roundedRatio(num, den)
	n.Value = &v
	return n
}

// roundedRatio is num/den, exact to ratioPlaces places and rounded half to
// even, by integer arithmetic so no float rounding decides it.
func roundedRatio(num, den int) float64 {
	scale := 1
	for range ratioPlaces {
		scale *= 10
	}
	q, r := num*scale/den, num*scale%den
	if twice := 2 * r; twice > den || (twice == den && q%2 == 1) {
		q++
	}
	// Both operands are exact in a float64 and IEEE division rounds once, so
	// this is the double nearest the decimal.
	return float64(q) / float64(scale)
}

// count is a whole number that is a count, not a ratio.
func count(name string, n int) HealthNumber {
	v := float64(n)
	return HealthNumber{Name: name, Value: &v}
}

// rulesHeld: live rules with at least one binding, over live rules. A rule is
// held when the coverage names a binding of it, whether or not that binding's
// proof has run: CoverRule.Held says a proof passed, which the proof pass
// rate reports, not this number.
func rulesHeld(c model.Coverage, live []model.Rule) HealthNumber {
	return ratio(HealthRulesHeld, len(c.BoundRules(live)), len(live), model.HealthNoLiveRule)
}

// entriesExplained: entries that map to a rule, over the entries.
func entriesExplained(c model.Coverage) HealthNumber {
	n := 0
	for _, e := range c.Entries {
		if len(e.Rules) > 0 {
			n++
		}
	}
	return ratio(HealthEntriesExplained, n, len(c.Entries)+len(c.Unmapped), model.HealthNoEntries)
}

// proofPassRate: proof results pass over those that ran, pass and fail. A cell
// not run or reviewed did not run, and a review is a person's, not a tool's.
// A grid with a cell left out has no value.
func proofPassRate(g model.ProofGrid, complete bool) HealthNumber {
	if !complete {
		return HealthNumber{Name: HealthProofPassRate, Reason: model.HealthStaleProof}
	}
	pass, ran := 0, 0
	for _, c := range g.Cells {
		switch c.Result {
		case model.TruthPass:
			pass++
			ran++
		case model.TruthFail:
			ran++
		case model.TruthNotRun, model.TruthReviewed:
		}
	}
	return ratio(HealthProofPassRate, pass, ran, model.HealthNoProof)
}

// completeness: active rules with a source, an example pair and a decision (a
// history entry that names one), over active rules.
func completeness(active []model.Rule, history []model.HistoryEntry) HealthNumber {
	decided := decisions(history)
	n := 0
	for _, r := range active {
		if len(r.Sources) > 0 && len(r.Pairs) > 0 && decided[r.ID] {
			n++
		}
	}
	return ratio(HealthCompleteness, n, len(active), model.HealthNoActiveRule)
}

// reviewCurrency: live rules whose review-by is on or after the release date,
// over live rules that have one.
func reviewCurrency(live []model.Rule, date string) HealthNumber {
	current, dated := 0, 0
	for _, r := range live {
		if r.ReviewBy == "" {
			continue
		}
		dated++
		if r.ReviewBy >= date {
			current++
		}
	}
	return ratio(HealthReviewCurrency, current, dated, model.HealthNoReviewBy)
}

// decisions is the rules a history entry names a decision for.
func decisions(history []model.HistoryEntry) map[model.RuleID]bool {
	decided := map[model.RuleID]bool{}
	for _, h := range history {
		if h.Decision != "" {
			decided[model.RuleID(strings.TrimPrefix(h.Entity, "rule:"))] = true
		}
	}
	return decided
}

// attentionSize: the rules with at least one item of the contract's kinds,
// once however many apply to one: an unproven binding; a missing source,
// example pair or decision; an overdue review-by; planned past its zero-by; a
// blocked binding. The high-override-rate kind is left out (it needs two
// report batches and S29 keeps signals out of health), and the two kinds that
// need data a release does not carry apply to no rule. A missing source, pair
// or decision is asked of a live rule only; the other kinds are asked of every
// rule, so a proposed or retired rule counts when one of them applies.
func attentionSize(rules []model.Rule, held []model.Held, history []model.HistoryEntry, date string) HealthNumber {
	standing := map[model.RuleID]model.Held{}
	for _, h := range held {
		standing[h.Rule] = h
	}
	decided := decisions(history)
	n := 0
	for _, r := range rules {
		h := standing[r.ID]
		live := r.Status == model.Active || r.Status == model.Trial
		if h.Has(model.MarkUnproven) || h.Has(model.MarkBlocked) ||
			live && (len(r.Sources) == 0 || len(r.Pairs) == 0 || !decided[r.ID]) ||
			r.ReviewBy != "" && r.ReviewBy < date ||
			r.ZeroBy != "" && r.ZeroBy < date && h.Standing == model.StandingPlanned {
			n++
		}
	}
	return count(HealthAttentionSize, n)
}

// daysToActive: whole days from a rule's proposed to its active in the
// history, from the dates the entries carry and never from a clock (S57); the
// median, with an even count the lower middle. Entries are read in the order of
// their numbers.
func daysToActive(history []model.HistoryEntry) HealthNumber {
	entries := slices.Clone(history)
	slices.SortStableFunc(entries, func(a, b model.HistoryEntry) int { return a.Number - b.Number })
	proposed := map[string]time.Time{}
	var days []int
	for _, h := range entries {
		day, ok := dayOf(h.When)
		if !ok {
			continue
		}
		switch at, started := proposed[h.Entity]; {
		case h.After.Status == model.Proposed && !started:
			proposed[h.Entity] = day
		case h.After.Status == model.Active && started:
			days = append(days, int(day.Sub(at).Hours()/24))
			delete(proposed, h.Entity)
		}
	}
	if len(days) == 0 {
		return HealthNumber{Name: HealthDaysToActive, Reason: model.HealthNoActivation}
	}
	slices.Sort(days)
	return count(HealthDaysToActive, days[(len(days)-1)/2])
}

// dayOf is the UTC day of a history entry's When, whose first ten characters
// are YYYY-MM-DD.
func dayOf(when string) (time.Time, bool) {
	if len(when) < len(time.DateOnly) {
		return time.Time{}, false
	}
	t, err := time.Parse(time.DateOnly, when[:len(time.DateOnly)])
	return t, err == nil
}
