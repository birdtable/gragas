package model

// HealthName is the slug of one of the seven health numbers of a release
// (spec S29). Display only: a number is shown, and nothing decides on it.
type HealthName string

// The seven health numbers, in S29's order.
const (
	HealthRulesHeld          HealthName = "rules-held"
	HealthEntriesExplained   HealthName = "entries-explained"
	HealthProofPassRate      HealthName = "proof-pass-rate"
	HealthCompleteness       HealthName = "completeness"
	HealthReviewCurrency     HealthName = "review-currency"
	HealthAttentionSize      HealthName = "attention-size"
	HealthDaysToActiveMedian HealthName = "days-to-active-median"
)

// HealthNoRules is the reason every number of a rulebook with no rules is
// unknown: it is shown as "no rules", never as zero (S29, cli.output.9).
const HealthNoRules = "no rules"

// HealthDerivation is how one health number is derived, in words, as the
// contract's field reference prints it.
type HealthDerivation struct {
	// Name is the number's slug. Display only.
	Name HealthName
	// Derivation says what the number counts and over what. Display only.
	Derivation string
}

// HealthDerivations are the seven numbers in S29's order, each with its
// derivation. A ratio is num/den to 4 places, rounded half to even; an empty
// denominator makes it unknown with a reason, never zero. Live rules are
// those with status active or trial.
func HealthDerivations() []HealthDerivation {
	return []HealthDerivation{
		{HealthRulesHeld, "live rules that an entry of the coverage's entries-to-rules side names, over live rules"},
		{HealthEntriesExplained, "coverage units that a rule explains, over those units and the upstream entries nothing explains"},
		{HealthProofPassRate, "bindings of live rules whose proof is pass, over those whose proof ran (pass or fail); not run and reviewed did not run"},
		{HealthCompleteness, "active rules with a source, an example pair and a decision (a history entry up to the release that names one), over active rules"},
		{HealthReviewCurrency, "live rules with a review-by on or after the release date, over live rules that have one"},
		{HealthAttentionSize, "rules with at least one item in the attention listing at the release date, the nothing-missing kind left out; a whole number, no ratio, and no signal (S29)"},
		{HealthDaysToActiveMedian, "whole days from a rule's proposed to its active in the history up to the release date, the median, an even count taken at the lower middle"},
	}
}
