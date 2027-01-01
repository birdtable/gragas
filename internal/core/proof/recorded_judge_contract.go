package proof

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
)

// contractJudges is the judges of a project's settings and its service's edge.
func contractJudges() []RecordedJudge {
	return []RecordedJudge{
		{"setting-observed", []string{"setting-probe"}, judgeSettingObserved},
		{"catalogue-regenerated", []string{"catalogue", "regenerated"}, judgeCatalogueRegenerated},
		{"generated-fresh", []string{"generated"}, judgeGeneratedFresh},
		{"hidden-refused", []string{"catalogue", "refusals", "shown-action", "hidden-action"}, judgeHiddenRefused},
		{
			"unvouched-refused", []string{"catalogue", "refusals", "unvouched", "uncatalogued", "listener-request"},
			judgeUnvouchedRefused,
		},
		{"hidden-stays-hidden", []string{"list", "single-read", "refusal"}, judgeHiddenStaysHidden},
		{
			"identity-at-the-edge", []string{"listener-request", "identity", "outbound", "identity-source"},
			judgeIdentityAtTheEdge,
		},
		{"declared-status", []string{"contract", "declared", "answered"}, judgeDeclaredStatus},
		{"liveness-apart", []string{"up", "broken"}, judgeLivenessApart},
	}
}

// judgeDeclaredStatus holds each status an operation answered with to the ones it declares.
func judgeDeclaredStatus(b *bench) {
	contracts, declared, answered := b.all("contract"), b.all("declared"), b.all("answered")
	for _, it := range contracts {
		b.cited(it)
	}
	if len(declared) > 0 {
		b.own(declared[0], nil, "statuses")
	}
	statuses := map[string][]string{}
	var open int64
	for _, it := range declared {
		b.ran(len(contracts) > 0, it, nil, "no contract declares it")
		statuses[it.Values.Text("operation")] = it.Values.List("statuses")
		if slices.Contains(it.Values.List("statuses"), "default") {
			open++
		}
	}
	tried := map[string]bool{}
	// An operation that declares any status can't answer with another: its answers judge nothing.
	var strict []RecordItem
	for _, it := range answered {
		operation, status := it.Values.Text("operation"), whole(it, "status")
		labels := labelled("operation", operation)
		takes, ok := statuses[operation]
		b.ran(ok, it, labels, "no operation of that name is declared")
		if !ok {
			continue
		}
		tried[operation] = true
		if !slices.Contains(takes, "default") {
			strict = append(strict, it)
		}
		text := strconv.FormatInt(status, 10)
		b.finds(!slices.Contains(takes, text) && !slices.Contains(takes, text[:1]+"XX") && !slices.Contains(takes, "default"),
			it, labels, "a status the operation does not declare", status)
	}
	if open > 0 && open == int64(len(declared)) {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "every operation declares any status", Item: "declared"})
	}
	if len(strict) == 0 && len(answered) > 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no operation that declares its statuses was answered", Item: "answered"})
	}
	b.number("operations that declare any status", "declared", open)
	b.number("declared operations that nothing answered", "declared", int64(len(statuses)-len(tried)))
	b.judged(strict)
}

// number says how many of an item something holds for beside the answer, and nothing where it is none.
func (b *bench) number(why, item string, n int64) {
	if n > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{Why: why, Item: item, Count: n})
	}
}

// judgeLivenessApart holds a service with a dependency broken to stay alive and to call itself not ready.
func judgeLivenessApart(b *bench) {
	if up, ok := b.one("up"); ok && (!succeeded(whole(up, "liveness")) || !succeeded(whole(up, "readiness"))) {
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "the service did not answer as up before anything was broken", Item: up.Name, Line: up.Line,
		})
	}
	broken := b.all("broken")
	for _, it := range broken {
		labels := labelled("dependency", it.Values.Text("dependency"))
		alive, ready := whole(it, "liveness"), whole(it, "readiness")
		b.finds(!succeeded(alive), it, labels, "a broken dependency stops the service being alive", alive)
		b.finds(succeeded(ready), it, labels, "a broken dependency leaves the service ready", ready)
	}
	b.judged(broken)
}

// route is the method and route of an item, as the catalogue writes it.
func route(it RecordItem) string { return it.Values.Text("method") + " " + it.Values.Text("route") }

func routeLabels(it RecordItem) []RecordLabel {
	return []RecordLabel{{"method", it.Values.Text("method")}, {"route", it.Values.Text("route")}}
}

