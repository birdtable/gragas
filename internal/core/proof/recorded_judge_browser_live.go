package proof

import (
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
)

// liveJudges is the judges of the rules of a view that updates by itself.
func liveJudges() []RecordedJudge {
	return []RecordedJudge{
		{"stream-fallback", []string{"live-list", "stream-look"}, judgeStreamFallback},
		{"reconnect", []string{"live-list", "reconnect-try", "hidden-look"}, judgeReconnect},
		{"keeps-place", []string{"live-list", "update-look"}, judgeKeepsPlace},
		{"place-in-url", []string{"place-list", "place-look"}, judgePlaceInURL},
		{"search-live", []string{"search-list", "search-look"}, judgeSearchLive},
		{"region-states", []string{"region-list", "region-look"}, judgeRegionStates},
		{"missing-field", []string{"field-list", "field-dropped"}, judgeMissingField},
		{"request-budget", []string{"page-list", "request-count"}, judgeRequestBudget},
		{"write-undone", []string{"write-list", "write-failed"}, judgeWriteUndone},
		{"dirty-leave", []string{"form-list", "leave-probe"}, judgeDirtyLeave},
	}
}

// liveViews is the items of each name, held to the run's list of its live views: a view the list does not name is
// refused, and each listed view that has no item of a name is said.
func (b *bench) liveViews(names ...string) [][]RecordItem {
	out := make([][]RecordItem, len(names))
	for i, name := range names {
		out[i] = b.each(name)
	}
	list, ok := b.one("live-list")
	if !ok {
		return out
	}
	views := list.Values.List("views")
	if len(views) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no view", Item: list.Name, Line: list.Line})
	}
	for i, name := range names {
		b.viewItems(views, out[i], name)
	}
	return out
}

// judgeStreamFallback holds each live view to take no value from a message's body, to heal a missed message by one
// read, and to poll once the connection drops and where the stream never opens.
func judgeStreamFallback(b *bench) {
	looks := b.liveViews("stream-look")[0]
	for _, it := range looks {
		labels := labelled("view", it.Values.Text("view"))
		b.finds(!yes(it, "body_ignored"), it, labels, "a value is taken from a message's body", 0)
		reads := whole(it, "reads_after_missed")
		b.finds(reads != 1, it, labels, "a missed message is not healed by one read", reads)
		b.finds(whole(it, "polls_after_drop") == 0, it, labels, "the view does not poll after the connection drops", 0)
		b.finds(whole(it, "polls_never_open") == 0, it, labels, "the view does not poll where the stream never opens", 0)
	}
	b.judged(looks)
}

// waits is the waits of one view's clients, by the client and the attempt.
type waits map[int64]map[int64]int64

// judgeReconnect holds each live view to wait no longer than the project allows before it connects again, its clients
// not to wait alike, and a hidden page to send no request.
func judgeReconnect(b *bench) {
	held := b.liveViews("reconnect-try", "hidden-look")
	tries, hidden := held[0], held[1]
	longest := b.facts.LongestWaitMillis
	if longest <= 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the project names no longest_wait_millis", Item: "reconnect-try"})
	}
	of := map[string]waits{}
	var views []string
	for _, it := range tries {
		view, client, attempt := it.Values.Text("view"), whole(it, "client"), whole(it, "attempt")
		labels := []RecordLabel{
			{"view", view}, {"client", strconv.FormatInt(client, 10)}, {"attempt", strconv.FormatInt(attempt, 10)},
		}
		wait := whole(it, "wait_millis")
		b.finds(longest > 0 && wait > longest, it, labels, "a wait is longer than the project allows", wait)
		if of[view] == nil {
			views, of[view] = append(views, view), waits{}
		}
		if of[view][client] == nil {
			of[view][client] = map[int64]int64{}
		}
		_, again := of[view][client][attempt]
		b.ran(!again, it, labels, "a second item of one attempt")
		of[view][client][attempt] = wait
	}
	for _, view := range views {
		b.apart(view, of[view])
	}
	for _, it := range hidden {
		labels := labelled("view", it.Values.Text("view"))
		b.ran(whole(it, "hidden_millis") > 0, it, labels, "the page was hidden for no time")
		seen := whole(it, "seen_hidden")
		b.finds(seen > 0, it, labels, "a request is sent while the page is hidden", seen)
		if whole(it, "seen_visible") == 0 {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "no request was seen while the page was visible", Item: it.Name,
				Line: it.Line, Labels: labels,
			})
		}
	}
	b.judged(tries)
	b.judged(hidden)
}

