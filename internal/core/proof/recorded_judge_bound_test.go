package proof_test

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
)

const (
	eventSchema = `{"type":"object","properties":{"id":{},"total":{}},"required":["id","total"]}`
	eventAt     = "contracts/events/paid.json"
	eventRowOut = `{"id":"1","total":2}`
	internalRow = `{"id":"1","total":2,"margin":1}`
)

func queueList(queues string) string { return `{"item":"queue-list","queues":[` + queues + `]}` }

func bound(name, kind string, limit, sent int, over, at string) string {
	return fmt.Sprintf(`{"item":"bound","bound":%q,"kind":%q,"limit":%d,"sent":%d,"over":%q,"at_limit":%q}`,
		name, kind, limit, sent, over, at)
}

func goodBounds() []string {
	return []string{
		queueList(`"mail"`), bound("body", "body", 10, 11, "refused", "accepted"),
		bound("all", "requests", 4, 5, "refused", "accepted"), bound("mail", "queue", 2, 3, "refused", "accepted"),
	}
}

func metricList(metrics string) string { return `{"item":"metric-list","metrics":[` + metrics + `]}` }

// metricSide is a run that printed full with the source there and gone without it.
func metricSide(full, gone string) (side, []string) {
	s := side{judge: "unmeasured-null", written: map[string]string{"full.json": full, "gone.json": gone}}
	return s, []string{
		metricList(`"lcp"`), `{"item":"metric-report","output":"full.json"}`,
		`{"item":"metric-unmeasured","metric":"lcp","output":"gone.json"}`,
	}
}

const (
	metricFull = `{"metrics":[{"name":"lcp","value":12.5}]}`
	metricGone = `{"metrics":[{"name":"lcp","value":null,"reason":"no browser"}]}`
)

func rowSide(schema, row, internal string) (side, []string) {
	s := committedSide("outbox-row-event", eventAt, schema, "schema.json", map[string]string{"row.json": row, "internal.json": internal})
	return s, []string{fmt.Sprintf(
		`{"item":"event-row","event":"paid","path":%q,"digest":%q,"output":"schema.json","row":"row.json","internal":"internal.json"}`,
		eventAt, digest.Prefixed([]byte(schema)))}
}

func goodBound() []side {
	metrics, printed := metricSide(metricFull, metricGone)
	metrics.good = printed
	rows, left := rowSide(eventSchema, eventRowOut, internalRow)
	rows.good = left
	return []side{{judge: "bounded-work", good: goodBounds()}, metrics, rows}
}

// TestWorkThatIsNotBounded holds a daemon to refuse what is over each of its bounds.
//
// Risk: a daemon that takes any body, any number of requests or a queue that only grows passes.
func TestWorkThatIsNotBounded(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	work := side{judge: "bounded-work"}
	with := func(at int, line string) []string {
		out := goodBounds()
		out[at] = line
		return out
	}
	judgeOwn(t, []ownCase{
		{"a body over the cap is taken", work, with(1, bound("body", "body", 10, 11, "accepted", "accepted")), finding, "more than the limit"},
		{"no body cap shown", work, with(1, bound("one", "requests", 4, 5, "refused", "accepted")), unchecked, "a needed item is missing"},
		{"a listed queue with no run", work, with(0, queueList(`"mail","jobs"`)), unchecked, "a needed item is missing"},
		{"a queue the list leaves out", work, with(0, queueList("")), refused, "a queue the list does not name"},
		{"no limit", work, with(2, bound("all", "requests", 0, 5, "refused", "accepted")), refused, "a limit of nothing"},
		{"nothing over", work, with(2, bound("all", "requests", 4, 4, "refused", "accepted")), refused, "nothing over the limit"},
		{"refused at the limit", work, with(2, bound("all", "requests", 4, 5, "refused", "refused")), refused, "shows no bound"},
	})
}

// TestAMetricThatPrintsANumberUnmeasured holds a metric with no source to print null and a reason.
//
// Risk: a metric nobody measured prints 0 and reads as the best there is.
func TestAMetricThatPrintsANumberUnmeasured(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	one := func(name, full, gone string, change func([]string) []string, answer proof.RecordAnswer, why string) ownCase {
		s, items := metricSide(full, gone)
		if change != nil {
			items = change(items)
		}
		return ownCase{name, s, items, answer, why}
	}
	line := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	judgeOwn(t, []ownCase{
		one("zero", metricFull, `{"metrics":[{"name":"lcp","value":0,"reason":"no browser"}]}`, nil, finding, "null and a reason"),
		one("no reason", metricFull, `{"metrics":[{"name":"lcp","value":null}]}`, nil, finding, "null and a reason"),
		one("left out", metricFull, `{"metrics":[]}`, nil, finding, "null and a reason"),
		one("never measured", metricGone, metricGone, nil, refused, "no number with its source there"),
		one("no report", `[]`, metricGone, nil, refused, "no list metrics"),
		one("no report without", metricFull, `no`, nil, refused, "no list metrics"),
		one("an empty list", metricFull, metricGone, line(0, metricList("")), unchecked, "the list is empty"),
		one("a metric never taken away", `{"metrics":[{"name":"lcp","value":1},{"name":"inp","value":2}]}`, metricGone, line(0, metricList(`"lcp","inp"`)), unchecked, "a needed item is missing"),
		one("a metric the list leaves out", metricFull, metricGone, func(l []string) []string {
			return append(l, `{"item":"metric-unmeasured","metric":"inp","output":"gone.json"}`)
		}, refused, "a metric the list does not name"),
	})
}

// TestAnOutboxRowThatIsTheInternalRow holds the outbox row of a good event to the event's committed schema.
//
// Risk: the internal row is published as it is, with what no reader of the event was to see.
func TestAnOutboxRowThatIsTheInternalRow(t *testing.T) {
	t.Parallel()
	const finding, unchecked, refused = proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	one := func(name, schema, row, internal string, answer proof.RecordAnswer, why string) ownCase {
		s, items := rowSide(schema, row, internal)
		return ownCase{name, s, items, answer, why}
	}
	judgeOwn(t, []ownCase{
		one("a copy", eventSchema, internalRow, internalRow, finding, "does not name"),
		one("a required member gone", eventSchema, `{"id":"1"}`, internalRow, finding, "lacks 1 members"),
		one("nothing to leave out", eventSchema, eventRowOut, eventRowOut, unchecked, "a copy would pass"),
		one("no properties", `{"type":"object"}`, eventRowOut, internalRow, unchecked, "names no properties"),
		one("no object", eventSchema, `[1]`, internalRow, refused, "no JSON object"),
		one("no internal row", eventSchema, eventRowOut, `x`, refused, "no JSON object"),
	})
}
