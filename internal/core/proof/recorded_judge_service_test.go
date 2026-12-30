package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func builderGiven(given string, emitted bool) string {
	return fmt.Sprintf(`{"item":"builder-given","given":%q,"emitted":%t}`, given, emitted)
}

func failedMessage(failure string, acknowledged bool) string {
	return fmt.Sprintf(`{"item":"failed-message","failure":%q,"acknowledged":%t}`, failure, acknowledged)
}

func failedRequest(from string, status int, id string) string {
	return fmt.Sprintf(`{"item":"failed-request","from":%q,"request":"r","status":%d,"id":%q}`, from, status, id)
}

func rejectedRequest(cause string, status int, level string) string {
	return fmt.Sprintf(`{"item":"rejected-request","cause":%q,"status":%d,"level":%q}`, cause, status, level)
}

func metricFilters(filters string) string {
	return `{"item":"metric-filters","filters":[` + filters + `]}`
}

func metricFilter(filter string, matched int) string {
	return fmt.Sprintf(`{"item":"metric-filter","filter":%q,"matched":%d}`, filter, matched)
}

func rowRelayed(runs, publishes, ids int) string {
	return fmt.Sprintf(`{"item":"row-relayed","runs":%d,"publishes":%d,"ids":%d}`, runs, publishes, ids)
}

func rowReplayed(publishes int, same bool) string {
	return fmt.Sprintf(`{"item":"row-replayed","publishes":%d,"same_id":%t}`, publishes, same)
}

func sweepSetup(present bool) string {
	return fmt.Sprintf(`{"item":"sweep-setup","present":%t}`, present)
}

func contractOperations(operations string) string {
	return `{"item":"contract-operations","operations":[` + operations + `]}`
}

func fuzzedOperation(operation string, requests, failures int) string {
	return fmt.Sprintf(`{"item":"fuzzed-operation","operation":%q,"requests":%d,"failures":%d}`,
		operation, requests, failures)
}

// goodService is one good side of each judge of a service.
func goodService() []side {
	return []side{
		{judge: "origin-builder", good: []string{
			builderGiven("wildcard-origin", false), builderGiven("privileged-header", false),
			builderGiven("listed-origin", true),
		}},
		{judge: "refusal-apart", good: []string{failedMessage("permanent", true), failedMessage("transient", false)}},
		{judge: "request-id", good: []string{failedRequest("handler", 500, "a1"), failedRequest("gateway", 502, "a2")}},
		{judge: "rejected-level", good: []string{
			rejectedRequest("validation", 400, "warn"), rejectedRequest("permission", 403, "warn"),
		}},
		{judge: "filter-matches", good: []string{metricFilters(`"errors"`), metricFilter("errors", 1)}},
		{judge: "relay-replay", good: []string{rowRelayed(2, 2, 1), rowReplayed(1, true), sweepSetup(true)}},
		{judge: "contract-fuzz", good: []string{contractOperations(`"GET /a"`), fuzzedOperation("GET /a", 3, 0)}},
	}
}

// TestAJudgeOfAServiceRuleIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a fault of a service reads as a run that shows none.
func TestAJudgeOfAServiceRuleIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked,
		proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, at, at+1) }
	}
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"wildcard out": {"origin-builder", set(0, builderGiven("wildcard-origin", true)), finding, "emits what it must not"},
		"header out": {"origin-builder", set(1, builderGiven("privileged-header", true)), finding,
			"emits what it must not"},
		"nothing out": {"origin-builder", set(2, builderGiven("listed-origin", false)), refused, "the listed origin"},
		"no wildcard": {"origin-builder", drop(0), unchecked, "wildcard-origin"},
		"no header":   {"origin-builder", drop(1), unchecked, "privileged-header"},
		"no listed":   {"origin-builder", drop(2), unchecked, "listed-origin"},

		"refusal thrown":  {"refusal-apart", set(0, failedMessage("permanent", false)), finding, "is not acknowledged"},
		"failure dropped": {"refusal-apart", set(1, failedMessage("transient", true)), finding, "transient failure is acknowledged"},
		"no permanent":    {"refusal-apart", drop(0), unchecked, "a permanent failure"},
		"no transient":    {"refusal-apart", drop(1), unchecked, "a transient failure"},

		"no id":      {"request-id", set(1, failedRequest("gateway", 502, "")), finding, "no request id"},
		"not failed": {"request-id", set(0, failedRequest("handler", 200, "a1")), refused, "did not fail"},
		"no handler": {"request-id", drop(0), unchecked, "from the handler"},
		"no gateway": {"request-id", drop(1), unchecked, "from the gateway"},

		"logged error":  {"rejected-level", set(0, rejectedRequest("validation", 400, "error")), finding, "not logged at warn"},
		"not logged":    {"rejected-level", set(1, rejectedRequest("permission", 403, "none")), finding, "not logged at warn"},
		"not rejected":  {"rejected-level", set(0, rejectedRequest("validation", 200, "warn")), refused, "was not rejected"},
		"a server fail": {"rejected-level", set(0, rejectedRequest("validation", 500, "warn")), refused, "was not rejected"},
		"no validation": {"rejected-level", drop(0), unchecked, "validation"},
		"no permission": {"rejected-level", drop(1), unchecked, "permission"},

		"dead filter":     {"filter-matches", set(1, metricFilter("errors", 0)), finding, "matches no line"},
		"unnamed filter":  {"filter-matches", set(0, metricFilters("")), refused, "does not name"},
		"filter untried":  {"filter-matches", set(0, metricFilters(`"errors","slow"`)), unchecked, "a listed filter"},
		"no filter named": {"filter-matches", func([]string) []string { return []string{metricFilters("")} }, unchecked, "names no filter"},

		"two ids":       {"relay-replay", set(0, rowRelayed(2, 2, 2)), finding, "more than one id"},
		"no replay":     {"relay-replay", set(1, rowReplayed(0, true)), finding, "publishes nothing"},
		"a new id":      {"relay-replay", set(1, rowReplayed(1, false)), finding, "another id"},
		"no sweep":      {"relay-replay", set(2, sweepSetup(false)), finding, "no sweep"},
		"no event id":   {"relay-replay", set(0, rowRelayed(2, 2, 0)), finding, "with no event id"},
		"more ids":      {"relay-replay", set(0, rowRelayed(2, 2, 3)), refused, "more event ids"},
		"run once":      {"relay-replay", set(0, rowRelayed(1, 1, 1)), refused, "not run twice"},
		"not published": {"relay-replay", set(0, rowRelayed(2, 0, 0)), refused, "nothing was published"},

		"a bad answer":     {"contract-fuzz", set(1, fuzzedOperation("GET /a", 3, 1)), finding, "does not fit"},
		"not fuzzed":       {"contract-fuzz", set(1, fuzzedOperation("GET /a", 0, 0)), finding, "is not fuzzed"},
		"unnamed one":      {"contract-fuzz", set(0, contractOperations("")), refused, "does not name"},
		"one left out":     {"contract-fuzz", set(0, contractOperations(`"GET /a","PUT /a"`)), unchecked, "a listed operation"},
		"no one named":     {"contract-fuzz", func([]string) []string { return []string{contractOperations("")} }, unchecked, "names no operation"},
		"all as they were": {"contract-fuzz", func(l []string) []string { return l }, fine, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodService()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			v := judge(t, j, "test", "pass", c.with(slices.Clone(j.good)))
			if v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
				t.Errorf("%s: got %+v", name, v)
			}
		})
	}
}