func succeeded(status int64) bool { return status >= 200 && status <= 299 }

func errored(status int64) bool { return status >= 500 }

// refusals is the statuses the project calls a refusal. One that is a success or a server's error is a finding, since
// neither refuses anything.
func (b *bench) refusals() (func(status int64) bool, bool) {
	it, ok := b.one("refusals")
	if !ok {
		return nil, false
	}
	b.own(it, nil, "statuses")
	listed := it.Values.List("statuses")
	refuses := func(status int64) bool { return slices.Contains(listed, strconv.FormatInt(status, 10)) }
	for _, s := range listed {
		b.finds(strings.HasPrefix(s, "2") || strings.HasPrefix(s, "5"), it, labelled("status", s), "a status that refuses nothing is listed as a refusal", 0)
	}
	return refuses, true
}

// catalogued refuses each item whose method and route the catalogue lacks.
func (b *bench) catalogued(catalogue RecordItem, items []RecordItem) {
	routes := catalogue.Values.List("routes")
	for _, it := range items {
		b.ran(slices.Contains(routes, route(it)), it, routeLabels(it), "the route is not in the catalogue")
	}
}

// gated is each route of the catalogue that is not public.
func gated(catalogue RecordItem) []string {
	return beyond(catalogue.Values.List("routes"), catalogue.Values.List("public"))
}

// uncovered says how many gated routes no item of name covers.
func (b *bench) uncovered(catalogue RecordItem, name string, items []RecordItem) {
	if len(catalogue.Values.List("public")) > 0 {
		b.own(catalogue, nil, "public")
	}
	covered := make([]string, 0, len(items))
	for _, it := range items {
		covered = append(covered, route(it))
	}
	if left := beyond(gated(catalogue), covered); len(left) > 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "a gated route was not tried", Item: name, Count: int64(len(left))})
	}
}

// judgeHiddenRefused holds each action a page hides to a refusal, beside the same action answered where it is shown.
func judgeHiddenRefused(b *bench) {
	catalogue, held := b.catalogue()
	refuses, listed := b.refusals()
	shown, hidden := b.all("shown-action"), b.all("hidden-action")
	if held {
		b.catalogued(catalogue, hidden)
		b.uncovered(catalogue, "hidden-action", hidden)
	}
	if !listed || len(shown) == 0 {
		return
	}
	answered := make(map[string]int64, len(shown))
	for _, it := range shown {
		answered[it.Values.Text("action")] = whole(it, "status")
	}
	var judged []RecordItem
	for _, it := range hidden {
		action := it.Values.Text("action")
		labels := append(labelled("action", action), routeLabels(it)...)
		status := whole(it, "status")
		why := ""
		switch was, ok := answered[action]; {
		case !ok:
			why = "the action was not tried where it is shown"
		case was < 200 || was > 399 || refuses(was):
			why = "the action was not answered where it is shown"
		case errored(status):
			why = "the server erred, which neither refuses nor allows"
		}
		if why != "" {
			b.say(RecordPart{Answer: RecordNotChecked, Why: why, Item: it.Name, Line: it.Line, Labels: labels})
		} else {
			judged = append(judged, it)
		}
		if !errored(status) {
			b.finds(!refuses(status), it, labels, "a hidden action was not refused", status)
		}
	}
	b.judged(judged)
}

// judgeUnvouchedRefused holds each gated route, and one the catalogue lacks, to refuse a request nobody vouches for.
func judgeUnvouchedRefused(b *bench) {
	catalogue, held := b.catalogue()
	refuses, listed := b.refusals()
	unvouched, uncatalogued := b.all("unvouched"), b.all("uncatalogued")
	requests := b.all("listener-request")
	if !held || !listed {
		return
	}
	b.catalogued(catalogue, unvouched)
	for _, it := range uncatalogued {
		b.ran(!slices.Contains(catalogue.Values.List("routes"), route(it)), it, routeLabels(it), "the route is in the catalogue")
	}
	b.uncovered(catalogue, "unvouched", unvouched)
	for _, public := range catalogue.Values.List("public") {
		method, path, _ := strings.Cut(public, " ")
		b.finds(writes(method), catalogue, []RecordLabel{{"method", method}, {"route", path}},
			"a route that writes is public", 0)
	}
	routes := gated(catalogue)
	vouched := slices.ContainsFunc(requests, func(it RecordItem) bool {
		return it.Values.Text("listener") == "own" && whole(it, "identities") == 1 && succeeded(whole(it, "status")) &&
			slices.Contains(routes, route(it))
	})
	if !vouched && len(requests) > 0 {
		b.say(RecordPart{
			Answer: RecordNotChecked, Why: "no vouched request to a gated route was answered", Item: "listener-request",
		})
	}
	judged := slices.Clone(uncatalogued)
	for _, it := range unvouched {
		if slices.Contains(routes, route(it)) {
			judged = append(judged, it)
		}
	}
	for _, it := range judged {
		status := whole(it, "status")
		b.finds(!refuses(status), it, routeLabels(it), "a request nobody vouched for was not refused", status)
	}
	b.judged(judged)
}

