package proof

import (
	"slices"
	"strings"
)

// The judges of something planted read what a child of the program saw, when a slow step was first heard from, and
// the numbers a meter of known resolution and total was shown with.

const (
	childItem = "planted-child"
	replyItem = "child-reply"
	stepItem  = "slow-step"
	lineItem  = "step-line"
	meterItem = "meter"
	rowItem   = "meter-row"
)

const (
	rowMeasured  = "measured"
	rowRemainder = "remainder"
	rowEstimate  = "estimate"
)

// The replies a planted child is made to give: one a program must take, and two it must not.
const (
	replyGood    = "good"
	replyLong    = "too-long"
	replyUnknown = "unknown-version"
)

// quietMillis is how long a step may run with nothing printed.
const quietMillis = 2000

func plantedItems() []itemRow {
	return []itemRow{
		{childItem, true, "", "test", map[string]recordKey{"variables": manyKey(0, notAVariable)}},
		{replyItem, true, "reply", "test", map[string]recordKey{
			"reply": wordKey(replyGood, replyLong, replyUnknown), "taken": flagKey(),
		}},
		{stepItem, true, "step", "test", map[string]recordKey{"step": labelKey(), "ms": wholeKey()}},
		{lineItem, false, "", "test", map[string]recordKey{"step": labelKey(), "at_ms": wholeKey()}},
		{meterItem, true, "meter", "test", map[string]recordKey{
			"meter": labelKey(), "decimals": wholeKey(), "total": numberKey(), "measured": numberKey(),
		}},
		{rowItem, false, "", "test", map[string]recordKey{
			"meter": labelKey(), "row": labelKey(), "kind": wordKey(rowMeasured, rowRemainder, rowEstimate),
			"value": numberKey(), "marked": flagKey(),
		}},
	}
}

// notAVariable refuses anything but the name of a variable, so that no value of one is in a record.
func notAVariable(s string) string {
	if notALabel(s) != "" || strings.ContainsAny(s, "-.") {
		return "not the name of a variable: letters, digits and _"
	}
	return ""
}

func numberKey() recordKey { return recordKey{kind: textKind, form: &valueForm{bad: notANumber}} }

// A number has at most these digits on each side of its point, so that a meter's sum is whole and exact.
const (
	wholeDigits = 12
	partDigits  = 6
)

// notANumber holds a number as it was shown: digits, and at most one point between two of them.
func notANumber(s string) string {
	whole, part, point := strings.Cut(s, ".")
	digits := func(d string, most int) bool {
		return d != "" && len(d) <= most && strings.Trim(d, "0123456789") == ""
	}
	if !digits(whole, wholeDigits) || point && !digits(part, partDigits) {
		return "not a number of 1 to 12 digits, with 1 to 6 more after a point"
	}
	return ""
}

// millionths is a number that notANumber takes, in millionths, so under 10 to the 18th.
func millionths(s string) int64 {
	whole, part, _ := strings.Cut(s, ".")
	var n int64
	for _, digit := range whole + part + strings.Repeat("0", partDigits-len(part)) {
		n = n*10 + int64(digit-'0')
	}
	return n
}

func plantedJudges() []RecordedJudge {
	return []RecordedJudge{
		{"bare-child", []string{childItem, replyItem}, judgeBareChild},
		{"progress", []string{stepItem}, judgeProgress},
		{"resolution", []string{meterItem, rowItem}, judgeResolution},
	}
}

// judgeBareChild: a planted child sees PATH and LANG only, and its reply is not taken where it is too long, nor where
// it is of an unknown version. Its good reply is taken, which shows that the program reads a reply at all.
func judgeBareChild(b *bench) {
	it, ok := b.one(childItem)
	replies := b.each(replyItem)
	if len(replies) == 0 {
		b.missing(replyItem, nil, "")
	}
	if !ok || len(replies) == 0 {
		return
	}
	names := it.Values.List("variables")
	b.ran(len(names) > 0, it, nil, "the child printed no variable, so it is not shown to have run")
	other := slices.ContainsFunc(names, func(n string) bool { return n != "PATH" && n != "LANG" })
	b.finds(other, it, nil, "the child has another variable than PATH and LANG", 0)
	for _, reply := range []string{replyGood, replyLong, replyUnknown} {
		b.reply(reply, replies)
	}
	b.judged([]RecordItem{it})
}

