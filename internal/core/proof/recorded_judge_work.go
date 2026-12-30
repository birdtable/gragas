package proof

import "slices"

// workJudges is the judges of how work is given out, reviewed and shared.
func workJudges() []RecordedJudge {
	return []RecordedJudge{
		{"guards-applied", []string{"guard", "managed", "mode"}, judgeGuardsApplied},
		{"reaches-named", []string{"traced"}, judgeReachesNamed},
		{"areas-reviewed", []string{"area", "review"}, judgeAreasReviewed},
		{"anchors-resolved", []string{"anchor", "blockers"}, judgeAnchorsResolved},
		{"fault-planted", []string{"fault"}, judgeFaultPlanted},
		{"copies-fall", []string{"step"}, judgeCopiesFall},
		{"moved-gated", []string{"moved", "review", "check"}, judgeMovedGated},
		{"old-way-blocked", []string{"consumer"}, judgeOldWayBlocked},
		{"tagged-together", []string{"member"}, judgeTaggedTogether},
	}
}

// needed is every item of a name; a record with none of it is a fault, said as why.
func (b *bench) needed(name, why string) []RecordItem {
	all := b.each(name)
	if len(all) == 0 {
		b.absent(name, why)
	}
	return all
}

// told is whether the item holds the flag and it is v: one that is left out is neither.
func told(it RecordItem, key string, v bool) bool {
	got, ok := it.Values.Flag(key)
	return ok && got == v
}

// judgeGuardsApplied holds a machine to each part of the guard set, to the managed file its template gives, and to a
// permission mode somebody decided.
func judgeGuardsApplied(b *bench) {
	for _, it := range b.needed("guard", "the run shows no part of the set of guards") {
		b.finds(!yes(it, "applied"), it, labelled("part", it.Values.Text("part")), "a part of the set is not applied", 0)
	}
	for _, it := range b.needed("managed", "the run shows no managed file") {
		b.finds(it.Values.Text("template") != it.Values.Text("found"), it, nil, "the managed file differs from its template", 0)
	}
	for _, it := range b.needed("mode", "the run shows no permission mode") {
		b.finds(!yes(it, "decided"), it, nil, "no decision holds the permission mode", 0)
	}
}

// judgeReachesNamed holds each reach outside the task's own tree to a permission its ticket names, over a trace that
// saw the work write.
func judgeReachesNamed(b *bench) {
	for _, it := range b.needed("traced", "no write was traced") {
		if whole(it, "writes") == 0 {
			b.say(RecordPart{Answer: RecordNotChecked, Why: "the trace saw no write", Item: it.Name, Line: it.Line})
		}
	}
	for _, it := range b.each("reaches") {
		b.finds(!yes(it, "named"), it, labelled("what", it.Values.Text("what")), "a reach outside that the ticket does not name", 0)
	}
}

// judgeAreasReviewed holds each area a land touches to a review of this very commit that passed, by a fresh session, and
// each protected one to a review of another model family among its own.
func judgeAreasReviewed(b *bench) {
	reviews := b.each("review")
	held := valuesIn(reviews, "areas")
	apart := valuesIn(slices.DeleteFunc(slices.Clone(reviews), func(it RecordItem) bool { return !told(it, "same_family", false) }), "areas")
	for _, it := range b.needed("area", "the land names no area it touches") {
		name := it.Values.Text("name")
		b.finds(!slices.Contains(held, name), it, labelled("name", name), "an area that no review holds", 0)
		b.finds(yes(it, "protected") && slices.Contains(held, name) && !slices.Contains(apart, name), it, labelled("name", name),
			"a protected area has no review that is shown to be of another model family", 0)
	}
	for _, it := range reviews {
		by := labelled("by", it.Values.Text("by"))
		counts := it.Values.Text("counts")
		b.finds(it.Values.Text("head") != b.record.Commit, it, by, "a review of another commit", 0)
		b.finds(it.Values.Text("word") != "pass", it, by, "the word of a review is not a pass", 0)
		b.finds(!told(it, "same_session", false), it, by, "a review that is not shown to be of a fresh session", 0)
		b.finds(counts == "", it, by, "a review does not say how its count compares", 0)
		b.finds(counts == "differ" && !yes(it, "finding"), it, by, "a count that differs was not made a finding", 0)
	}
}

