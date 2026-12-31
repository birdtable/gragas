package model

import "slices"

// The seven health numbers of a release (docs/spec.md S29), in its order.
const (
	HealthRulesHeld        = "rules-held"
	HealthEntriesExplained = "entries-explained"
	HealthProofPassRate    = "proof-pass-rate"
	HealthCompleteness     = "completeness"
	HealthReviewCurrency   = "review-currency"
	HealthAttentionSize    = "attention-size"
	HealthDaysToActive     = "days-to-active-median"
)

// Why a health number is absent. The contract's entity-health schema lists the
// same texts, and a reader is shown them as they stand.
const (
	// HealthNoRules is every number's reason in a rulebook with no rule.
	HealthNoRules = "no rules"
	// HealthNoLiveRule is rules-held's: every rule is proposed or retired.
	HealthNoLiveRule = "no rule is active or trial"
	// HealthNoEntries is entries-explained's.
	HealthNoEntries = "the rulebook has no entries"
	// HealthNoProof is proof-pass-rate's: no cell of the grid passed or failed.
	HealthNoProof = "no proof ran"
	// HealthStaleProof is proof-pass-rate's too: a proof is of another input
	// than the one there is now.
	HealthStaleProof = "a proof is out of date"
	// HealthNoActiveRule is completeness's.
	HealthNoActiveRule = "no rule is active"
	// HealthNoReviewBy is review-currency's.
	HealthNoReviewBy = "no live rule has a review-by"
	// HealthNoActivation is days-to-active-median's.
	HealthNoActivation = "no rule went from proposed to active in the history"
	// HealthNoHistory is a resolved set's, for each number that is read from
	// the history: a release holds none, so the parent's part of it is unknown.
	HealthNoHistory = "the parent's release holds no history"
)

// HealthNames are the names of the seven numbers, in S29's order.
func HealthNames() []string {
	return []string{HealthRulesHeld, HealthEntriesExplained, HealthProofPassRate, HealthCompleteness,
		HealthReviewCurrency, HealthAttentionSize, HealthDaysToActive}
}

// HealthReasons are the reasons the number name may be absent for, and none
// for a name that is not one of the seven.
func HealthReasons(name string) []string {
	own := map[string]string{
		HealthRulesHeld:        HealthNoLiveRule,
		HealthEntriesExplained: HealthNoEntries,
		HealthProofPassRate:    HealthNoProof,
		HealthCompleteness:     HealthNoActiveRule,
		HealthReviewCurrency:   HealthNoReviewBy,
		HealthDaysToActive:     HealthNoActivation,
	}
	if !slices.Contains(HealthNames(), name) {
		return nil
	}
	out := []string{HealthNoRules}
	if why, ok := own[name]; ok {
		out = append(out, why)
	}
	if name == HealthProofPassRate {
		out = append(out, HealthStaleProof)
	}
	return out
}

// ResolvedHealthReasons are HealthReasons for the set an overlay presents over
// its resolved chain (S54): a number that needs the history of every rule in it
// is absent for the parent's, and for no reason of its own.
func ResolvedHealthReasons(name string) []string {
	switch name {
	case HealthCompleteness, HealthAttentionSize, HealthDaysToActive:
		return []string{HealthNoRules, HealthNoHistory}
	}
	return HealthReasons(name)
}
