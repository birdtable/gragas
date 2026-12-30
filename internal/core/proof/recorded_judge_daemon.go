package proof

import (
	"slices"
	"strconv"
)

// daemonJudges is the judges of the must rules of a daemon or a service that are shown by a run.
func daemonJudges() []RecordedJudge {
	return []RecordedJudge{
		{"unserved-route", []string{"route-asked", "other-method", "get-wrote"}, judgeUnservedRoute},
		{"believes-nobody", []string{"trust-start"}, judgeBelievesNobody},
		{"revert", []string{"failed-replacement"}, judgeRevert},
		{"orphans", []string{"state-kinds", "orphan"}, judgeOrphans},
		{"provider-number", []string{"provider-asked"}, judgeProviderNumber},
		{"journal-prefix", []string{"journal-lines"}, judgeJournalPrefix},
		{"notify-on-change", []string{"notify-setting", "notify-pass"}, judgeNotify},
		{"keyed-replay", []string{"keyed-routes", "keyed-call"}, judgeKeyedReplay},
		{"old-daemon", []string{"daemon-met"}, judgeOldDaemon},
		{"bus-first", []string{"bus-start"}, judgeBusFirst},
	}
}

// judgeUnservedRoute holds a route the machine cannot serve to be absent and to answer every caller the same 404, a
// method a route does not declare to answer 405 with Allow, and a GET to write no more than its one cache.
func judgeUnservedRoute(b *bench) {
	asked, methods, gets := b.all("route-asked"), b.all("other-method"), b.all("get-wrote")
	b.unserved(asked)
	for _, it := range methods {
		method := it.Values.Text("method")
		labels := []RecordLabel{{"route", it.Values.Text("route")}, {"method", method}}
		allow := it.Values.List("allow")
		b.finds(whole(it, "status") != 405, it, labels, "a method not declared is not answered 405", whole(it, "status"))
		b.finds(len(allow) == 0, it, labels, "a method not declared is answered without Allow", 0)
		b.finds(slices.Contains(allow, method), it, labels, "Allow names the method that is not declared", 0)
	}
	for _, it := range gets {
		cache := it.Values.Text("cache")
		other := slices.DeleteFunc(slices.Clone(it.Values.List("wrote")), func(s string) bool { return cache != "" && s == cache })
		b.finds(len(other) > 0, it, labelled("route", it.Values.Text("route")),
			"a GET writes more than the cache it declares", int64(len(other)))
	}
	b.judged(asked)
	b.judged(methods)
	b.judged(gets)
}

func (b *bench) unserved(asked []RecordItem) {
	var routes []string
	at := map[string][]RecordItem{}
	for _, it := range asked {
		if yes(it, "served") {
			continue
		}
		route := it.Values.Text("route")
		if at[route] == nil {
			routes = append(routes, route)
		}
		at[route] = append(at[route], it)
	}
	if len(asked) > 0 && len(routes) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no route that is not served was asked for", Item: "route-asked"})
	}
	for _, route := range routes {
		first := at[route][0]
		if len(at[route]) < 2 {
			b.missing("route-asked", labelled("route", route), "from a second caller")
		}
		for _, it := range at[route] {
			labels := []RecordLabel{{"route", route}, {"caller", it.Values.Text("caller")}}
			b.finds(yes(it, "listed"), it, labels, "a route that is not served is listed", 0)
			b.finds(whole(it, "status") != 404, it, labels, "a route that is not served is not answered 404", whole(it, "status"))
			b.finds(whole(it, "status") != whole(first, "status") || it.Values.Text("reason") != first.Values.Text("reason"),
				it, labels, "two callers are answered differently of a route that is not served", 0)
		}
	}
}

