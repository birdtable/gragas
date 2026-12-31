package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func routeAsked(route, caller string, served, listed bool, status int, reason string) string {
	return fmt.Sprintf(`{"item":"route-asked","route":%q,"caller":%q,"served":%t,"listed":%t,"status":%d,"reason":%q}`,
		route, caller, served, listed, status, reason)
}

func otherMethod(status int, more string) string {
	return fmt.Sprintf(`{"item":"other-method","route":"/a","method":"PUT","status":%d%s}`, status, more)
}

func getWrote(more string) string { return `{"item":"get-wrote","route":"/a",` + more + `}` }

func trustStart(given string, listeners, believed int, named bool) string {
	return fmt.Sprintf(`{"item":"trust-start","setting":"trust","given":%q,"listeners":%d,"believed":%d,`+
		`"doctor_names":%t}`, given, listeners, believed, named)
}

func replacement(tried, running string, window, took int) string {
	return fmt.Sprintf(`{"item":"failed-replacement","previous":@a,"tried":@%s,"running":@%s,"window_ms":%d,"took_ms":%d}`,
		tried, running, window, took)
}

func stateKinds(kinds string) string { return `{"item":"state-kinds","kinds":[` + kinds + `]}` }

func orphanLine(id string, owned, before, after bool) string {
	return fmt.Sprintf(`{"item":"orphan","kind":"lock","id":%q,"owned":%t,"before":%t,"after":%t}`, id, owned, before, after)
}

func providerAsked(at string, mine, theirs, drawn int, names string, line bool) string {
	return fmt.Sprintf(`{"item":"provider-asked","at":%q,"mine":%d,"theirs":%d,"drawn":%d,"names":%q,"deploy_line":%t}`,
		at, mine, theirs, drawn, names, line)
}

func journalLines(set bool, lines, prefixed int) string {
	return fmt.Sprintf(`{"item":"journal-lines","stream_set":%t,"lines":%d,"prefixed":%d}`, set, lines, prefixed)
}

func notifySetting(limit, timers int) string {
	return fmt.Sprintf(`{"item":"notify-setting","limit":%d,"new_timers":%d}`, limit, timers)
}

// notifyPass is one pass of one subject and day; before is empty where no earlier state could be read.
func notifyPass(bad bool, before, now string, quiet bool, sent int) string {
	if before != "" {
		before = fmt.Sprintf(`"before":%q,`, before)
	}
	return fmt.Sprintf(`{"item":"notify-pass","subject":"disk","event":"full","day":"2030-01-02","bad":%t,%s`+
		`"now":%q,"quiet":%t,"sent":%d}`, bad, before, now, quiet, sent)
}

// goodPasses holds each case once, under a limit of one.
func goodPasses() []string {
	return []string{
		notifySetting(1, 0),
		notifyPass(false, "", "ok", false, 0),
		notifyPass(false, "ok", "ok", false, 0),
		notifyPass(false, "full", "ok", true, 0),
		notifyPass(true, "ok", "full", true, 1),
		notifyPass(true, "ok", "full", true, 0),
	}
}

func keyedRoutes(routes string) string { return `{"item":"keyed-routes","routes":[` + routes + `]}` }

func keyedCall(request, outcome, state string, conflict bool) string {
	return fmt.Sprintf(`{"item":"keyed-call","route":"/a","key":"k","request":@%s,"outcome":@%s,"state":@%s,"conflict":%t}`,
		request, outcome, state, conflict)
}

func daemonMet(daemon, command string, running bool, noticed string) string {
	return fmt.Sprintf(`{"item":"daemon-met","daemon":%q,"command":%q,"running":%t,"noticed":%q}`,
		daemon, command, running, noticed)
}

func busStart(bus string, pending, publishes, absent int) string {
	return fmt.Sprintf(`{"item":"bus-start","bus":%q,"pending":%d,"publishes":%d,"absent_publishes":%d}`,
		bus, pending, publishes, absent)
}

