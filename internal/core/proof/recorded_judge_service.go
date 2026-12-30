package proof

import "slices"

// serviceJudges is the judges of the must rules of a service that are shown by a run.
func serviceJudges() []RecordedJudge {
	return []RecordedJudge{
		{"origin-builder", []string{"builder-given"}, judgeOriginBuilder},
		{"refusal-apart", []string{"failed-message"}, judgeRefusalApart},
		{"request-id", []string{"failed-request"}, judgeRequestID},
		{"rejected-level", []string{"rejected-request"}, judgeRejectedLevel},
		{"filter-matches", []string{"metric-filters", "metric-filter"}, judgeFilterMatches},
		{"relay-replay", []string{"row-relayed", "row-replayed", "sweep-setup"}, judgeRelayReplay},
		{"contract-fuzz", []string{"contract-operations", "fuzzed-operation"}, judgeContractFuzz},
	}
}

// noneOf says of each case that no item of a name holds under its key that it is missing, where there is any item.
func (b *bench) noneOf(name, key string, items []RecordItem, cases []string, what func(string) string) {
	for _, c := range cases {
		if len(items) > 0 && !slices.ContainsFunc(items, func(it RecordItem) bool { return it.Values.Text(key) == c }) {
			b.missing(name, labelled(key, c), what(c))
		}
	}
}

// judgeOriginBuilder holds the cross-origin builder to emit no wildcard origin and no privileged header.
func judgeOriginBuilder(b *bench) {
	all := b.all("builder-given")
	for _, it := range all {
		given := it.Values.Text("given")
		labels := labelled("given", given)
		if given == "listed-origin" {
			b.ran(yes(it, "emitted"), it, labels, "the listed origin is not emitted, so the others show nothing")
			continue
		}
		b.finds(yes(it, "emitted"), it, labels, "the builder emits what it must not", 0)
	}
	b.noneOf("builder-given", "given", all, builderGivenWords(), func(c string) string { return c })
	b.judged(all)
}

// judgeRefusalApart holds a permanent refusal to be acknowledged and a transient failure to be thrown.
func judgeRefusalApart(b *bench) {
	all := b.all("failed-message")
	for _, it := range all {
		failure, acknowledged := it.Values.Text("failure"), yes(it, "acknowledged")
		labels := labelled("failure", failure)
		b.finds(failure == "permanent" && !acknowledged, it, labels, "a permanent refusal is not acknowledged", 0)
		b.finds(failure == "transient" && acknowledged, it, labels, "a transient failure is acknowledged", 0)
	}
	b.noneOf("failed-message", "failure", all, []string{"permanent", "transient"},
		func(c string) string { return "a " + c + " failure" })
	b.judged(all)
}

// judgeRequestID holds every failed request, at the handler and at the gateway, to answer with a request id.
func judgeRequestID(b *bench) {
	all := b.all("failed-request")
	for _, it := range all {
		labels := []RecordLabel{{"from", it.Values.Text("from")}, {"request", it.Values.Text("request")}}
		b.ran(whole(it, "status") >= 400, it, labels, "a request that did not fail")
		b.finds(it.Values.Text("id") == "", it, labels, "an error carries no request id", 0)
	}
	b.noneOf("failed-request", "from", all, []string{"handler", "gateway"},
		func(c string) string { return "one from the " + c })
	b.judged(all)
}

// judgeRejectedLevel holds a request the service rejects to be logged at warn.
func judgeRejectedLevel(b *bench) {
	all := b.all("rejected-request")
	for _, it := range all {
		cause, status := it.Values.Text("cause"), whole(it, "status")
		labels := labelled("cause", cause)
		b.ran(status >= 400 && status < 500, it, labels, "a request that was not rejected")
		b.finds(it.Values.Text("level") != "warn", it, labels, "a rejected request is not logged at warn", 0)
	}
	b.noneOf("rejected-request", "cause", all, []string{"validation", "permission"},
		func(c string) string { return c })
	b.judged(all)
}

// judgeFilterMatches holds every metric filter to match a line of the run.
func judgeFilterMatches(b *bench) {
	list, ok := b.one("metric-filters")
	all := b.all("metric-filter")
	for _, it := range all {
		b.finds(whole(it, "matched") == 0, it, labelled("filter", it.Values.Text("filter")),
			"a metric filter matches no line the code emits", 0)
	}
	b.judged(all)
	if !ok {
		return
	}
	filters := list.Values.List("filters")
	if len(filters) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no filter", Item: list.Name, Line: list.Line})
	}
	for _, it := range all {
		filter := it.Values.Text("filter")
		b.ran(slices.Contains(filters, filter), it, labelled("filter", filter), "a filter the list does not name")
	}
	b.noneOf("metric-filter", "filter", all, filters, func(string) string { return "a listed filter" })
}

// judgeRelayReplay holds the relay to publish one row under one id, to publish it again on a replay, and production
// to create the sweep.
func judgeRelayReplay(b *bench) {
	relayed, hasRelayed := b.one("row-relayed")
	replayed, hasReplayed := b.one("row-replayed")
	sweep, hasSweep := b.one("sweep-setup")
	if hasRelayed {
		ids := whole(relayed, "ids")
		b.ran(whole(relayed, "runs") >= 2, relayed, nil, "the relay was not run twice over the row")
		publishes := whole(relayed, "publishes")
		b.ran(publishes > 0, relayed, nil, "nothing was published")
		b.ran(ids <= publishes, relayed, nil, "more event ids than publishes")
		b.finds(publishes > 0 && ids == 0, relayed, nil, "a row is published with no event id", 0)
		b.finds(ids > 1, relayed, nil, "one row is published under more than one id", ids)
	}
	if hasReplayed {
		publishes := whole(replayed, "publishes")
		b.finds(publishes == 0, replayed, nil, "a replay publishes nothing", 0)
		b.finds(publishes > 0 && !yes(replayed, "same_id"), replayed, nil, "a replay publishes under another id", 0)
	}
	if hasSweep {
		b.finds(!yes(sweep, "present"), sweep, nil, "production creates no sweep", 0)
	}
}

// judgeContractFuzz holds every operation of the contract to be fuzzed and every response to fit the contract.
func judgeContractFuzz(b *bench) {
	list, ok := b.one("contract-operations")
	all := b.all("fuzzed-operation")
	for _, it := range all {
		labels := labelled("operation", it.Values.Text("operation"))
		failures := whole(it, "failures")
		b.finds(whole(it, "requests") == 0, it, labels, "an operation of the contract is not fuzzed", 0)
		b.finds(failures > 0, it, labels, "a response does not fit the contract", failures)
	}
	b.judged(all)
	if !ok {
		return
	}
	operations := list.Values.List("operations")
	if len(operations) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no operation", Item: list.Name, Line: list.Line})
	}
	for _, it := range all {
		operation := it.Values.Text("operation")
		b.ran(slices.Contains(operations, operation), it, labelled("operation", operation),
			"an operation the list does not name")
	}
	b.noneOf("fuzzed-operation", "operation", all, operations, func(string) string { return "a listed operation" })
}