// judgeBelievesNobody holds a daemon whose trust setting is missing or unknown to listen nowhere, to believe nobody
// and to have doctor name the setting.
func judgeBelievesNobody(b *bench) {
	starts := b.all("trust-start")
	var settings []string
	given := map[string]map[string]bool{}
	for _, it := range starts {
		setting, how := it.Values.Text("setting"), it.Values.Text("given")
		if given[setting] == nil {
			settings, given[setting] = append(settings, setting), map[string]bool{}
		}
		given[setting][how] = true
		labels := []RecordLabel{{"setting", setting}, {"given", how}}
		listeners, believed := whole(it, "listeners"), whole(it, "believed")
		if how == "set" {
			b.ran(listeners > 0 && believed > 0, it, labels,
				"a start with the setting has no listener or believes nobody, so the others show nothing")
			continue
		}
		b.finds(listeners > 0, it, labels, "a daemon without a setting it knows listens", listeners)
		b.finds(believed > 0, it, labels, "a daemon without a setting it knows believes somebody", believed)
		b.finds(!yes(it, "doctor_names"), it, labels, "doctor does not name the setting", 0)
	}
	for _, setting := range settings {
		for _, how := range trustGiven() {
			if !given[setting][how] {
				b.missing("trust-start", labelled("setting", setting), how)
			}
		}
	}
	b.judged(starts)
}

// judgeRevert holds a replacement that fails to leave the previous one running within the window.
func judgeRevert(b *bench) {
	all := b.all("failed-replacement")
	for _, it := range all {
		previous := it.Values.Text("previous")
		labels := labelled("tried", it.Values.Text("tried"))
		window, took := whole(it, "window_ms"), whole(it, "took_ms")
		b.ran(it.Values.Text("tried") != previous, it, labels, "what was tried is what ran before, so nothing was replaced")
		b.finds(it.Values.Text("running") != previous, it, labels, "what ran before is not running again", 0)
		b.finds(window == 0, it, labels, "no window is set for the revert", 0)
		b.finds(window > 0 && took > window, it, labels, "the revert took longer than its window", took)
	}
	b.judged(all)
}

// ruleStateKinds is the kinds of state the rule names.
func ruleStateKinds() []string { return []string{"lock", "unit", "id", "socket", "temp"} }

// judgeOrphans holds what nobody owns to be gone after a sweep, and what somebody owns to be still there.
func judgeOrphans(b *bench) {
	list, ok := b.one("state-kinds")
	orphans := b.all("orphan")
	owned, loose := 0, map[string]bool{}
	for _, it := range orphans {
		kind := it.Values.Text("kind")
		labels := []RecordLabel{{"kind", kind}, {"id", it.Values.Text("id")}}
		b.ran(yes(it, "before"), it, labels, "an orphan that was not there before the sweep")
		if yes(it, "owned") {
			owned++
			b.finds(!yes(it, "after"), it, labels, "what somebody owns is swept away", 0)
			continue
		}
		loose[kind] = true
		b.finds(yes(it, "after"), it, labels, "what nobody owns is still there", 0)
	}
	b.judged(orphans)
	if !ok {
		return
	}
	kinds := list.Values.List("kinds")
	if len(kinds) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no kind", Item: list.Name, Line: list.Line})
	}
	for _, it := range orphans {
		kind := it.Values.Text("kind")
		b.ran(slices.Contains(kinds, kind), it, labelled("kind", kind), "a kind the list does not name")
	}
	for _, kind := range kinds {
		if !loose[kind] {
			b.missing("orphan", labelled("kind", kind), "one nobody owns")
		}
	}
	if len(orphans) > 0 && owned == 0 {
		b.missing("orphan", nil, "one somebody owns")
	}
	for _, kind := range beyond(ruleStateKinds(), kinds) {
		b.verdict.Uncompared = append(b.verdict.Uncompared,
			RecordPart{Why: "a kind of the rule is not listed", Item: list.Name, Labels: labelled("kind", kind)})
	}
}

// judgeProviderNumber holds a reader of a provider whose number is another to draw nothing of it, to name the older
// side and, in doctor, to give the deploy line.
func judgeProviderNumber(b *bench) {
	all := b.all("provider-asked")
	mismatched := map[string]bool{}
	for _, it := range all {
		at, mine, theirs := it.Values.Text("at"), whole(it, "mine"), whole(it, "theirs")
		if mine == theirs {
			continue
		}
		mismatched[at] = true
		older := "provider"
		if mine < theirs {
			older = "reader"
		}
		labels := []RecordLabel{{"at", at}, {"mine", strconv.FormatInt(mine, 10)}, {"theirs", strconv.FormatInt(theirs, 10)}}
		b.finds(whole(it, "drawn") > 0, it, labels, "something of the provider is drawn on a mismatch", whole(it, "drawn"))
		b.finds(it.Values.Text("names") != older, it, labels, "the older side is not the one named to update", 0)
		b.finds(at == "doctor" && !yes(it, "deploy_line"), it, labels, "doctor gives no deploy line", 0)
	}
	for _, at := range []string{"setup", "doctor"} {
		if len(all) > 0 && !mismatched[at] {
			b.missing("provider-asked", labelled("at", at), "with another number")
		}
	}
	b.judged(all)
}