// apart finds two clients of a view that wait alike at every attempt both made. Under two clients, or under two
// attempts of each, the run does not show it.
func (b *bench) apart(view string, of waits) {
	say := func(answer RecordAnswer, why string) {
		b.say(RecordPart{Answer: answer, Why: why, Item: "reconnect-try", Labels: labelled("view", view)})
	}
	var clients []int64
	for client := range of {
		clients = append(clients, client)
	}
	slices.Sort(clients)
	short := false
	if len(clients) < 2 {
		say(RecordNotChecked, "fewer than two clients connected again")
		return
	}
	for i, one := range clients {
		for _, other := range clients[i+1:] {
			both, alike := 0, true
			for attempt, wait := range of[one] {
				if theirs, ok := of[other][attempt]; ok {
					both++
					alike = alike && wait == theirs
				}
			}
			switch {
			case both < 2:
				short = true
			case alike:
				say(RecordFinding, "two clients wait alike at every attempt")
				return
			}
		}
	}
	if short {
		say(RecordNotChecked, "two clients made fewer than two attempts alike in number")
	}
}

// judgeKeepsPlace holds each live view to keep the reader's place when it updates: the scroll, the focus, an open
// detail and typed text.
func judgeKeepsPlace(b *bench) {
	looks := b.liveViews("update-look")[0]
	for _, it := range looks {
		labels := labelled("view", it.Values.Text("view"))
		if !yes(it, "changed") {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "the view did not change, so nothing shows what an update keeps",
				Item: it.Name, Line: it.Line, Labels: labels,
			})
			continue
		}
		for _, place := range []struct{ key, why string }{
			{"scroll_kept", "an update loses the scroll"}, {"focus_kept", "an update loses the focus"},
			{"detail_kept", "an update closes an open detail"}, {"text_kept", "an update loses typed text"},
		} {
			kept, there := it.Values.Flag(place.key)
			b.finds(there && !kept, it, labels, place.why, 0)
		}
	}
	b.judged(looks)
}

// listing is a list of the run and the items that are held to it, one or more for each thing it names.
type listing struct {
	list, key, item, label string
	// of is what an item is of, as the list writes it.
	of                 func(RecordItem) string
	nothing, notListed string
}

// heldTo is the items of l, held to its list: an item of a thing the list does not name is refused, and each listed
// thing with no item is said, as is a list that names none.
func (b *bench) heldTo(l listing) []RecordItem {
	items := b.each(l.item)
	list, ok := b.one(l.list)
	if !ok {
		return items
	}
	named := list.Values.List(l.key)
	if len(named) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: l.nothing, Item: list.Name, Line: list.Line})
	}
	held := make([]string, len(items))
	for i, it := range items {
		held[i] = l.of(it)
		b.ran(slices.Contains(named, held[i]), it, labelled(l.label, held[i]), l.notListed)
	}
	for _, thing := range beyond(named, held) {
		b.missing(l.item, labelled(l.label, thing), "")
	}
	return items
}

// judgePlaceInURL holds each listed tab, filter and open detail to be there after a reload, and Back to close an open
// detail without leaving the app.
func judgePlaceInURL(b *bench) {
	place := func(it RecordItem) string { return it.Values.Text("page") + ":" + it.Values.Text("part") }
	looks := b.heldTo(listing{
		"place-list", "places", "place-look", "place", place, "the list names no place", "a place the list does not name",
	})
	for _, it := range looks {
		labels := labelled("place", place(it))
		b.finds(!yes(it, "same_after_reload"), it, labels, "a reload does not show the same place", 0)
		// Only an open detail is a sheet: a changed tab or filter need not be a step of the history.
		if it.Values.Text("part") == "detail" {
			back := it.Values.Text("back")
			b.finds(back == "left", it, labels, "Back leaves the app with a sheet open", 0)
			b.finds(back == "unchanged", it, labels, "Back does not close an open sheet", 0)
		}
	}
	b.judged(looks)
}

// judgeSearchLive holds each listed search to act without a button, to say how many match, to be cleared and to be
// there after a reload.
func judgeSearchLive(b *bench) {
	search := func(it RecordItem) string { return it.Values.Text("search") }
	looks := b.heldTo(listing{
		"search-list", "searches", "search-look", "search", search, "the list names no search",
		"a search the list does not name",
	})
	for _, it := range looks {
		labels := labelled("search", search(it))
		b.finds(!yes(it, "without_button"), it, labels, "a search needs a button", 0)
		counted := yes(it, "counted")
		b.finds(!counted, it, labels, "a search does not say how many match", 0)
		b.finds(counted && !yes(it, "count_right"), it, labels, "a search says a wrong count", 0)
		b.finds(!yes(it, "cleared"), it, labels, "a search cannot be cleared", 0)
		b.finds(!yes(it, "same_after_reload"), it, labels, "a search is lost on a reload", 0)
	}
	b.judged(looks)
}

