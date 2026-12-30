package proof

import (
	"slices"
	"strings"
)

// judgeHiddenStaysHidden holds what one user may not see to stay out of a list, to read as not there by itself, and
// each refusal of a route to answer alike whatever the state behind it.
func judgeHiddenStaysHidden(b *bench) {
	lists, reads, refusals := b.all("list"), b.all("single-read"), b.all("refusal")
	allowed, hidden := b.listedTo(lists)
	b.singleReads(reads, allowed, hidden)
	b.alike(refusals)
	b.judged(lists)
	b.judged(reads)
	b.judged(refusals)
}

// listedTo holds each list to what it may return, and is every label the lists allow and hide.
func (b *bench) listedTo(lists []RecordItem) (allowed, hidden map[string]bool) {
	allowed, hidden = map[string]bool{}, map[string]bool{}
	shown := false
	var left int64
	for _, it := range lists {
		may, not, returned := it.Values.List("allowed"), it.Values.List("hidden"), it.Values.List("returned")
		labels := routeLabels(it)
		b.ran(len(beyond(not, may)) == len(not), it, labels, "a label is both allowed and hidden")
		for _, l := range may {
			allowed[l] = true
		}
		for _, l := range not {
			hidden[l] = true
		}
		shown = shown || len(not) > 0 && len(returned) > 0
		status := whole(it, "status")
		b.finds(status != 200, it, labels, "a list was not answered", status)
		for _, l := range beyond(returned, may) {
			b.finds(true, it, append(labelled("label", l), labels...), "a list returns what is not allowed", 0)
		}
		left += int64(len(beyond(may, returned)))
	}
	if !shown && len(lists) > 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no list with something hidden returns anything", Item: "list"})
	}
	b.number("allowed labels that no list returned", "list", left)
	return allowed, hidden
}

// singleReads holds each hidden id, read by itself, to be not found. An id one list hides is held as hidden.
func (b *bench) singleReads(reads []RecordItem, allowed, hidden map[string]bool) {
	read, unfound := false, false
	for _, it := range reads {
		id := it.Values.Text("id")
		labels := labelled("id", id)
		status := whole(it, "status")
		b.ran(allowed[id] || hidden[id], it, labels, "the id is in no list")
		if !hidden[id] {
			read = read || allowed[id] && succeeded(status)
			continue
		}
		unfound = true
		b.finds(status != 404, it, labels, "a hidden item read by itself is not answered as one that is not there", status)
	}
	if len(reads) == 0 {
		return
	}
	for _, missed := range []struct {
		missed bool
		why    string
	}{{!read, "no allowed item was read"}, {!unfound, "no hidden item was read"}} {
		if missed.missed {
			b.say(RecordPart{Answer: RecordNotChecked, Why: missed.why, Item: "single-read"})
		}
	}
}

// alike holds the refusals of one route to one status and one body.
func (b *bench) alike(refusals []RecordItem) {
	first := map[string]RecordItem{}
	twice := false
	states := map[string]int{}
	for _, it := range refusals {
		status, labels := whole(it, "status"), routeLabels(it)
		b.finds(status < 400 || status > 499, it, labels, "a refusal is no client's error", status)
		states[route(it)]++
		was, ok := first[route(it)]
		if !ok {
			first[route(it)] = it
			continue
		}
		twice = true
		b.finds(whole(was, "status") != status || was.Values.Text("body") != it.Values.Text("body"), it, labels,
			"two refusals of one route differ", 0)
	}
	if !twice && len(refusals) > 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no route was refused in two states", Item: "refusal"})
	}
	var alone int64
	for _, n := range states {
		if n == 1 {
			alone++
		}
	}
	if twice {
		b.number("routes refused in one state alone", "refusal", alone)
	}
}

// judgeIdentityAtTheEdge holds a service to take an identity on its own listener alone, one at a time, of two keys,
// and to send none of the headers it reads one from.
func judgeIdentityAtTheEdge(b *bench) {
	requests := b.all("listener-request")
	identities, outbound := b.all("identity"), b.all("outbound")
	source, sourced := b.one("identity-source")
	b.judged(b.atTheEdge(requests))
	for _, it := range identities {
		for _, key := range beyond(it.Values.List("keys"), []string{"person", "roles"}) {
			b.finds(true, it, labelled("key", key), "an identity holds another key", 0)
		}
	}
	b.judged(identities)
	sends := func(it RecordItem) bool { return len(it.Values.List("headers")) > 0 }
	if len(outbound) > 0 && !slices.ContainsFunc(outbound, sends) {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no outbound request held a header", Item: "outbound"})
	}
	if !sourced {
		return
	}
	b.own(source, nil, "identity_headers")
	read := source.Values.List("identity_headers")
	for _, it := range outbound {
		for _, header := range it.Values.List("headers") {
			sent := slices.ContainsFunc(read, func(r string) bool { return strings.EqualFold(r, header) })
			b.finds(sent, it, labelled("header", header), "a header an identity is read from is sent on", 0)
		}
	}
	b.judged(outbound)
}

// shows is what the requests of one route tried.
type shows struct{ none, one, other, more bool }

// reads is whether the route shows it reads an identity.
func (s shows) reads() bool { return s.none && s.one }

func shownRoutes(requests []RecordItem) map[string]*shows {
	routes := map[string]*shows{}
	for _, it := range requests {
		s := routes[route(it)]
		if s == nil {
			s = &shows{}
			routes[route(it)] = s
		}
		own, n, status := it.Values.Text("listener") == "own", whole(it, "identities"), whole(it, "status")
		s.none = s.none || own && n == 0 && clientError(status)
		s.one = s.one || own && n == 1 && succeeded(status)
		// a request with no identity on another listener shows nothing of what that listener takes
		s.other = s.other || !own && n >= 1
		s.more = s.more || own && n >= 2
	}
	return routes
}

// notEachWay says the routes that were not tried in each way: not checked where one reads an identity.
func (b *bench) notEachWay(routes map[string]*shows) {
	var part, unread int64
	for _, s := range routes {
		switch {
		case !s.reads():
			unread++
		case !s.other || !s.more:
			part++
		}
	}
	if part > 0 {
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "a route that reads an identity was not tried on another listener or with two",
			Item: "listener-request", Count: part,
		})
	}
	b.number("routes that show no identity read", "listener-request", unread)
}

// atTheEdge holds each route that shows it reads an identity to refuse one it must not take, however else it was tried,
// and is the requests of the routes tried in each way.
func (b *bench) atTheEdge(requests []RecordItem) []RecordItem {
	routes := shownRoutes(requests)
	var judged []RecordItem
	for _, it := range requests {
		s := routes[route(it)]
		if !s.reads() {
			continue
		}
		if s.other && s.more {
			judged = append(judged, it)
		}
		own, n, status := it.Values.Text("listener") == "own", whole(it, "identities"), whole(it, "status")
		if !own && n >= 1 || n >= 2 {
			b.finds(!clientError(status), it, routeLabels(it), "an identity that must not be taken was not refused", status)
		}
	}
	b.notEachWay(routes)
	if len(judged) == 0 && len(requests) > 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no route was tried in each way", Item: "listener-request"})
	}
	return judged
}

func clientError(status int64) bool { return status >= 400 && status <= 499 }
