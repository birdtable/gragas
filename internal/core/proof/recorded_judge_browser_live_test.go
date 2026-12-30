package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func streamLook(view string, ignored bool, reads, drop, never int) string {
	return fmt.Sprintf(`{"item":"stream-look","view":%q,"body_ignored":%t,"reads_after_missed":%d,`+
		`"polls_after_drop":%d,"polls_never_open":%d}`, view, ignored, reads, drop, never)
}

func reconnectTry(view string, client, attempt, wait int) string {
	return fmt.Sprintf(`{"item":"reconnect-try","view":%q,"client":%d,"attempt":%d,"wait_millis":%d}`,
		view, client, attempt, wait)
}

func hiddenLook(view string, millis, visible, hidden int) string {
	return fmt.Sprintf(`{"item":"hidden-look","view":%q,"hidden_millis":%d,"seen_visible":%d,"seen_hidden":%d}`,
		view, millis, visible, hidden)
}

func updateLook(view string, changed, scroll, focus bool, rest string) string {
	return fmt.Sprintf(`{"item":"update-look","view":%q,"changed":%t,"scroll_kept":%t,"focus_kept":%t%s}`,
		view, changed, scroll, focus, rest)
}

func placeLook(page, part string, same bool, back string) string {
	return fmt.Sprintf(`{"item":"place-look","page":%q,"part":%q,"same_after_reload":%t,"back":%q}`, page, part, same, back)
}

func searchLook(search string, button, counted, right, cleared, same bool) string {
	return fmt.Sprintf(`{"item":"search-look","search":%q,"without_button":%t,"counted":%t,"count_right":%t,`+
		`"cleared":%t,"same_after_reload":%t}`, search, button, counted, right, cleared, same)
}

func placeList(places string) string {
	return fmt.Sprintf(`{"item":"place-list","places":[%s]}`, places)
}

func searchList(searches string) string {
	return fmt.Sprintf(`{"item":"search-list","searches":[%s]}`, searches)
}

// regionLook is a drawn state that shows all any state has to, with one part of it changed.
func regionLook(state, with string) string {
	keys := `"drawn":true,"shared":true,"busy":true,"moved_px":0,"wait_said":true,"text":true,"action":true,` +
		`"age":true,"status":true`
	if with != "" {
		key, _, _ := strings.Cut(with, ":")
		at := strings.Index(keys, key+":")
		_, rest, more := strings.Cut(keys[at:], ",")
		keys = keys[:at] + with
		if more {
			keys += "," + rest
		}
	}
	return fmt.Sprintf(`{"item":"region-look","page":"jobs","region":"rows","state":%q,%s}`, state, keys)
}

func regionList(regions, elements string) string {
	return fmt.Sprintf(`{"item":"region-list","page":"jobs","regions":[%s],"elements":[%s]}`, regions, elements)
}

func fieldDropped(field string, threw bool, drawn string) string {
	return fmt.Sprintf(`{"item":"field-dropped","field":%q,"threw":%t,"drawn":%q}`, field, threw, drawn)
}

func requestCount(page, span string, requests, unseen, again int) string {
	return fmt.Sprintf(`{"item":"request-count","page":%q,"span":%q,"requests":%d,"unseen":%d,"refetched_fresh":%d}`,
		page, span, requests, unseen, again)
}

func writeFailed(write string, early, undone bool) string {
	return fmt.Sprintf(`{"item":"write-failed","write":%q,"drawn_early":%t,"undone":%t}`, write, early, undone)
}

func leaveProbe(way string, asked, kept bool, rest string) string {
	return fmt.Sprintf(`{"item":"leave-probe","form":"signup","way":%q,"asked":%t,"kept":%t%s}`, way, asked, kept, rest)
}

// inApp is the two keys of a leave inside the app.
func inApp(shared, safe bool) string {
	return fmt.Sprintf(`,"shared":%t,"address_safe":%t`, shared, safe)
}

func names(item, key, names string) string {
	return fmt.Sprintf(`{"item":%q,%q:[%s]}`, item, key, names)
}