// region is a region of a page. Both names are the run's, so they are never joined into one.
type region struct{ page, name string }

// drawnState is one state of a region that a look drew.
type drawnState struct {
	region
	state string
}

// judgeRegionStates holds each page to hold the regions it declares, and each region to draw each of its six states.
func judgeRegionStates(b *bench) {
	var regions []region
	pages := b.each("region-list")
	if len(pages) == 0 {
		b.missing("region-list", nil, "")
	}
	for _, it := range pages {
		page, declared := it.Values.Text("page"), it.Values.List("regions")
		found := slices.Clone(it.Values.List("elements"))
		slices.Sort(found)
		sorted := slices.Clone(declared)
		slices.Sort(sorted)
		b.finds(!slices.Equal(sorted, found), it, labelled("page", page),
			"the regions listed and the regions on the page differ", 0)
		if len(declared) == 0 {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "no region is listed", Item: it.Name, Line: it.Line,
				Labels: labelled("page", page),
			})
		}
		for _, name := range declared {
			regions = append(regions, region{page, name})
		}
	}
	looks := b.each("region-look")
	drawn := map[drawnState]bool{}
	for _, it := range looks {
		of, state := region{it.Values.Text("page"), it.Values.Text("region")}, it.Values.Text("state")
		labels := []RecordLabel{{"page", of.page}, {"region", of.name}, {"state", state}}
		b.ran(len(pages) == 0 || slices.Contains(regions, of), it, labels, "a region the list does not name")
		drawn[drawnState{of, state}] = true
		b.regionLook(it, state, labels)
	}
	// With no look at all the needed item is missing, which is said already.
	if len(looks) == 0 {
		b.missing("region-look", nil, "")
		regions = nil
	}
	for _, of := range regions {
		for _, state := range []string{"ready", "loading", "empty", "error", "stale", "disconnected"} {
			if !drawn[drawnState{of, state}] {
				b.say(RecordPart{
					Answer: RecordFinding, Why: "a state of a region is not shown", Item: "region-look",
					Labels: []RecordLabel{{"page", of.page}, {"region", of.name}, {"state", state}},
				})
			}
		}
	}
	b.judged(pages)
	b.judged(looks)
}

// regionLook holds one drawn state of a region to what that state has to show.
func (b *bench) regionLook(it RecordItem, state string, labels []RecordLabel) {
	if !yes(it, "drawn") {
		b.finds(true, it, labels, "a state of a region is not drawn", 0)
		return
	}
	b.finds(state != "ready" && !yes(it, "shared"), it, labels, "a state is not drawn by the shared part", 0)
	switch state {
	case "loading":
		b.finds(!yes(it, "busy"), it, labels, "a loading region is not marked busy", 0)
		moved := whole(it, "moved_px")
		b.finds(moved > 0, it, labels, "a loading region moves", moved)
		b.finds(!yes(it, "wait_said"), it, labels, "a load past 10 seconds does not say what it waits for", 0)
	case "empty":
		b.finds(!yes(it, "text"), it, labels, "an empty region does not say what is missing", 0)
		b.finds(!yes(it, "action"), it, labels, "an empty region has no action", 0)
	case "error":
		b.finds(!yes(it, "action"), it, labels, "a failed region has no Retry", 0)
	case "stale":
		b.finds(!yes(it, "age"), it, labels, "a stale region does not show its age", 0)
	case "disconnected":
		b.finds(!yes(it, "status"), it, labels, "a disconnected region has no status region", 0)
	}
}

// judgeMissingField holds the page to show a dash or an error where the server left a field of the contract out.
func judgeMissingField(b *bench) {
	field := func(it RecordItem) string { return it.Values.Text("field") }
	dropped := b.heldTo(listing{
		"field-list", "fields", "field-dropped", "field", field, "the list names no field",
		"a field the list does not name",
	})
	for _, it := range dropped {
		labels := labelled("field", field(it))
		b.finds(yes(it, "threw"), it, labels, "the page throws where a field is left out", 0)
		drawn := it.Values.Text("drawn")
		b.finds(drawn == "value", it, labels, "a value is drawn for a field that was left out", 0)
		b.finds(drawn == "blank", it, labels, "nothing is drawn for a field that was left out", 0)
	}
	b.judged(dropped)
}