// reply holds whether one planted reply was taken.
func (b *bench) reply(which string, replies []RecordItem) {
	labels := labelled("reply", which)
	at := slices.IndexFunc(replies, func(r RecordItem) bool { return r.Values.Text("reply") == which })
	if at < 0 {
		b.missing(replyItem, labels, "")
		return
	}
	it := replies[at]
	switch which {
	case replyGood:
		b.ran(yes(it, "taken"), it, labels, "the good reply was not taken, so the other replies show nothing")
	case replyLong:
		b.finds(yes(it, "taken"), it, labels, "a reply too long was taken", 0)
	default:
		b.finds(yes(it, "taken"), it, labels, "a reply of an unknown version was taken", 0)
	}
}

// judgeProgress: a step of more than 2 s is heard from within 2 s. No step-line is needed: a silent step has none.
func judgeProgress(b *bench) {
	steps := b.all(stepItem)
	lines := b.each(lineItem)
	for _, it := range steps {
		step := it.Values.Text("step")
		ms, _ := it.Values.Whole("ms")
		b.ran(ms > quietMillis, it, labelled("step", step), "the step was not slow: it took 2 s or less")
		heard := slices.ContainsFunc(lines, func(line RecordItem) bool {
			at, _ := line.Values.Whole("at_ms")
			return line.Values.Text("step") == step && at <= quietMillis
		})
		b.finds(!heard, it, labelled("step", step), "nothing was printed in the first 2 s", 0)
	}
	b.judged(steps)
}

// judgeResolution: no number is shown finer than the meter resolves, the measured rows are the planted sum of what
// was measured, with the remainder's own row they are the total, and an estimate is marked.
func judgeResolution(b *bench) {
	meters := b.all(meterItem)
	rows := b.each(rowItem)
	for _, it := range meters {
		meter := it.Values.Text("meter")
		labels := labelled("meter", meter)
		of := slices.DeleteFunc(slices.Clone(rows), func(row RecordItem) bool { return row.Values.Text("meter") != meter })
		if len(of) == 0 {
			b.missing(rowItem, labels, "")
			continue
		}
		b.meter(it, of, labels)
	}
	b.judged(meters)
}

// meter holds one meter and its rows.
func (b *bench) meter(it RecordItem, rows []RecordItem, labels []RecordLabel) {
	decimals, _ := it.Values.Whole("decimals")
	finer := func(shown string) bool {
		_, part, _ := strings.Cut(shown, ".")
		return int64(len(part)) > decimals
	}
	total := it.Values.Text("total")
	b.finds(finer(total), it, labels, "the total is shown finer than the meter resolves", 0)
	planted := it.Values.Text("measured")
	b.ran(millionths(planted) < millionths(total), it, labels,
		"the planted sum of what was measured is not under the total, so there is nothing to explain")
	// Past every total there is nothing more to add, and no sum of two numbers overflows.
	add := func(sum int64, value string) int64 {
		if sum > millionths(total) {
			return sum
		}
		return sum + millionths(value)
	}
	sum, own, measured := int64(0), int64(0), false
	for _, row := range rows {
		at := append(labelled("meter", it.Values.Text("meter")), labelled("row", row.Values.Text("row"))...)
		value, kind := row.Values.Text("value"), row.Values.Text("kind")
		b.finds(finer(value), row, at, "the row is shown finer than the meter resolves", 0)
		if kind == rowEstimate {
			marked, _ := row.Values.Flag("marked")
			b.finds(!marked, row, at, "an estimate is not marked as one", 0)
			continue
		}
		sum = add(sum, value)
		if kind == rowMeasured {
			measured, own = true, add(own, value)
		}
	}
	b.ran(measured, it, labels, "the meter has no measured row")
	b.finds(measured && sum != millionths(total), it, labels, "the measured rows and the remainder are not the total", 0)
	under := millionths(planted) < millionths(total)
	b.finds(measured && under && own != millionths(planted), it, labels,
		"the measured rows are not the planted sum of what was measured", 0)
}