// goodLive is one good side of each judge of a view that updates by itself.
func goodLive() []side {
	jobs := liveList(`"jobs"`, "")
	return []side{
		{judge: "stream-fallback", good: []string{jobs, streamLook("jobs", true, 1, 3, 3)}},
		{judge: "reconnect", facts: proof.RecordFacts{LongestWaitMillis: 30000}, good: []string{
			jobs, reconnectTry("jobs", 1, 1, 1100), reconnectTry("jobs", 2, 1, 1300),
			reconnectTry("jobs", 1, 2, 2200), reconnectTry("jobs", 2, 2, 2600), hiddenLook("jobs", 60000, 4, 0),
		}},
		{judge: "keeps-place", good: []string{
			jobs, updateLook("jobs", true, true, true, `,"detail_kept":true,"text_kept":true`),
		}},
		{judge: "place-in-url", good: []string{
			placeList(`"jobs:detail","jobs:tab"`), placeLook("jobs", "detail", true, "closed"),
			placeLook("jobs", "tab", true, "left"),
		}},
		{judge: "search-live", good: []string{searchList(`"jobs"`), searchLook("jobs", true, true, true, true, true)}},
		{judge: "region-states", good: []string{
			regionList(`"rows"`, `"rows"`), regionLook("ready", ""), regionLook("loading", ""), regionLook("empty", ""),
			regionLook("error", ""), regionLook("stale", ""), regionLook("disconnected", ""),
		}},
		{judge: "missing-field", good: []string{
			names("field-list", "fields", `"ramBytes"`), fieldDropped("ramBytes", false, "dash"),
		}},
		{judge: "request-budget", facts: proof.RecordFacts{RequestBudgets: []model.RequestBudget{
			{Page: "jobs", Span: "load", Requests: 4}, {Page: "jobs", Span: "journey", Requests: 9},
		}}, good: []string{
			names("page-list", "pages", `"jobs"`), requestCount("jobs", "load", 4, 0, 0),
			requestCount("jobs", "journey", 7, 0, 0),
		}},
		{judge: "write-undone", good: []string{names("write-list", "writes", `"rename"`), writeFailed("rename", true, true)}},
		{judge: "dirty-leave", good: []string{
			names("form-list", "forms", `"signup"`), leaveProbe("link", true, true, inApp(true, true)),
			leaveProbe("back", true, true, inApp(true, true)), leaveProbe("unload", true, true, ""),
		}},
	}
}

// TestAJudgeOfALiveViewIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a fault of a live view reads as a run that shows none.
func TestAJudgeOfALiveViewIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at ...int) func([]string) []string {
		return func(l []string) []string {
			for _, i := range slices.Backward(at) {
				l = slices.Delete(l, i, i+1)
			}
			return l
		}
	}
	add := func(with ...string) func([]string) []string {
		return func(l []string) []string { return append(l, with...) }
	}
	two := set(0, liveList(`"jobs","runs"`, ""))
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"a value from the body":      {"stream-fallback", set(1, streamLook("jobs", false, 1, 3, 3)), finding, "message's body"},
		"no read for a missed one":   {"stream-fallback", set(1, streamLook("jobs", true, 0, 3, 3)), finding, "by one read"},
		"two reads for a missed one": {"stream-fallback", set(1, streamLook("jobs", true, 2, 3, 3)), finding, "by one read"},
		"no poll after a drop":       {"stream-fallback", set(1, streamLook("jobs", true, 1, 0, 3)), finding, "after the connection drops"},
		"no poll with no stream":     {"stream-fallback", set(1, streamLook("jobs", true, 1, 3, 0)), finding, "never opens"},
		"a view with no look":        {"stream-fallback", two, unchecked, "a needed item is missing"},
		"a look of no view":          {"stream-fallback", add(streamLook("runs", true, 1, 3, 3)), refused, "does not name"},
		"no view listed": {"stream-fallback", func([]string) []string { return []string{liveList("", "")} },
			unchecked, "names no view"},
		"a wait over the cap": {"reconnect", set(4, reconnectTry("jobs", 2, 2, 30001)), finding, "longer than the project allows"},
		"a wait at the cap":   {"reconnect", set(4, reconnectTry("jobs", 2, 2, 30000)), fine, ""},
		"clients alike": {"reconnect", func(l []string) []string {
			l[2], l[4] = reconnectTry("jobs", 2, 1, 1100), reconnectTry("jobs", 2, 2, 2200)
			return l
		}, finding, "wait alike"},
		"one attempt alike": {"reconnect", set(2, reconnectTry("jobs", 2, 1, 1100)), fine, ""},
		"one client":        {"reconnect", drop(2, 4), unchecked, "fewer than two clients"},
		"one attempt each":  {"reconnect", drop(3, 4), unchecked, "fewer than two attempts"},
		"a later pair alike": {"reconnect", func(l []string) []string {
			return append(drop(3)(l), reconnectTry("jobs", 3, 1, 1300), reconnectTry("jobs", 3, 2, 2600))
		}, finding, "wait alike"},
		"an attempt twice":         {"reconnect", add(reconnectTry("jobs", 1, 1, 1100)), refused, "of one attempt"},
		"a request while hidden":   {"reconnect", set(5, hiddenLook("jobs", 60000, 4, 12)), finding, "while the page is hidden"},
		"no request while visible": {"reconnect", set(5, hiddenLook("jobs", 60000, 0, 0)), unchecked, "while the page was visible"},
		"hidden for no time":       {"reconnect", set(5, hiddenLook("jobs", 0, 4, 0)), refused, "for no time"},
		"no hidden look":           {"reconnect", drop(5), unchecked, "a needed item is missing"},
		"a scroll lost":            {"keeps-place", set(1, updateLook("jobs", true, false, true, "")), finding, "the scroll"},
		"a focus lost":             {"keeps-place", set(1, updateLook("jobs", true, true, false, "")), finding, "the focus"},
		"a detail closed":          {"keeps-place", set(1, updateLook("jobs", true, true, true, `,"detail_kept":false`)), finding, "open detail"},
		"typed text lost":          {"keeps-place", set(1, updateLook("jobs", true, true, true, `,"text_kept":false`)), finding, "typed text"},
		"no detail and no field":   {"keeps-place", set(1, updateLook("jobs", true, true, true, "")), fine, ""},
		"no change":                {"keeps-place", set(1, updateLook("jobs", false, true, true, "")), unchecked, "did not change"},
		"a view with no update":    {"keeps-place", two, unchecked, "a needed item is missing"},
		"a place lost on reload":   {"place-in-url", set(1, placeLook("jobs", "detail", false, "closed")), finding, "the same place"},
		"a tab lost on reload":     {"place-in-url", set(2, placeLook("jobs", "tab", false, "closed")), finding, "the same place"},
		"Back leaves the app":      {"place-in-url", set(1, placeLook("jobs", "detail", true, "left")), finding, "leaves the app"},
		"Back keeps the sheet":     {"place-in-url", set(1, placeLook("jobs", "detail", true, "unchanged")), finding, "does not close"},
		"a tab that Back keeps":    {"place-in-url", set(2, placeLook("jobs", "tab", true, "unchanged")), fine, ""},
		"a place with no look":     {"place-in-url", drop(2), unchecked, "a needed item is missing"},
		"a place not listed":       {"place-in-url", add(placeLook("runs", "tab", true, "closed")), refused, "does not name"},
		"no place listed":          {"place-in-url", func([]string) []string { return []string{placeList("")} }, unchecked, "names no place"},
		"a button needed":          {"search-live", set(1, searchLook("jobs", false, true, true, true, true)), finding, "needs a button"},
		"no count":                 {"search-live", set(1, searchLook("jobs", true, false, false, true, true)), finding, "how many match"},
		"a wrong count":            {"search-live", set(1, searchLook("jobs", true, true, false, true, true)), finding, "wrong count"},
		"not cleared":              {"search-live", set(1, searchLook("jobs", true, true, true, false, true)), finding, "cannot be cleared"},
		"a search lost":            {"search-live", set(1, searchLook("jobs", true, true, true, true, false)), finding, "lost on a reload"},
		"a search with no look":    {"search-live", set(0, searchList(`"jobs","runs"`)), unchecked, "a needed item is missing"},
		"a search not listed":      {"search-live", add(searchLook("runs", true, true, true, true, true)), refused, "does not name"},
		"no search listed":         {"search-live", func([]string) []string { return []string{searchList("")} }, unchecked, "names no search"},
		"a region swapped":         {"region-states", set(0, regionList(`"rows"`, `"chart"`)), finding, "differ"},
		"a region not on the page": {"region-states", set(0, regionList(`"rows"`, "")), finding, "differ"},
		"no region listed":         {"region-states", func(l []string) []string { l[0] = regionList("", ""); return l[:1] }, unchecked, "no region is listed"},
		"a page with no region":    {"region-states", add(`{"item":"region-list","page":"runs","regions":[],"elements":[]}`), unchecked, "no region is listed"},
		"two names that join alike": {"region-states", func(l []string) []string {
			// page "a" has region "b:c" and all six looks, page "a:b" has region "c" and none
			named := strings.NewReplacer(`"jobs"`, `"a"`, `"rows"`, `"b:c"`)
			for i := range l {
				l[i] = named.Replace(l[i])
			}
			return append(l, `{"item":"region-list","page":"a:b","regions":["c"],"elements":["c"]}`)
		}, finding, "is not shown"},
		"a state with no look":    {"region-states", drop(6), finding, "is not shown"},
		"a state not drawn":       {"region-states", set(1, regionLook("ready", `"drawn":false`)), finding, "is not drawn"},
		"ready not shared":        {"region-states", set(1, regionLook("ready", `"shared":false`)), fine, ""},
		"empty not shared":        {"region-states", set(3, regionLook("empty", `"shared":false`)), finding, "shared part"},
		"loading not busy":        {"region-states", set(2, regionLook("loading", `"busy":false`)), finding, "marked busy"},
		"loading moves":           {"region-states", set(2, regionLook("loading", `"moved_px":1`)), finding, "moves"},
		"a silent wait":           {"region-states", set(2, regionLook("loading", `"wait_said":false`)), finding, "waits for"},
		"empty with no text":      {"region-states", set(3, regionLook("empty", `"text":false`)), finding, "what is missing"},
		"empty with no action":    {"region-states", set(3, regionLook("empty", `"action":false`)), finding, "no action"},
		"no Retry":                {"region-states", set(4, regionLook("error", `"action":false`)), finding, "no Retry"},
		"stale with no age":       {"region-states", set(5, regionLook("stale", `"age":false`)), finding, "its age"},
		"no status":               {"region-states", set(6, regionLook("disconnected", `"status":false`)), finding, "status region"},
		"a region not listed":     {"region-states", add(strings.Replace(regionLook("ready", ""), "rows", "chart", 1)), refused, "does not name"},
		"a page that throws":      {"missing-field", set(1, fieldDropped("ramBytes", true, "dash")), finding, "throws"},
		"a value made up":         {"missing-field", set(1, fieldDropped("ramBytes", false, "value")), finding, "a value is drawn"},
		"a blank drawn":           {"missing-field", set(1, fieldDropped("ramBytes", false, "blank")), finding, "nothing is drawn"},
		"an error drawn":          {"missing-field", set(1, fieldDropped("ramBytes", false, "error")), fine, ""},
		"a field not dropped":     {"missing-field", set(0, names("field-list", "fields", `"ramBytes","cpu"`)), unchecked, "a needed item is missing"},
		"a field not listed":      {"missing-field", add(fieldDropped("cpu", false, "dash")), refused, "does not name"},
		"over budget":             {"request-budget", set(1, requestCount("jobs", "load", 5, 0, 0)), finding, "than its budget"},
		"unseen data":             {"request-budget", set(1, requestCount("jobs", "load", 4, 1, 0)), finding, "cannot see"},
		"fresh data again":        {"request-budget", set(2, requestCount("jobs", "journey", 7, 0, 1)), finding, "still fresh"},
		"no request on a load":    {"request-budget", set(1, requestCount("jobs", "load", 0, 0, 0)), unchecked, "on the load"},
		"no request in a journey": {"request-budget", set(2, requestCount("jobs", "journey", 0, 0, 0)), fine, ""},
		"one span run":            {"request-budget", drop(2), unchecked, "has no request-count"},
		"a page with no count":    {"request-budget", set(0, names("page-list", "pages", `"jobs","runs"`)), unchecked, "a needed item is missing"},
		"a page with no budget": {"request-budget", func([]string) []string {
			return []string{names("page-list", "pages", `"runs"`), requestCount("runs", "load", 1, 0, 0)}
		}, unchecked, "no request_budgets row"},
		"a page not listed":       {"request-budget", add(requestCount("runs", "load", 1, 0, 0)), refused, "does not name"},
		"a write left done":       {"write-undone", set(1, writeFailed("rename", true, false)), finding, "left drawn"},
		"a write not drawn early": {"write-undone", set(1, writeFailed("rename", false, false)), unchecked, "before its answer"},
		"a write with no failure": {"write-undone", set(0, names("write-list", "writes", `"rename","delete"`)), unchecked, "a needed item is missing"},
		"a write not listed":      {"write-undone", add(writeFailed("delete", true, true)), refused, "does not name"},
		"left without a confirm":  {"dirty-leave", set(1, leaveProbe("link", false, false, inApp(true, true))), finding, "without a confirm"},
		"text gone after staying": {"dirty-leave", set(3, leaveProbe("unload", true, false, "")), finding, "typed text is gone"},
		"another confirm":         {"dirty-leave", set(2, leaveProbe("back", true, true, inApp(false, true))), finding, "shared confirm part"},
		"an unsafe address":       {"dirty-leave", set(2, leaveProbe("back", true, true, inApp(true, false))), finding, "by its address"},
		"a leave with no shared":  {"dirty-leave", set(1, leaveProbe("link", true, true, "")), refused, "without shared"},
		"a way not probed":        {"dirty-leave", drop(3), unchecked, "a needed item is missing"},
		"a form not probed":       {"dirty-leave", set(0, names("form-list", "forms", `"signup","login"`)), unchecked, "a needed item is missing"},
		"a form not listed":       {"dirty-leave", add(strings.Replace(leaveProbe("unload", true, true, ""), "signup", "login", 1)), refused, "does not name"},
	} {
		all := goodLive()
		j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
		j.good = c.with(j.good)
		v := judge(t, j, "test", "pass", j.good)
		if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}