// judgeRequestBudget holds each listed page to its budget of requests, and to fetch nothing unseen or still fresh.
// Each budget the project names is held to a count, whatever pages the run lists.
func judgeRequestBudget(b *bench) {
	page := func(it RecordItem) string { return it.Values.Text("page") }
	counts := b.heldTo(listing{
		"page-list", "pages", "request-count", "page", page, "the list names no page", "a page the list does not name",
	})
	for _, it := range counts {
		span := it.Values.Text("span")
		labels := []RecordLabel{{"page", page(it)}, {"span", span}}
		unsaid := func(why string) {
			b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: it.Name, Line: it.Line, Labels: labels})
		}
		requests := whole(it, "requests")
		at := slices.IndexFunc(b.facts.RequestBudgets, func(r model.RequestBudget) bool {
			return r.Page == page(it) && r.Span == span
		})
		if at < 0 {
			unsaid("the project names no request_budgets row for this page and span")
		} else {
			b.finds(requests > b.facts.RequestBudgets[at].Requests, it, labels, "a page sends more requests than its budget", requests)
		}
		if span == "load" && requests == 0 {
			unsaid("no request was counted on the load")
		}
		unseen, again := whole(it, "unseen"), whole(it, "refetched_fresh")
		b.finds(unseen > 0, it, labels, "data the user cannot see is fetched", unseen)
		b.finds(again > 0, it, labels, "data that is still fresh is fetched again", again)
	}
	for _, budget := range b.facts.RequestBudgets {
		if !slices.ContainsFunc(counts, func(it RecordItem) bool {
			return page(it) == budget.Page && it.Values.Text("span") == budget.Span
		}) {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "a request_budgets row has no request-count", Item: "request-count",
				Labels: []RecordLabel{{"page", budget.Page}, {"span", budget.Span}},
			})
		}
	}
	b.judged(counts)
}

// judgeWriteUndone holds each listed write that is drawn before its answer to be undone where it fails.
func judgeWriteUndone(b *bench) {
	write := func(it RecordItem) string { return it.Values.Text("write") }
	failed := b.heldTo(listing{
		"write-list", "writes", "write-failed", "write", write, "the list names no write",
		"a write the list does not name",
	})
	for _, it := range failed {
		labels := labelled("write", write(it))
		if !yes(it, "drawn_early") {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "the write was not drawn before its answer", Item: it.Name, Line: it.Line,
				Labels: labels,
			})
			continue
		}
		b.finds(!yes(it, "undone"), it, labels, "a failed write is left drawn as done", 0)
	}
	b.judged(failed)
}

// judgeDirtyLeave holds each listed form with typed text to ask before it is left, by a link, by Back and on unload.
func judgeDirtyLeave(b *bench) {
	form := func(it RecordItem) string { return it.Values.Text("form") }
	probes := b.heldTo(listing{
		"form-list", "forms", "leave-probe", "form", form, "the list names no form", "a form the list does not name",
	})
	ways := map[string][]string{}
	var forms []string
	for _, it := range probes {
		way := it.Values.Text("way")
		if ways[form(it)] == nil {
			forms = append(forms, form(it))
		}
		ways[form(it)] = append(ways[form(it)], way)
		b.leaveProbe(it, way, []RecordLabel{{"form", form(it)}, {"way", way}})
	}
	for _, f := range forms {
		for _, way := range []string{"link", "back", "unload"} {
			if !slices.Contains(ways[f], way) {
				b.missing("leave-probe", []RecordLabel{{"form", f}, {"way", way}}, "")
			}
		}
	}
	b.judged(probes)
}

// leaveProbe holds one way of leaving a dirty form.
func (b *bench) leaveProbe(it RecordItem, way string, labels []RecordLabel) {
	shared, hasShared := it.Values.Flag("shared")
	safe, hasSafe := it.Values.Flag("address_safe")
	if way != "unload" {
		b.ran(hasShared && hasSafe, it, labels, "a leave in the app without shared and address_safe")
		b.finds(hasSafe && !safe, it, labels, "the confirm is not safe to open by its address", 0)
	}
	if !yes(it, "asked") {
		b.finds(true, it, labels, "a dirty form is left without a confirm", 0)
		return
	}
	b.finds(!yes(it, "kept"), it, labels, "typed text is gone after the user stays", 0)
	b.finds(way != "unload" && hasShared && !shared, it, labels, "the confirm is not the shared confirm part", 0)
}
