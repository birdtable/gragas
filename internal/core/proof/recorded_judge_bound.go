package proof

import (
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/canon"
)

// The judges of a daemon's bounds, of a metric that cannot be measured and of the outbox row of a good event.

const (
	queueListItem    = "queue-list"
	boundItem        = "bound"
	metricListItem   = "metric-list"
	metricReportItem = "metric-report"
	metricGoneItem   = "metric-unmeasured"
	eventRowItem     = "event-row"
)

func boundItems() []itemRow {
	answer := func() recordKey { return wordKey("refused", "accepted") }
	return []itemRow{
		{queueListItem, true, "", "test", map[string]recordKey{"queues": setKey()}},
		{boundItem, true, "bound", "test", map[string]recordKey{
			"bound": textKey(), "kind": wordKey("body", "requests", "queue"), "limit": wholeKey(), "sent": wholeKey(),
			"over": answer(), "at_limit": answer(),
		}},
		{metricListItem, true, "", "test", map[string]recordKey{"metrics": setKey()}},
		{metricReportItem, true, "", "test", map[string]recordKey{"output": textKey()}},
		{metricGoneItem, true, "metric", "test", map[string]recordKey{"metric": textKey(), "output": textKey()}},
		{eventRowItem, true, "event", "test", map[string]recordKey{
			"event": textKey(), "path": textKey(), "digest": digestKey(), "output": textKey(), "row": textKey(),
			"internal": textKey(),
		}},
	}
}

func boundJudges() []RecordedJudge {
	return []RecordedJudge{
		{"bounded-work", []string{queueListItem, boundItem}, judgeBoundedWork},
		{"unmeasured-null", []string{metricListItem, metricReportItem, metricGoneItem}, judgeUnmeasuredNull},
		{"outbox-row-event", []string{eventRowItem}, judgeOutboxRow},
	}
}

// judgeBoundedWork: a body over the cap, one request over the limit and one item over each listed queue's bound are
// each refused, and what is at the limit is not.
func judgeBoundedWork(b *bench) {
	list, listed := b.one(queueListItem)
	bounds := b.each(boundItem)
	for _, kind := range []string{"body", "requests"} {
		if !slices.ContainsFunc(bounds, func(it RecordItem) bool { return it.Values.Text("kind") == kind }) {
			b.missing(boundItem, labelled("kind", kind), "")
		}
	}
	var queues []string
	if listed {
		queues = list.Values.List("queues")
	}
	held := map[string]bool{}
	for _, it := range bounds {
		name, limit := it.Values.Text("bound"), whole(it, "limit")
		labels := labelled("bound", name)
		if it.Values.Text("kind") == "queue" {
			held[name] = true
			b.ran(!listed || slices.Contains(queues, name), it, labels, "a queue the list does not name")
		}
		b.ran(limit > 0, it, labels, "a limit of nothing")
		b.ran(whole(it, "sent") > limit, it, labels, "nothing over the limit was sent")
		b.ran(it.Values.Text("at_limit") == "accepted", it, labels, "refused at the limit too, so the refusal shows no bound")
		b.finds(it.Values.Text("over") == "accepted", it, labels, "more than the limit is taken", whole(it, "sent"))
	}
	for _, queue := range queues {
		if !held[queue] {
			b.missing(boundItem, labelled("bound", queue), "")
		}
	}
	b.judged(bounds)
}

// metricsOf is the metrics of the report an item names, by name.
func (b *bench) metricsOf(it RecordItem) (map[string]canon.Object, bool) {
	rows, ok := listedRows(b.record.outputs[it.Values.Text("output")], "metrics")
	b.ran(ok, it, nil, "the output holds no list metrics")
	out := map[string]canon.Object{}
	for _, row := range rows {
		out[rowText(row, "name")] = row
	}
	return out, ok
}

// judgeUnmeasuredNull: each listed metric is a number where its source is there, and with the source taken away prints
// null and a reason.
func judgeUnmeasuredNull(b *bench) {
	list, listed := b.one(metricListItem)
	full, reported := b.one(metricReportItem)
	gone := b.all(metricGoneItem)
	if !listed || !reported || len(gone) == 0 {
		return
	}
	metrics := list.Values.List("metrics")
	if len(metrics) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list is empty", Item: list.Name, Line: list.Line})
		return
	}
	measured, ok := b.metricsOf(full)
	if !ok {
		return
	}
	taken := map[string]bool{}
	for _, it := range gone {
		name := it.Values.Text("metric")
		labels := labelled("metric", name)
		taken[name] = true
		b.ran(slices.Contains(metrics, name), it, labels, "a metric the list does not name")
		without, ok := b.metricsOf(it)
		if !ok {
			continue
		}
		row, there := without[name]
		_, null := row["value"].(canon.Null)
		b.finds(!there || !null || rowText(row, "reason") == "", it, labels, "without its source it does not print null and a reason", 0)
	}
	for _, name := range metrics {
		labels := labelled("metric", name)
		if !taken[name] {
			b.missing(metricGoneItem, labels, "")
		}
		var number bool
		switch measured[name]["value"].(type) {
		case canon.Int, canon.Float:
			number = true
		}
		b.ran(number, full, labels, "no number with its source there")
	}
	b.judged(gone)
}

// judgeOutboxRow: the row a good event left in the outbox is the event as its committed schema has it at the top, and
// not the internal row.
func judgeOutboxRow(b *bench) {
	for _, it := range b.all(eventRowItem) {
		judgeEventRow(b, it)
	}
	b.judged(b.each(eventRowItem))
}

func judgeEventRow(b *bench, it RecordItem) {
	labels := labelled("event", it.Values.Text("event"))
	content, ok := b.committed(it)
	if !ok {
		return
	}
	schema, object := jsonMembers(content)
	properties, named := schema["properties"].(canon.Object)
	if !object || !named || len(properties) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the schema names no properties at its top", Item: it.Name, Line: it.Line, Labels: labels})
		return
	}
	row, rowRead := jsonMembers(b.record.outputs[it.Values.Text("row")])
	internal, internalRead := jsonMembers(b.record.outputs[it.Values.Text("internal")])
	if !rowRead || !internalRead {
		b.ran(false, it, labels, "a row that is no JSON object")
		return
	}
	beyond := func(o canon.Object) []string {
		return slices.DeleteFunc(canon.SortedKeys(o), func(k string) bool { _, ok := properties[k]; return ok })
	}
	left := lacks(row, schema)
	// The row's member names are the run's own and are counted, not said.
	more := len(beyond(row))
	b.finds(more > 0, it, labels, "the row holds members the event's schema does not name", int64(more))
	b.finds(left > 0, it, labels, "the row lacks "+strconv.Itoa(left)+" members the schema requires", int64(left))
	if len(beyond(internal)) == 0 {
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "the internal row holds nothing the event leaves out, so a copy would pass",
			Item: it.Name, Line: it.Line, Labels: labels,
		})
	}
}

// lacks is how many members the schema requires that row does not hold.
func lacks(row, schema canon.Object) int {
	left := 0
	if required, ok := schema["required"].(canon.Array); ok {
		for _, v := range required {
			if k, ok := v.(canon.String); ok {
				if _, there := row[string(k)]; !there {
					left++
				}
			}
		}
	}
	return left
}

// jsonMembers is the members of content, or false where it is no JSON object.
func jsonMembers(content []byte) (canon.Object, bool) {
	v, err := canon.Decode(content)
	o, ok := v.(canon.Object)
	return o, err == nil && ok
}