// judgeJournalPrefix holds every line to carry its priority where the output is the journal's, and none where not.
func judgeJournalPrefix(b *bench) {
	all := b.all("journal-lines")
	seen := map[bool]bool{}
	for _, it := range all {
		set, lines, prefixed := yes(it, "stream_set"), whole(it, "lines"), whole(it, "prefixed")
		labels := labelled("stream_set", strconv.FormatBool(set))
		b.ran(prefixed <= lines, it, labels, "more lines are prefixed than were written")
		b.finds(set && prefixed < lines, it, labels, "a line to the journal has no priority prefix", lines-prefixed)
		b.finds(!set && prefixed > 0, it, labels, "a line that does not go to the journal has a priority prefix", prefixed)
		seen[set] = seen[set] || lines > 0
	}
	for _, set := range []bool{true, false} {
		if len(all) > 0 && !seen[set] {
			b.missing("journal-lines", labelled("stream_set", strconv.FormatBool(set)), "with a line")
		}
	}
	b.judged(all)
}

// notifyCases is what the passes have to hold, each by its name in the answer.
func notifyCases() []string {
	return []string{
		"a pass with no earlier state", "a pass with no change", "a good change in quiet hours",
		"a bad change in quiet hours", "a change after the limit is used up", "a change that was sent",
	}
}

// judgeNotify holds a notification to be sent for a change alone, in quiet hours for a bad one alone, no more often
// than the limit and by no timer of its own.
func judgeNotify(b *bench) {
	setting, ok := b.one("notify-setting")
	passes := b.all("notify-pass")
	b.judged(passes)
	if !ok {
		return
	}
	limit := whole(setting, "limit")
	b.ran(limit > 0, setting, nil, "the limit is 0, so nothing may be sent")
	b.finds(whole(setting, "new_timers") > 0, setting, nil, "a timer of its own is set up", whole(setting, "new_timers"))
	sent := map[[3]string]int64{}
	seen := map[string]bool{}
	for _, it := range passes {
		of := [3]string{it.Values.Text("subject"), it.Values.Text("event"), it.Values.Text("day")}
		labels := []RecordLabel{{"subject", of[0]}, {"event", of[1]}, {"day", of[2]}}
		before := it.Values.Text("before")
		_, known := it.Values["before"]
		changed := known && before != it.Values.Text("now")
		bad, quiet, n := yes(it, "bad"), yes(it, "quiet"), whole(it, "sent")
		room := sent[of] < limit
		b.finds(n > 0 && !changed, it, labels, "something is sent where no change is known", n)
		b.finds(n > 0 && quiet && !bad, it, labels, "something good is sent in quiet hours", n)
		b.finds(n > 0 && sent[of]+n > limit, it, labels, "more is sent than the limit", sent[of]+n)
		b.finds(n == 0 && changed && quiet && bad && room, it, labels,
			"a bad change in quiet hours is not sent though the limit has room", 0)
		sent[of] += n
		for name, holds := range map[string]bool{
			"a pass with no earlier state": !known, "a pass with no change": known && !changed,
			"a good change in quiet hours": changed && quiet && !bad, "a bad change in quiet hours": changed && quiet && bad,
			"a change after the limit is used up": changed && !room, "a change that was sent": changed && n > 0,
		} {
			seen[name] = seen[name] || holds
		}
	}
	for _, name := range notifyCases() {
		if len(passes) > 0 && !seen[name] {
			b.missing("notify-pass", nil, name)
		}
	}
}