// writes says a method that changes something.
func writes(method string) bool { return !slices.Contains([]string{"GET", "HEAD", "OPTIONS"}, method) }

// judgeSettingObserved holds each setting to a probe that answers the same twice, and otherwise once it is changed.
func judgeSettingObserved(b *bench) {
	var held []RecordItem
	for _, it := range b.all("setting-probe") {
		labels := labelled("setting", it.Values.Text("setting"))
		if it.Values.Text("repeat") != it.Values.Text("emitted") {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "the probe did not answer the same twice", Item: it.Name, Line: it.Line, Labels: labels,
			})
			continue
		}
		held = append(held, it)
		b.finds(it.Values.Text("changed") == it.Values.Text("emitted"), it, labels, "changing the setting changed nothing", 0)
	}
	b.judged(held)
}

// catalogue is the record's catalogue of routes, held to the file it names and to hold each of its public routes.
func (b *bench) catalogue() (RecordItem, bool) {
	it, ok := b.one("catalogue")
	if !ok {
		return it, false
	}
	b.cited(it)
	b.ran(len(beyond(it.Values.List("public"), it.Values.List("routes"))) == 0, it, nil, "a public route is not among the routes")
	return it, true
}

// cited refuses an item whose digest is not the one of the file it names, as the caller counted it.
func (b *bench) cited(it RecordItem) {
	file := RecordedFile{Path: it.Values.Text("path"), Digest: it.Values.Text("digest")}
	if b.facts.TooLarge {
		b.ran(false, it, labelled("path", file.Path), "the files the record names have over 64 MiB together, so none was read")
		return
	}
	b.ran(slices.Contains(b.facts.Files, file), it, labelled("path", file.Path), "the digest is not the file's")
}

// judgeGeneratedFresh holds each committed file of a record's list to what its
// generator writes now. The list holds one at least.
func judgeGeneratedFresh(b *bench) {
	list := b.each("generated")
	if len(list) == 0 {
		b.missing("generated", nil, "")
	}
	for _, it := range list {
		b.generated(it)
	}
}

// judgeCatalogueRegenerated holds the committed catalogue to what its generator writes now.
func judgeCatalogueRegenerated(b *bench) {
	catalogue, held := b.catalogue()
	again, ran := b.one("regenerated")
	if !held || !ran {
		return
	}
	output := b.record.outputs[again.Values.Text("output")]
	// Nothing written agrees with an empty catalogue and shows no generator.
	if len(output) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the generator's output is empty", Item: again.Name, Line: again.Line})
		return
	}
	// The digest is counted from the output's own bytes: no byte of it is said.
	written := digest.Prefixed(output)
	labels := labelled("path", catalogue.Values.Text("path"))
	b.finds(written != catalogue.Values.Text("digest"), catalogue, labels, anotherFile, 0)
	b.judged([]RecordItem{again})
}

// anotherFile is the fault of a committed file its generator would write otherwise.
const anotherFile = "the generator writes another file than the committed one"

// generated holds one committed file to the output its generator wrote in this run.
func (b *bench) generated(it RecordItem) {
	path := it.Values.Text("path")
	labels := labelled("path", path)
	output := b.record.outputs[it.Values.Text("output")]
	at := slices.IndexFunc(b.facts.Files, func(f RecordedFile) bool { return f.Path == path })
	switch {
	case b.facts.TooLarge:
		b.ran(false, it, labels, "the files the record names have over 64 MiB together, so none was read")
	case len(output) == 0:
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the generator's output is empty", Item: it.Name, Line: it.Line, Labels: labels})
	case at < 0:
		b.finds(true, it, labels, "the generated file is no committed file", 0)
	default:
		b.finds(digest.Prefixed(output) != b.facts.Files[at].Digest, it, labels, anotherFile, 0)
		b.judged([]RecordItem{it})
	}
}