// goodDaemon is one good side of each judge of a daemon.
func goodDaemon() []side {
	return []side{
		{judge: "unserved-route", good: []string{
			routeAsked("/gpu", "owner", false, false, 404, "not here"), routeAsked("/gpu", "guest", false, false, 404, "not here"),
			otherMethod(405, `,"allow":["GET"]`), getWrote(`"wrote":["seen"],"cache":"seen"`),
		}},
		{judge: "believes-nobody", good: []string{
			trustStart("missing", 0, 0, true), trustStart("unknown", 0, 0, true), trustStart("set", 1, 1, false),
		}},
		{judge: "revert", good: []string{replacement("b", "a", 100, 100)}},
		{judge: "orphans", good: []string{
			stateKinds(`"lock"`), orphanLine("loose", false, true, false), orphanLine("held", true, true, true),
		}},
		{judge: "provider-number", good: []string{
			providerAsked("setup", 1, 2, 0, "reader", false), providerAsked("doctor", 3, 2, 0, "provider", true),
		}},
		{judge: "journal-prefix", good: []string{journalLines(true, 3, 3), journalLines(false, 3, 0)}},
		{judge: "notify-on-change", good: goodPasses()},
		{judge: "keyed-replay", good: []string{
			keyedRoutes(`"/a"`), keyedCall("a", "a", "a", false), keyedCall("a", "a", "a", false),
			keyedCall("b", "b", "a", true),
		}},
		{judge: "old-daemon", good: []string{daemonMet("1", "2", true, "said"), daemonMet("2", "2", true, "nothing")}},
		{judge: "bus-first", good: []string{busStart("missing", 1, 1, 0), busStart("present", 1, 1, 0)}},
	}
}

// TestAJudgeOfADaemonRuleIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a fault of a daemon reads as a run that shows none.
func TestAJudgeOfADaemonRuleIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked,
		proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, at, at+1) }
	}
	add := func(with ...string) func([]string) []string {
		return func(l []string) []string { return append(l, with...) }
	}
	both := func(a, b func([]string) []string) func([]string) []string {
		return func(l []string) []string { return b(a(l)) }
	}
	gone := "a needed item is missing"
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"listed": {"unserved-route", set(0, routeAsked("/gpu", "owner", false, true, 404, "not here")), finding, "is listed"},
		"forbidden": {"unserved-route", both(set(0, routeAsked("/gpu", "owner", false, false, 403, "not here")),
			set(1, routeAsked("/gpu", "guest", false, false, 403, "not here"))), finding, "not answered 404"},
		"another reason": {"unserved-route", set(1, routeAsked("/gpu", "guest", false, false, 404, "no leave")),
			finding, "answered differently"},
		"no unserved route": {"unserved-route", both(set(0, routeAsked("/gpu", "owner", true, true, 200, "")),
			set(1, routeAsked("/gpu", "guest", true, true, 200, ""))), unchecked, "no route that is not served"},
		"one caller":        {"unserved-route", drop(1), unchecked, "from a second caller"},
		"no 405":            {"unserved-route", set(2, otherMethod(404, `,"allow":["GET"]`)), finding, "not answered 405"},
		"no allow":          {"unserved-route", set(2, otherMethod(405, "")), finding, "without Allow"},
		"allow holds it":    {"unserved-route", set(2, otherMethod(405, `,"allow":["GET","PUT"]`)), finding, "names the method"},
		"a GET writes":      {"unserved-route", set(3, getWrote(`"wrote":["seen","note"],"cache":"seen"`)), finding, "more than the cache"},
		"no declared cache": {"unserved-route", set(3, getWrote(`"wrote":["seen"]`)), finding, "more than the cache"},
		"no method asked":   {"unserved-route", drop(2), unchecked, gone},

		"listens":             {"believes-nobody", set(0, trustStart("missing", 1, 0, true)), finding, "listens"},
		"believes":            {"believes-nobody", set(1, trustStart("unknown", 0, 1, true)), finding, "believes somebody"},
		"doctor silent":       {"believes-nobody", set(0, trustStart("missing", 0, 0, false)), finding, "doctor does not name"},
		"set with no listen":  {"believes-nobody", set(2, trustStart("set", 0, 1, false)), refused, "so the others show nothing"},
		"set believes nobody": {"believes-nobody", set(2, trustStart("set", 1, 0, false)), refused, "so the others show nothing"},
		"a start not made":    {"believes-nobody", drop(1), unchecked, "missing: unknown"},

		"not reverted":   {"revert", set(0, replacement("b", "b", 100, 1)), finding, "not running again"},
		"too slow":       {"revert", set(0, replacement("b", "a", 100, 101)), finding, "longer than its window"},
		"no window":      {"revert", set(0, replacement("b", "a", 0, 1)), finding, "no window"},
		"nothing tried":  {"revert", set(0, replacement("a", "a", 100, 1)), refused, "nothing was replaced"},
		"no replacement": {"revert", set(0, stateKinds("")), unchecked, gone},

		"left there":     {"orphans", set(1, orphanLine("loose", false, true, true)), finding, "still there"},
		"owned swept":    {"orphans", set(2, orphanLine("held", true, true, false)), finding, "swept away"},
		"not there":      {"orphans", set(1, orphanLine("loose", false, false, false)), refused, "not there before"},
		"no kind":        {"orphans", set(0, stateKinds("")), refused, "does not name"},
		"nothing listed": {"orphans", func([]string) []string { return []string{stateKinds(""), orphanLine("held", true, true, true)} }, refused, "does not name"},
		"no kind at all": {"orphans", func([]string) []string { return []string{stateKinds("")} }, unchecked, "names no kind"},
		"none loose":     {"orphans", drop(1), unchecked, "one nobody owns"},
		"none owned":     {"orphans", drop(2), unchecked, "one somebody owns"},

		"drawn": {"provider-number", set(0, providerAsked("setup", 1, 2, 1, "reader", false)), finding, "is drawn"},
		"wrong side": {"provider-number", set(0, providerAsked("setup", 1, 2, 0, "provider", false)),
			finding, "older side"},
		"no side":          {"provider-number", set(1, providerAsked("doctor", 3, 2, 0, "none", true)), finding, "older side"},
		"no deploy line":   {"provider-number", set(1, providerAsked("doctor", 3, 2, 0, "provider", false)), finding, "deploy line"},
		"setup matched":    {"provider-number", set(0, providerAsked("setup", 2, 2, 0, "none", false)), unchecked, "another number"},
		"no doctor at all": {"provider-number", drop(1), unchecked, "another number"},

		"no prefix": {"journal-prefix", set(0, journalLines(true, 3, 2)), finding, "has no priority prefix"},
		"a prefix":  {"journal-prefix", set(1, journalLines(false, 3, 1)), finding, "has a priority prefix"},
		"too many":  {"journal-prefix", set(0, journalLines(true, 3, 4)), refused, "than were written"},
		"one case":  {"journal-prefix", drop(1), unchecked, "with a line"},
		"no line":   {"journal-prefix", set(1, journalLines(false, 0, 0)), unchecked, "with a line"},

		"sent unknown": {"notify-on-change", set(1, notifyPass(false, "", "ok", false, 1)), finding, "no change is known"},
		"sent unchanged": {"notify-on-change", set(2, notifyPass(false, "ok", "ok", false, 1)),
			finding, "no change is known"},
		"good at night": {"notify-on-change", set(3, notifyPass(false, "full", "ok", true, 1)), finding, "good is sent"},
		"over limit":    {"notify-on-change", set(5, notifyPass(true, "ok", "full", true, 1)), finding, "than the limit"},
		"bad kept back": {"notify-on-change", add(
			`{"item":"notify-pass","subject":"net","event":"down","day":"2030-01-02","bad":true,"before":"up",` +
				`"now":"down","quiet":true,"sent":0}`), finding, "though the limit has room"},
		"a timer":          {"notify-on-change", set(0, notifySetting(1, 1)), finding, "a timer of its own"},
		"limit 0":          {"notify-on-change", set(0, notifySetting(0, 0)), refused, "the limit is 0"},
		"no unknown":       {"notify-on-change", drop(1), unchecked, "no earlier state"},
		"no unchanged":     {"notify-on-change", drop(2), unchecked, "a pass with no change"},
		"no good at night": {"notify-on-change", drop(3), unchecked, "a good change in quiet hours"},
		"no bad at night": {"notify-on-change", both(set(4, notifyPass(true, "ok", "full", false, 1)),
			set(5, notifyPass(true, "ok", "full", false, 0))), unchecked, "a bad change in quiet hours"},
		"limit not used": {"notify-on-change", drop(5), unchecked, "after the limit is used up"},
		"nothing sent": {"notify-on-change", both(set(4, notifyPass(true, "ok", "full", false, 0)),
			set(5, notifyPass(true, "ok", "full", false, 0))), unchecked, "that was sent"},

		"another outcome": {"keyed-replay", set(2, keyedCall("a", "b", "a", false)), finding, "another outcome"},
		"another state":   {"keyed-replay", set(2, keyedCall("a", "a", "b", false)), finding, "leaves another state"},
		"a repeat refused": {"keyed-replay", set(2, keyedCall("a", "a", "a", true)), finding,
			"refused as a conflict"},
		"no conflict":      {"keyed-replay", set(3, keyedCall("b", "b", "a", false)), finding, "not refused as a conflict"},
		"it writes":        {"keyed-replay", set(3, keyedCall("b", "b", "b", true)), finding, "changes the state"},
		"route unlisted":   {"keyed-replay", set(0, keyedRoutes("")), refused, "does not name"},
		"no repeat":        {"keyed-replay", drop(2), unchecked, "a repeat and another request"},
		"no other":         {"keyed-replay", drop(3), unchecked, "a repeat and another request"},
		"a route uncalled": {"keyed-replay", set(0, keyedRoutes(`"/a","/b"`)), unchecked, "a repeat and another request"},
		"no route":         {"keyed-replay", func([]string) []string { return []string{keyedRoutes("")} }, unchecked, "names no route"},

		"taken for new":    {"old-daemon", set(0, daemonMet("1", "2", true, "nothing")), finding, "taken for the command's own"},
		"replaced":         {"old-daemon", set(0, daemonMet("1", "2", true, "replaced")), fine, ""},
		"refused it":       {"old-daemon", set(0, daemonMet("1", "2", true, "refused")), fine, ""},
		"its own said":     {"old-daemon", set(1, daemonMet("2", "2", true, "said")), finding, "of the same version"},
		"its own replaced": {"old-daemon", set(1, daemonMet("2", "2", true, "replaced")), finding, "of the same version"},
		"its own refused":  {"old-daemon", set(1, daemonMet("2", "2", true, "refused")), finding, "of the same version"},
		"not running":      {"old-daemon", set(0, daemonMet("1", "2", false, "said")), refused, "was not running"},
		"no old one":       {"old-daemon", drop(0), unchecked, "with another version"},
		"no same one":      {"old-daemon", drop(1), unchecked, "with the same version"},

		"published early": {"bus-first", set(0, busStart("missing", 1, 1, 1)), finding, "while the bus is absent"},
		"waits for bus":   {"bus-first", set(0, busStart("missing", 1, 0, 0)), fine, ""},
		"nothing waits":   {"bus-first", set(0, busStart("missing", 0, 0, 0)), refused, "no row waits"},
		"more than all":   {"bus-first", set(0, busStart("missing", 1, 0, 1)), refused, "more publishes"},
		"never publishes": {"bus-first", set(1, busStart("present", 1, 0, 0)), refused, "publishes nothing"},
		"no missing bus":  {"bus-first", drop(0), unchecked, "the bus missing"},
		"no present bus":  {"bus-first", drop(1), unchecked, "the bus present"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			all := goodDaemon()
			j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
			v := judge(t, j, "test", "pass", c.with(slices.Clone(j.good)))
			if v.Answer != c.answer || c.answer != fine && !said(v, c.answer, c.why) {
				t.Errorf("%s: got %+v", name, v)
			}
		})
	}
}

// TestAKindOfTheRuleThatIsNotListedIsSaid: the rule names five kinds of state, and a run may list fewer.
func TestAKindOfTheRuleThatIsNotListedIsSaid(t *testing.T) {
	t.Parallel()
	all := goodDaemon()
	j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "orphans" })]
	v := judge(t, j, "test", "pass", j.good)
	n := 0
	for _, part := range v.Uncompared {
		if part.Why == "a kind of the rule is not listed" {
			n++
		}
	}
	if n != 4 {
		t.Errorf("want 4 kinds said, got %+v", v.Uncompared)
	}
}
