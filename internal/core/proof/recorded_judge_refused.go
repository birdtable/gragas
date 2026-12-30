package proof

import (
	"slices"
	"strings"
)

// The judges of something refused that must leave no trace: a grant only a person may make, and an event its schema
// does not take. Beside each stands the same thing let through, which shows that the run's reads can see a change.

const (
	actsItem        = "person-only-acts"
	agentGrantItem  = "agent-grant"
	personGrantItem = "person-grant"
	badEventItem    = "bad-event"
	goodEventItem   = "good-event"
)

const (
	eventApplied = "applied"
	eventRefused = "refused"
)

func refusedItems() []itemRow {
	// grant is what both grants hold, and more the keys of one alone.
	grant := func(more map[string]recordKey) map[string]recordKey {
		more["act"], more["exit"] = labelKey(), wholeKey()
		more["permissions_before"], more["permissions_after"] = digestKey(), digestKey()
		more["history_before"], more["history_after"] = textKey(), textKey()
		return more
	}
	word := recordKey{kind: textKind, form: &valueForm{bad: notAWord}}
	event := map[string]recordKey{
		"event": labelKey(), "outcome": wordKey(eventApplied, eventRefused), "rows_before": digestKey(),
		"rows_after": digestKey(), "outbox_before": digestKey(), "outbox_after": digestKey(),
	}
	return []itemRow{
		{actsItem, true, "", "test", map[string]recordKey{"acts": manyKey(1, notALabel)}},
		{agentGrantItem, true, "act", "test", grant(map[string]recordKey{})},
		{personGrantItem, true, "act", "test", grant(map[string]recordKey{
			"who": word, "when": word, "command": word, "reason": word, "lines": manyKey(1, notAWord),
		})},
		{badEventItem, true, "event", "test", event},
		{goodEventItem, true, "event", "test", event},
	}
}

func refusedJudges() []RecordedJudge {
	return []RecordedJudge{
		{"person-only-grant", []string{actsItem, agentGrantItem, personGrantItem}, judgePersonOnlyGrant},
		{"bad-event-rolled-back", []string{badEventItem, goodEventItem}, judgeBadEvent},
	}
}

// judgePersonOnlyGrant: for each act only a person may grant, the agent's grant is refused and leaves the permissions
// and the history as they were, and a person's adds one line to the history that says what was done.
func judgePersonOnlyGrant(b *bench) {
	list, listed := b.one(actsItem)
	pairs := b.groups("act", agentGrantItem, personGrantItem)
	if listed {
		for _, act := range list.Values.List("acts") {
			if !slices.ContainsFunc(pairs, func(g group) bool { return g.labels[0].Text == act }) {
				b.missing(agentGrantItem, labelled("act", act), "")
				b.missing(personGrantItem, labelled("act", act), "")
			}
		}
	}
	var judged []RecordItem
	for _, g := range pairs {
		agent, one := g.items[agentGrantItem]
		person, two := g.items[personGrantItem]
		if one {
			b.agentGrant(agent, g.labels)
		}
		if two && b.personGrant(person, g.labels) && one {
			judged = append(judged, person)
		}
	}
	b.judged(judged)
}

func (b *bench) agentGrant(it RecordItem, labels []RecordLabel) {
	b.finds(whole(it, "exit") == 0, it, labels, "the agent's grant exited 0", 0)
	b.finds(it.Values.Text("permissions_before") != it.Values.Text("permissions_after"), it, labels,
		"the agent's grant changed the permissions", 0)
	before, after, read := b.outputsOf(it, labels, "history_before", "history_after")
	b.finds(read && before != after, it, labels, "the agent's grant changed the history", 0)
}

// personGrant holds a person's grant, and is false where nothing of it can be held.
func (b *bench) personGrant(it RecordItem, labels []RecordLabel) bool {
	if whole(it, "exit") != 0 || it.Values.Text("permissions_before") == it.Values.Text("permissions_after") {
		b.ran(false, it, labels,
			"the person's grant did not exit 0 and change the permissions, so the run could not have seen a change")
		return false
	}
	before, after, read := b.outputsOf(it, labels, "history_before", "history_after")
	if !read {
		return false
	}
	added, kept := strings.CutPrefix(after, before)
	// A last line with no line end is changed by whatever goes on it.
	if kept && before != "" && !strings.HasSuffix(before, "\n") && added != "" {
		added, kept = strings.CutPrefix(added, "\n")
	}
	line := strings.TrimSuffix(added, "\n")
	switch {
	case !kept:
		b.finds(true, it, labels, "the person's grant changed what stood in the history", 0)
	case line == "":
		b.finds(true, it, labels, "the person's grant adds no line to the history", 0)
	case strings.Contains(line, "\n"):
		b.finds(true, it, labels, "the person's grant adds more than one line to the history", 0)
	default:
		left := leftOut(it, line)
		// The words are the run's own, so their count is said and none of them.
		b.finds(left > 0, it, labels, "the new line leaves out what it must hold", left)
	}
	return true
}

// leftOut is how many of the five things a person's grant must write the line does not hold.
func leftOut(it RecordItem, line string) int64 {
	left := int64(0)
	for _, key := range []string{"who", "when", "command", "reason"} {
		if !says(line, it.Values.Text(key)) {
			left++
		}
	}
	if slices.ContainsFunc(it.Values.List("lines"), func(changed string) bool { return !says(line, changed) }) {
		left++
	}
	return left
}

// judgeBadEvent: an event its schema refuses is not applied and leaves the rows and the outbox as they were.
func judgeBadEvent(b *bench) {
	var judged []RecordItem
	for _, g := range b.groups("event", badEventItem, goodEventItem) {
		bad, one := g.items[badEventItem]
		good, two := g.items[goodEventItem]
		if !one || !two {
			continue
		}
		rows := func(it RecordItem) bool { return it.Values.Text("rows_before") != it.Values.Text("rows_after") }
		outbox := func(it RecordItem) bool { return it.Values.Text("outbox_before") != it.Values.Text("outbox_after") }
		b.ran(good.Values.Text("outcome") == eventApplied && rows(good) && outbox(good), good, g.labels,
			"the good event was not applied to the rows and the outbox, so the run could not have seen a change")
		b.finds(bad.Values.Text("outcome") == eventApplied, bad, g.labels, "the bad event was applied", 0)
		b.finds(rows(bad), bad, g.labels, "the bad event changed the rows", 0)
		b.finds(outbox(bad), bad, g.labels, "the bad event changed the outbox", 0)
		judged = append(judged, bad)
	}
	b.judged(judged)
}