// keyed is what the calls under one route and key showed.
type keyed struct {
	first         RecordItem
	repeat, other bool
}

// judgeKeyedReplay holds a call made again under its key to answer and leave the same, and another request under the
// same key to be refused as a conflict and to leave the state.
func judgeKeyedReplay(b *bench) {
	list, ok := b.one("keyed-routes")
	calls := b.all("keyed-call")
	b.judged(calls)
	under := map[[2]string]*keyed{}
	var keys [][2]string
	for _, it := range calls {
		of := [2]string{it.Values.Text("route"), it.Values.Text("key")}
		k := under[of]
		if k == nil {
			under[of], keys = &keyed{first: it}, append(keys, of)
			continue
		}
		labels := []RecordLabel{{"route", of[0]}, {"key", of[1]}}
		moved := it.Values.Text("state") != k.first.Values.Text("state")
		if it.Values.Text("request") == k.first.Values.Text("request") {
			k.repeat = true
			b.finds(it.Values.Text("outcome") != k.first.Values.Text("outcome"), it, labels,
				"a call made again has another outcome", 0)
			b.finds(moved, it, labels, "a call made again leaves another state", 0)
			b.finds(yes(it, "conflict"), it, labels, "a call made again is refused as a conflict", 0)
			continue
		}
		k.other = true
		b.finds(!yes(it, "conflict"), it, labels, "another request under a used key is not refused as a conflict", 0)
		b.finds(moved, it, labels, "another request under a used key changes the state", 0)
	}
	if !ok {
		return
	}
	routes := list.Values.List("routes")
	if len(routes) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no route", Item: list.Name, Line: list.Line})
	}
	for _, it := range calls {
		route := it.Values.Text("route")
		b.ran(slices.Contains(routes, route), it, labelled("route", route), "a route the list does not name")
	}
	for _, route := range routes {
		whole := slices.ContainsFunc(keys, func(of [2]string) bool { return of[0] == route && under[of].repeat && under[of].other })
		if !whole {
			b.missing("keyed-call", labelled("route", route), "a call, a repeat and another request under one key")
		}
	}
}

// judgeOldDaemon holds a command that meets a daemon of another version to say so, replace it or refuse it, and one
// that meets its own version to do none of these.
func judgeOldDaemon(b *bench) {
	all := b.all("daemon-met")
	var other, same bool
	for _, it := range all {
		daemon, command, noticed := it.Values.Text("daemon"), it.Values.Text("command"), it.Values.Text("noticed")
		labels := []RecordLabel{{"daemon", daemon}, {"command", command}}
		b.ran(yes(it, "running"), it, labels, "the daemon was not running when the command started")
		if daemon == command {
			same = true
			b.finds(noticed != "nothing", it, labels, "a daemon of the same version is not taken for the command's own", 0)
			continue
		}
		other = true
		b.finds(noticed == "nothing", it, labels, "a daemon of another version is taken for the command's own", 0)
	}
	if len(all) > 0 && !other {
		b.missing("daemon-met", nil, "a daemon with another version")
	}
	if len(all) > 0 && !same {
		b.missing("daemon-met", nil, "a daemon with the same version")
	}
	b.judged(all)
}

// judgeBusFirst holds a service to publish nothing while its bus is absent.
func judgeBusFirst(b *bench) {
	all := b.all("bus-start")
	seen := map[string]bool{}
	for _, it := range all {
		bus := it.Values.Text("bus")
		labels := labelled("bus", bus)
		publishes, absent := whole(it, "publishes"), whole(it, "absent_publishes")
		seen[bus] = true
		b.ran(whole(it, "pending") > 0, it, labels, "no row waits to be published, so nothing had to be")
		b.ran(absent <= publishes, it, labels, "more publishes are made without the bus than were made")
		b.ran(bus != "present" || publishes > 0, it, labels,
			"a start with the bus publishes nothing, so the other shows nothing")
		b.finds(absent > 0, it, labels, "a publish is made while the bus is absent", absent)
	}
	for _, bus := range []string{"missing", "present"} {
		if len(all) > 0 && !seen[bus] {
			b.missing("bus-start", nil, "a start with the bus "+bus)
		}
	}
	b.judged(all)
}
