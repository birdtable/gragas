package proof

import "slices"

// judgeOriginWrites holds, for each method and route that was written to, that no other origin got through.
func judgeOriginWrites(b *bench) {
	type target struct{ method, route string }
	var order []target
	probes := map[target][]RecordItem{}
	for _, it := range b.each("probe") {
		t := target{it.Values.Text("method"), it.Values.Text("route")}
		if slices.Contains([]string{"GET", "HEAD", "OPTIONS"}, t.method) {
			continue
		}
		if probes[t] == nil {
			order = append(order, t)
		}
		probes[t] = append(probes[t], it)
	}
	all := b.each("probe")
	switch {
	case len(all) == 0:
		b.missing("probe", nil, "")
	case len(order) == 0:
		b.ran(false, all[0], nil, "no write was tried")
	}
	for _, t := range order {
		b.origins([]RecordLabel{{"method", t.method}, {"route", t.route}}, probes[t])
	}
}

func (b *bench) origins(labels []RecordLabel, probes []RecordItem) {
	from := map[string]bool{}
	for _, it := range probes {
		origin, status := it.Values.Text("from"), whole(it, "status")
		from[origin] = true
		if origin == "own" {
			b.ran(status >= 200 && status < 300, it, labels, "the write of its own origin did not succeed")
			continue
		}
		b.finds(status < 400 || status > 499, it, labels, "a write from another origin was not refused", status)
	}
	for _, origin := range []string{"own", "same-site", "other"} {
		if !from[origin] {
			b.missing("probe", labels, "from "+origin)
		}
	}
}

func judgeTwiceDelivered(b *bench) {
	before, hasBefore := b.one("before")
	first, hasFirst := b.one("first")
	second, hasSecond := b.one("second")
	if hasFirst {
		b.ran(whole(first, "taken") == 1, first, nil, "the consumer had not taken the message once")
	}
	if hasSecond {
		b.ran(whole(second, "taken") == 2, second, nil, "the consumer had not taken the message twice")
	}
	if hasBefore && hasFirst {
		b.ran(before.Values.Text("state") != first.Values.Text("state"), first, nil, "the first delivery changed nothing")
	}
	if hasFirst && hasSecond {
		b.ran(first.Values.Text("message") == second.Values.Text("message"), second, nil, "another message the second time")
		b.finds(first.Values.Text("state") != second.Values.Text("state"), second, nil,
			"the second delivery changed the state", 0)
	}
}

func judgeSelection(b *bench) {
	if it, ok := b.one("selection"); ok {
		b.ran(sameSet(it.Values.List("changed"), b.facts.Changed), it, nil, "not what git counts as changed")
		b.selected(it)
	}
	if it, ok := b.one("planted"); ok {
		changed, unplaced := it.Values.List("changed"), it.Values.List("unplaced")
		added := beyond(changed, b.facts.Changed)
		b.ran(len(added) == 1 && len(beyond(b.facts.Changed, changed)) == 0 && slices.Contains(unplaced, added[0]),
			it, nil, "not what git counts and one unplaced path more")
		b.selected(it)
	}
}

// selected holds one answer of a selector: what it could not place makes it choose everything, and it says which.
func (b *bench) selected(it RecordItem) {
	unplaced, all := it.Values.List("unplaced"), it.Values.List("all")
	b.ran(len(beyond(unplaced, it.Values.List("changed"))) == 0, it, nil, "an unplaced path that did not change")
	b.ran(len(all) > 0, it, nil, "no test to choose from")
	if len(unplaced) == 0 {
		return
	}
	b.finds(!sameSet(it.Values.List("chosen"), all), it, nil, "a path is unplaced and not everything was chosen", 0)
	silent := beyond(unplaced, it.Values.List("reasons"))
	b.finds(len(silent) > 0, it, nil, "an unplaced path is not among the reasons", int64(len(silent)))
}

// beyond is what of a is not in b, each once.
func beyond(a, b []string) []string {
	in := make(map[string]bool, len(b))
	for _, s := range b {
		in[s] = true
	}
	var out []string
	for _, s := range a {
		if !in[s] {
			in[s] = true
			out = append(out, s)
		}
	}
	return out
}

func sameSet(a, b []string) bool { return len(beyond(a, b)) == 0 && len(beyond(b, a)) == 0 }