// TestReconnectWithNoCapNamedIsNotChecked: a row that names no longest_wait_millis never passes.
func TestReconnectWithNoCapNamedIsNotChecked(t *testing.T) {
	t.Parallel()
	all := goodLive()
	j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "reconnect" })]
	j.facts = proof.RecordFacts{}
	if v := judge(t, j, "test", "pass", j.good); v.Answer != proof.RecordNotChecked || !said(v, v.Answer, "longest_wait_millis") {
		t.Errorf("got %+v", v)
	}
}

// TestARequestBudgetWithNoCountIsNotChecked: each row the project names is held to a count the run took.
//
// Risk: a run leaves out the page that is over its budget, and passes.
func TestARequestBudgetWithNoCountIsNotChecked(t *testing.T) {
	t.Parallel()
	load := model.RequestBudget{Page: "jobs", Span: "load", Requests: 4}
	lines := []string{names("page-list", "pages", `"jobs"`), requestCount("jobs", "load", 4, 0, 0)}
	all := goodLive()
	j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "request-budget" })]
	j.facts, j.good = proof.RecordFacts{RequestBudgets: []model.RequestBudget{load}}, lines
	if v := judge(t, j, "test", "pass", j.good); v.Answer != proof.RecordNothingFound {
		t.Errorf("the load alone named and counted: got %+v", v)
	}
	j.facts.RequestBudgets = []model.RequestBudget{load, {Page: "runs", Span: "load", Requests: 2}}
	if v := judge(t, j, "test", "pass", j.good); v.Answer != proof.RecordNotChecked || !said(v, v.Answer, "has no request-count") {
		t.Errorf("a budget of a page the list leaves out: got %+v", v)
	}
}
