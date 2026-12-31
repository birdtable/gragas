package proof

// serviceItems is what a run writes of a service: what its cross-origin builder emits, what becomes of a failed
// message, request or log filter, what its relay publishes and what a fuzzer finds of its contract.
func serviceItems() []itemRow {
	row := func(name, per string, keys map[string]recordKey) itemRow {
		return itemRow{name, true, per, "test", keys}
	}
	return []itemRow{
		row("builder-given", "given", map[string]recordKey{"given": wordKey(builderGivenWords()...), "emitted": flagKey()}),
		row("failed-message", "failure", map[string]recordKey{
			"failure": wordKey("permanent", "transient"), "acknowledged": flagKey(),
		}),
		row("failed-request", "from request", map[string]recordKey{
			"from": wordKey("handler", "gateway"), "request": textKey(), "status": wholeKey(), "id": textKey(),
		}),
		row("rejected-request", "cause", map[string]recordKey{
			"cause": wordKey("validation", "permission"), "status": wholeKey(),
			"level": wordKey("debug", "info", "warn", "error", "none"),
		}),
		row("metric-filters", "", map[string]recordKey{"filters": setKey()}),
		row("metric-filter", "filter", map[string]recordKey{"filter": textKey(), "matched": wholeKey()}),
		row("row-relayed", "", map[string]recordKey{"runs": wholeKey(), "publishes": wholeKey(), "ids": wholeKey()}),
		row("row-replayed", "", map[string]recordKey{"publishes": wholeKey(), "same_id": flagKey()}),
		row("sweep-setup", "", map[string]recordKey{"present": flagKey()}),
		row("contract-operations", "", map[string]recordKey{"operations": setKey()}),
		row("fuzzed-operation", "operation", map[string]recordKey{
			"operation": textKey(), "requests": wholeKey(), "failures": wholeKey(),
		}),
	}
}

// builderGivenWords is what a cross-origin builder is given: two things it must not emit and one it must.
func builderGivenWords() []string {
	return []string{"wildcard-origin", "privileged-header", "listed-origin"}
}
