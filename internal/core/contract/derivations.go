package contract

// Derivations returns the derivation rules of the field reference, by the section
// of the page ("entity-health") and the field's dotted name ("numbers[].name"),
// joined by a slash. A field with no row reads "to be written" until the
// ticket that computes it writes one. The text is what the engine computes, so
// a rule here is a current fact (docs.freshness.4): it is held by the
// engine's own code and its tests, and it says what is built.
func Derivations() map[string]string {
	return map[string]string{
		"document-bundle/health":           "the release's seven health numbers: `entity-health`, computed by the engine at the release and never edited (S29)",
		"entity-release/health":            "the seven health numbers of the release, computed by the engine from the rulebook, its proof grid and its history at the release; never typed, never edited, and never folded with signals (S29)",
		"entity-health/numbers":            "seven numbers in S29's order: rules-held, entries-explained, proof-pass-rate, completeness, review-currency, attention-size, days-to-active-median. Each is derived from the rulebook, the proof grid and the history alone, and from no clock: the release date is an authored input (S57)",
		"entity-health/numbers[].name":     "one of the seven names above, in that order; each stands once in every release, whether or not it has a value",
		"entity-health/numbers[].value":    "the number, shown no finer than its source resolves. A ratio is the exact decimal of its numerator over its denominator to 4 places, rounded half to even; attention-size and days-to-active-median are whole numbers. A live rule is one that is active or trial. rules-held: live rules held by at least one binding, over live rules. entries-explained: entries that map to a rule, over all entries, an upstream entry no rule explains included. proof-pass-rate: grid results `pass` over those that ran (`pass` and `fail`); `not run` and `reviewed` did not run. completeness: active rules with a source, an example pair and a decision (a history entry naming one), over active rules. review-currency: live rules whose review-by is on or after the release date, over live rules that have one. attention-size: rules with at least one item of seven kinds, once however many apply: an unproven binding; a missing source, example pair or decision, asked of live rules only; an overdue review-by; planned past its zero-by; a blocked binding. days-to-active-median: whole UTC days from a rule's `proposed` to its `active` in the history, the median, the lower middle of an even count. A number that cannot be established, because its denominator is empty or no rule went active, has a reason in place of a value and is never 0",
		"entity-health/numbers[].reason":   "why the number has no value; a number has a value or a reason, exactly one of them. Any number: \"no rules\", for a rulebook with no rules. rules-held: \"no rule is active or trial\". entries-explained: \"the rulebook has no entries\". proof-pass-rate: \"no proof ran\" or \"a proof is out of date\". completeness: \"no rule is active\". review-currency: \"no live rule has a review-by\". days-to-active-median: \"no rule went from proposed to active in the history\". A number with another number's reason is refused",
		"entity-rule/scope.paths":          "path matchers, each matched from the project's root: a `*` and a `?` stop at a `/`, and `**/` is any number of folders, none included. So `*.go` holds only a Go file at the root and `**/*.go` one at any depth, `**/go.mod` a `go.mod` at the root or below, and a root file is named literally (`go.mod`): a matcher means the depth it writes. The gate refuses one that starts with `*` but not `**/`",
		"entity-preset/entries":            "the entries of the tool its plugin was given. A tool of several preset files has a row for each, every one with this whole count, so a reader that adds up counts a tool once",
		"entity-preset/path":               "the file's path below the rulebook's folder, `presets/<tool>/<path>`, where the tool's plugin declares several preset files; not written for a tool of one file",
		"entity-rulebook/docs_profile":     "the docs profile the rulebook's docs are written with when a run names none: `docs_profile` of rulebook.yaml or of the `rulebook` table, absent when the rulebook sets none",
		"entity-upstream-set/tool_version": "the version of the tool the preset was read with, as the run that wrote the list found it; a list of version 2 names it, one of version 1 names none. A link finding says the list is older than the newest tested version of the tool",
		"entity-health/resolved":           "true for the set an overlay presents over its resolved chain, false for the set of its own rules and for a rulebook's only set (S54)",
	}
}

// derivationOf is the derivation of one field of a section, or the placeholder.
func derivationOf(section, field string) string {
	if d, ok := Derivations()[section+"/"+field]; ok {
		return d
	}
	return "to be written"
}