// valuesIn is every text the lists under key hold.
func valuesIn(items []RecordItem, key string) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.Values.List(key)...)
	}
	return out
}

// judgeAnchorsResolved holds a ticket to names that are there at its base or are marked as new, one of the two, and to
// nothing open that blocks it.
func judgeAnchorsResolved(b *bench) {
	for _, it := range b.needed("anchor", "the ticket names no anchor") {
		kind := labelled("kind", it.Values.Text("kind"))
		b.finds(!yes(it, "resolved") && !yes(it, "new"), it, kind, "an anchor that does not resolve", 0)
		b.finds(yes(it, "resolved") && yes(it, "new"), it, kind, "an anchor marked as new is there already", 0)
	}
	for _, it := range b.needed("blockers", "the run does not show that no open decision blocks the ticket") {
		b.finds(whole(it, "open") > 0, it, nil, "what blocks the ticket is still open", whole(it, "open"))
	}
}

// judgeFaultPlanted holds each fault a person found to a check that fails with the fault planted.
func judgeFaultPlanted(b *bench) {
	for _, it := range b.needed("fault", "the run names no fault") {
		check := it.Values.Text("check")
		b.finds(check == "", it, nil, "a fault has no check", 0)
		b.finds(it.Values.Text("with_plant") != "fail", it, labelled("check", check), "a check did not fail with the fault planted", 0)
	}
}

// judgeCopiesFall holds the copies of each step to its ratchet, and a step of two repositories to the shared module.
func judgeCopiesFall(b *bench) {
	for _, it := range b.needed("step", "the census names no step") {
		name, copies := labelled("name", it.Values.Text("name")), whole(it, "copies")
		b.finds(copies > whole(it, "ratchet"), it, name, "a step has more copies than its ratchet allows", copies)
		b.finds(whole(it, "repositories") > 1 && !yes(it, "shared"), it, name,
			"a step of more than one repository is not in the shared module", whole(it, "repositories"))
	}
}

// judgeMovedGated holds a move of main to a review and to the commit the checks ran on, after the last of them ended,
// none of them red and one on the whole tree passed.
func judgeMovedGated(b *bench) {
	gated := b.gatedAt()
	for _, it := range b.needed("moved", "the land does not say where main moved") {
		b.finds(it.Values.Text("at") < gated, it, nil, "main moved before the last check ended", 0)
		b.finds(it.Values.Text("to") != b.record.Commit, it, nil, "main moved to another commit than the checks ran on", 0)
	}
	b.needed("review", "main moved with no review")
}

// judgeOldWayBlocked holds each consumer that still takes the old way to a check that no longer passes, from the day
// after the deadline of its migration. A check that was cut off shows no block, so it is not judged.
func judgeOldWayBlocked(b *bench) {
	today, ok := b.began()
	if !ok {
		return
	}
	for _, it := range b.needed("consumer", "the run names no consumer") {
		deadline, _ := dayOf(it, "deadline")
		migration := labelled("migration", it.Values.Text("migration"))
		late := today.After(deadline) && yes(it, "old")
		b.finds(late && passed(it), it, migration, "a consumer passes on the old way after its deadline", 0)
		if late && it.Values.Text("result") == "cancelled" {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "the check of a consumer on the old way was cut off", Item: it.Name, Line: it.Line, Labels: migration,
			})
		}
	}
}

// judgeTaggedTogether holds the modules of one group to one tag.
func judgeTaggedTogether(b *bench) {
	tags := map[string]string{}
	for _, it := range b.needed("member", "the release names no module it tagged") {
		group, tag := it.Values.Text("group"), it.Values.Text("tag")
		first, seen := tags[group]
		if !seen {
			tags[group] = tag
		}
		b.finds(seen && tag != first, it, labelled("group", group), "a module of the group has another tag", 0)
	}
}
