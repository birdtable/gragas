package release

import (
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/model"
)

// HealthInputs are everything health is computed from, and nothing else: the
// book, the truth of its proof grid, its coverage and its attention listing,
// at one release. No clock is read (S57): the release date and the history's
// dates are authored inputs. No signal is among them (S29).
type HealthInputs struct {
	// Date is the release date, YYYY-MM-DD. Decides: the review-by dates are
	// judged against it, and a history entry after it is not read.
	Date string
	// Book is the rulebook: its rules and its history. Decides.
	Book model.Book
	// Grid is the truth of each binding, as proof.Truths derives it. Decides:
	// the pass rate.
	Grid model.Grid
	// Coverage is the book's coverage both ways, as link.Coverage counts it.
	// Decides: rules held and entries explained.
	Coverage model.Coverage
	// Attention is the attention listing at Date, as lifecycle.Attend lists
	// it. Decides: the attention size.
	Attention model.AttentionListing
}

// HealthNumber is one health number. Value is nil when the number could not
// be established, and Unknown then says why (cli.output.9): never a guess or
// a zero.
type HealthNumber struct {
	// Name is the number's slug. Display only.
	Name model.HealthName
	// Value is the number, nil when unknown. A ratio has 4 places, no finer
	// than its counts resolve (cli.output.10). Display only.
	Value *float64
	// Unknown is why Value is nil, "" when it is known. Display only.
	Unknown string
}

// HealthSet is the seven numbers in S29's order.
type HealthSet []HealthNumber

// HealthSets is the health of a release. A rulebook's release has one set; an
// overlay's carries two, its own and the one resolved over its parent (S54),
// which M5-18 fills.
type HealthSets struct {
	// Own is the set of the rulebook's own rules. Display only.
	Own HealthSet
	// Resolved is the set resolved over an overlay's parent; nil for a
	// rulebook that is no overlay. Display only.
	Resolved HealthSet
}

// Health is the seven numbers of one release from its inputs alone: the
// same inputs give the same set. A book with no rules has every number
// unknown as "no rules", never zero.
func Health(in HealthInputs) HealthSets {
	if len(in.Book.Rules) == 0 {
		set := make(HealthSet, 0, len(model.HealthDerivations()))
		for _, d := range model.HealthDerivations() {
			set = append(set, HealthNumber{Name: d.Name, Unknown: model.HealthNoRules})
		}
		return HealthSets{Own: set}
	}
	history := historyTo(in.Book.History, in.Date)
	var active, live []model.Rule
	for _, r := range in.Book.Rules {
		switch r.Status {
		case model.Active:
			active = append(active, r)
			live = append(live, r)
		case model.Trial:
			live = append(live, r)
		case model.Proposed, model.Retired:
		}
	}
	return HealthSets{Own: HealthSet{
		rulesHeld(live, in.Coverage),
		entriesExplained(in.Coverage),
		proofPassRate(live, in.Grid),
		completeness(active, history),
		reviewCurrency(live, in.Date),
		attentionSize(in.Attention),
		daysToActiveMedian(history),
	}}
}

// historyTo is the entries made on or before date: a later one was not yet
// written at the release.
func historyTo(h []model.HistoryEntry, date string) []model.HistoryEntry {
	var out []model.HistoryEntry
	for _, e := range h {
		if day(e.When) <= date {
			out = append(out, e)
		}
	}
	return out
}

// day is the date part, YYYY-MM-DD, of a history entry's UTC time.
func day(when string) string {
	d, _, _ := strings.Cut(when, "T")
	return d
}

// ratio is the number num/den, to 4 places rounded half to even, or unknown
// with why when den is 0.
func ratio(name model.HealthName, num, den int, why string) HealthNumber {
	if den == 0 {
		return HealthNumber{Name: name, Unknown: why}
	}
	scaled := int64(num) * 10000
	q, rem := scaled/int64(den), scaled%int64(den)
	if c := 2 * rem; c > int64(den) || c == int64(den) && q%2 == 1 {
		q++
	}
	v := float64(q) / 10000
	return HealthNumber{Name: name, Value: &v}
}

// count is a whole number that is always known.
func count(name model.HealthName, n int) HealthNumber {
	v := float64(n)
	return HealthNumber{Name: name, Value: &v}
}

func rulesHeld(live []model.Rule, c model.Coverage) HealthNumber {
	named := map[model.RuleID]bool{}
	for _, e := range c.Entries {
		for _, r := range e.Rules {
			named[r] = true
		}
	}
	n := 0
	for _, r := range live {
		if named[r.ID] {
			n++
		}
	}
	return ratio(model.HealthRulesHeld, n, len(live), "no rule is active or on trial")
}

func entriesExplained(c model.Coverage) HealthNumber {
	n := 0
	for _, e := range c.Entries {
		if len(e.Rules) > 0 {
			n++
		}
	}
	return ratio(model.HealthEntriesExplained, n, len(c.Entries)+len(c.Unmapped), "the coverage holds no entry")
}

func proofPassRate(live []model.Rule, g model.Grid) HealthNumber {
	pass, ran := 0, 0
	for _, r := range live {
		for _, b := range r.Bindings {
			switch g[b.Ref(r.ID)] {
			case model.TruthPass:
				pass++
				ran++
			case model.TruthFail:
				ran++
			case model.TruthNotRun, model.TruthReviewed:
			}
		}
	}
	return ratio(model.HealthProofPassRate, pass, ran, "no proof ran")
}

func completeness(active []model.Rule, history []model.HistoryEntry) HealthNumber {
	decided := map[string]bool{}
	for _, e := range history {
		if e.Decision != "" {
			decided[e.Entity] = true
		}
	}
	n := 0
	for _, r := range active {
		if len(r.Sources) > 0 && len(r.Pairs) > 0 && decided[ruleEntity(r.ID)] {
			n++
		}
	}
	return ratio(model.HealthCompleteness, n, len(active), "no rule is active")
}

// ruleEntity is the history's name for a rule: rule:<id>.
func ruleEntity(id model.RuleID) string { return "rule:" + string(id) }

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
	return ratio(model.HealthReviewCurrency, current, dated, "no live rule has a review-by")
}

func attentionSize(l model.AttentionListing) HealthNumber {
	rules := map[model.RuleID]bool{}
	for _, it := range l.Items {
		if it.Kind != model.AttentionComplete {
			rules[it.Rule] = true
		}
	}
	return count(model.HealthAttentionSize, len(rules))
}

// daysToActiveMedian is the median of the whole days from each rule's
// proposed to its next active in the history: the lower middle of an even
// count. A rule that went active more than once counts each time it came from
// proposed.
func daysToActiveMedian(history []model.HistoryEntry) HealthNumber {
	proposed := map[string]time.Time{}
	var days []int
	for _, e := range history {
		when, err := time.Parse(time.DateOnly, day(e.When))
		if err != nil {
			continue
		}
		switch e.After.Status {
		case model.Proposed:
			proposed[e.Entity] = when
		case model.Active:
			from, ok := proposed[e.Entity]
			if !ok {
				continue
			}
			days = append(days, int(when.Sub(from).Hours()/24))
			delete(proposed, e.Entity)
		case model.Trial, model.Retired:
		}
	}
	if len(days) == 0 {
		return HealthNumber{Name: model.HealthDaysToActiveMedian, Unknown: "no rule went from proposed to active"}
	}
	slices.Sort(days)
	return count(model.HealthDaysToActiveMedian, days[(len(days)-1)/2])
}
