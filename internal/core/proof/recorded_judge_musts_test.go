package proof_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func oldRule(id, rest string) string { return fmt.Sprintf(`{"item":"old-rule","id":%q%s}`, id, rest) }

func parityPlant(rule, plant string, old, now bool) string {
	return fmt.Sprintf(`{"item":"parity-plant","rule":%q,"plant":%q,"old":%t,"new":%t}`, rule, plant, old, now)
}

func suiteModule(module, allowed, reached, owns, writes string) string {
	return fmt.Sprintf(`{"item":"suite-module","module":%q,"allowed":[%s],"reached":[%s],"owns":[%s],"writes":[%s]}`,
		module, allowed, reached, owns, writes)
}

func suiteEmptied(module, full, emptied string) string {
	return fmt.Sprintf(`{"item":"suite-emptied","module":%q,"full":%q,"emptied":%q}`, module, full, emptied)
}

func admissionLine(tests string) string {
	return fmt.Sprintf(`{"item":"admission","tests":[%s]}`, tests)
}

// ladderStep is a step of a test; rest is its seed, if any.
func ladderStep(test, step, result, rest string) string {
	return fmt.Sprintf(`{"item":"ladder-step","test":%q,"step":%q,"result":%q%s}`, test, step, result, rest)
}

func goldenLine(path, of, now string, used bool) string {
	return fmt.Sprintf(`{"item":"golden","path":%q,"digest":@%s,"now":@%s,"used":%t}`, path, of, now, used)
}

func memberLine(member string, sampled bool) string {
	return fmt.Sprintf(`{"item":"sampled-member","type":"kind","member":%q,"sampled":%t}`, member, sampled)
}

func platformLine(platform, rest string) string {
	return fmt.Sprintf(`{"item":"platform-set","platform":%q%s}`, platform, rest)
}

func changedAnswer(tests string) string {
	return fmt.Sprintf(`{"item":"changed-answer","answer":"total","tests":%q}`, tests)
}

func fixtureSet(members int, platforms string) string {
	return fmt.Sprintf(`{"item":"fixture-set","members":%d,"platforms":[%s]}`, members, platforms)
}

func tierTime(by, rest string) string {
	return fmt.Sprintf(`{"item":"tier-time","tier":"fast","by":%q%s}`, by, rest)
}

func measuredRelease(measured bool) string {
	return fmt.Sprintf(`{"item":"measured-release","tag":"v1","measured":%t}`, measured)
}

func testReport(days int, levels string, candidates, deleted int) string {
	return fmt.Sprintf(`{"item":"test-report","window_days":%d,"levels":[%s],"candidates":%d,"deleted":%d}`,
		days, levels, candidates, deleted)
}

func levelShare(level string) string {
	return fmt.Sprintf(`{"item":"level-share","level":%q,"code":10,"tests":5}`, level)
}

func candidateLine(rest string) string {
	return fmt.Sprintf(`{"item":"deletion-candidate","test":"a"%s}`, rest)
}

func deletedLine(rest string) string {
	return fmt.Sprintf(`{"item":"deleted-test","test":"b","commit":"c0"%s}`, rest)
}

func editLint(engine string, slow, warm, typed bool, millis int) string {
	return fmt.Sprintf(`{"item":"edit-lint","file":"a.ts","engine":%q,"slow-start":%t,"warm":%t,"typed":%t,"millis":%d}`,
		engine, slow, warm, typed, millis)
}

// goldens is what a caller counts of the golden of the good side of fixtures.
func goldens() proof.RecordFacts {
	return proof.RecordFacts{Files: []proof.RecordedFile{{Path: "out.golden", Digest: digestOf("a")}}}
}

func goodLadder() []string {
	return []string{
		admissionLine(`"a"`),
		ladderStep("a", "build", "pass", ""), ladderStep("a", "file-order", "pass", ""),
		ladderStep("a", "shuffle", "pass", `,"seed":1`), ladderStep("a", "shuffle", "pass", `,"seed":2`),
		ladderStep("a", "break", "fail", ""), ladderStep("a", "budget", "pass", ""), ladderStep("a", "repeat", "pass", ""),
	}
}

func motionLook(reduced bool, running, essential, long int) string {
	return fmt.Sprintf(`{"item":"motion-look","page":"p","state":"s","width":320,"theme":"light","pointer":"fine",`+
		`"reduced":%t,"running":%d,"essential":%d,"long_transitions":%d}`, reduced, running, essential, long)
}

func motionPlant(seen int) string { return fmt.Sprintf(`{"item":"motion-plant","seen":%d}`, seen) }

const listedState = `{"item":"page-state","page":"p","state":"s"}`

func liveList(views, unread string) string {
	return fmt.Sprintf(`{"item":"live-list","views":[%s],"unread":[%s]}`, views, unread)
}

func failedRefresh(view string, kept, marked, age bool) string {
	return fmt.Sprintf(`{"item":"failed-refresh","view":%q,"kept":%t,"marked":%t,"age":%t}`, view, kept, marked, age)
}

func lostConnection(view string, shown, timed, status, blank bool) string {
	return fmt.Sprintf(`{"item":"lost-connection","view":%q,"shown":%t,"time":%t,"status":%t,"blank":%t}`,
		view, shown, timed, status, blank)
}

func unreadValue(view, drawn string, reason bool) string {
	return fmt.Sprintf(`{"item":"unread-value","view":%q,"value":"total","drawn":%q,"reason":%t}`, view, drawn, reason)
}

// goodMusts is one good side of each judge of the must rules.
func goodMusts() []side {
	current := `,"digest":@a,"now":@a`
	return []side{
		{judge: "parity", good: []string{
			oldRule("r1", `,"to":"n1"`), oldRule("r2", `,"dropped":"no longer asked"`), parityPlant("r1", "p", true, true),
		}},
		{judge: "module-suite", good: []string{
			suiteModule("billing", `"store","clock"`, `"store"`, `"bills"`, `"bills"`), suiteEmptied("billing", "pass", "fail"),
		}},
		{judge: "ladder", good: goodLadder()},
		{judge: "fixtures", facts: goldens(), good: []string{
			fixtureSet(1, `"linux"`), goldenLine("out.golden", "a", "a", true), memberLine("one", true),
			platformLine("linux", current), changedAnswer("fail"),
		}},
		{judge: "tier-times", good: []string{tierTime("run", `,"millis":9,"load":0`), measuredRelease(true)}},
		{judge: "test-report", good: []string{
			testReport(30, `"unit"`, 1, 1), levelShare("unit"), candidateLine(`,"why":"no-failure"`),
			deletedLine(`,"reason":"covered by another"`),
		}},
		{judge: "edit-lint", good: []string{editLint("eslint", true, true, false, 1999), editLint("biome", false, false, false, 1)}},
		{judge: "reduced-motion", good: []string{listedState, motionLook(true, 0, 0, 0), motionPlant(1)}},
		{judge: "honest-refresh", good: []string{
			liveList(`"jobs"`, `"jobs"`), failedRefresh("jobs", true, true, true),
			lostConnection("jobs", true, true, true, false), unreadValue("jobs", "unknown", true),
		}},
	}
}

// TestAJudgeOfAMustRuleIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a fault of a must rule reads as a run that shows none.
func TestAJudgeOfAMustRuleIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	const fine, finding, unchecked, refused = proof.RecordNothingFound, proof.RecordFinding, proof.RecordNotChecked, proof.RecordRefused
	set := func(at int, with string) func([]string) []string {
		return func(l []string) []string { l[at] = with; return l }
	}
	drop := func(at int) func([]string) []string {
		return func(l []string) []string { return slices.Delete(l, at, at+1) }
	}
	add := func(with ...string) func([]string) []string {
		return func(l []string) []string { return append(l, with...) }
	}
	other := `,"digest":@a,"now":@b`
	for name, c := range map[string]struct {
		judge  string
		with   func([]string) []string
		answer proof.RecordAnswer
		why    string
	}{
		"a rule that went nowhere":     {"parity", set(0, oldRule("r1", "")), finding, "neither moved"},
		"a rule moved and dropped":     {"parity", set(0, oldRule("r1", `,"to":"n","dropped":"x"`)), refused, "both moved and was dropped"},
		"a plant the new one misses":   {"parity", set(2, parityPlant("r1", "p", true, false)), finding, "does not fire the new one"},
		"a dropped rule's plant":       {"parity", add(parityPlant("r2", "q", true, false)), fine, ""},
		"no plant fired the old":       {"parity", set(2, parityPlant("r1", "p", false, false)), unchecked, "no plant fired"},
		"a rule with no plant":         {"parity", add(oldRule("r3", `,"to":"n3"`)), unchecked, "a needed item is missing"},
		"a plant of no rule":           {"parity", add(parityPlant("r9", "p", true, true)), refused, "does not list"},
		"a reach not allowed":          {"module-suite", set(0, suiteModule("billing", `"clock"`, `"store"`, `"bills"`, "")), finding, "not allowed to"},
		"a table not its own":          {"module-suite", set(0, suiteModule("billing", "", "", `"bills"`, `"users"`)), finding, "does not own"},
		"passes emptied":               {"module-suite", set(1, suiteEmptied("billing", "pass", "pass")), finding, "module emptied"},
		"fails whole":                  {"module-suite", set(1, suiteEmptied("billing", "fail", "fail")), refused, "shows nothing"},
		"a module not emptied":         {"module-suite", add(suiteModule("users", "", "", "", "")), unchecked, "a needed item is missing"},
		"an emptied module not listed": {"module-suite", add(suiteEmptied("users", "pass", "fail")), refused, "does not list"},
		"passes broken":                {"ladder", set(5, ladderStep("a", "break", "pass", "")), finding, "code broken"},
		"nothing breaks it":            {"ladder", set(5, ladderStep("a", "break", "none", "")), fine, ""},
		"a step fails":                 {"ladder", set(1, ladderStep("a", "build", "fail", "")), finding, "step of the test fails"},
		"no result elsewhere":          {"ladder", set(1, ladderStep("a", "build", "none", "")), refused, "is not break"},
		"a shuffle with no seed":       {"ladder", add(ladderStep("a", "shuffle", "pass", "")), refused, "no seed"},
		"one seed":                     {"ladder", drop(4), unchecked, "fewer than two seeds"},
		"a step left out":              {"ladder", drop(6), unchecked, "a needed item is missing"},
		"a step twice":                 {"ladder", add(ladderStep("a", "build", "pass", `,"seed":3`)), refused, "taken once"},
		"a test not admitted":          {"ladder", add(ladderStep("z", "build", "pass", "")), refused, "does not name"},
		"no test admitted":             {"ladder", set(0, admissionLine("")), unchecked, "names no test"},
		"an old golden":                {"fixtures", set(1, goldenLine("out.golden", "a", "b", true)), finding, "writes now"},
		"a golden not HEAD's":          {"fixtures", set(1, goldenLine("out.golden", "b", "b", true)), refused, "not the file's"},
		"a golden unused":              {"fixtures", set(1, goldenLine("out.golden", "a", "a", false)), fine, ""},
		"a member not sampled":         {"fixtures", set(2, memberLine("one", false)), finding, "in no sample"},
		"a platform with no digest":    {"fixtures", set(3, platformLine("linux", `,"now":@a`)), finding, "missing or old"},
		"a platform with neither":      {"fixtures", set(3, platformLine("linux", "")), finding, "missing or old"},
		"an old platform":              {"fixtures", set(3, platformLine("linux", other)), finding, "missing or old"},
		"a platform with no item":      {"fixtures", set(0, fixtureSet(1, `"linux","darwin"`)), unchecked, "a needed item is missing"},
		"a platform not listed":        {"fixtures", add(platformLine("plan9", other)), refused, "does not list"},
		"fewer members":                {"fixtures", set(0, fixtureSet(2, `"linux"`)), unchecked, "a needed item is missing"},
		"more members":                 {"fixtures", add(memberLine("two", true)), refused, "more sampled members"},
		"an answer no test sees":       {"fixtures", set(4, changedAnswer("pass")), finding, "answer changed"},
		"no time":                      {"tier-times", set(0, tierTime("run", `,"load":1`)), finding, "time is not there"},
		"no load":                      {"tier-times", set(0, tierTime("run", `,"millis":9`)), finding, "neither the load"},
		"processor time alone":         {"tier-times", set(0, tierTime("release", `,"millis":9,"cpu_millis":4`)), fine, ""},
		"by a timer":                   {"tier-times", set(0, tierTime("timer", `,"millis":9,"load":1`)), finding, "timer of its own"},
		"a release not measured":       {"tier-times", set(1, measuredRelease(false)), finding, "not measured"},
		"no day":                       {"test-report", set(0, testReport(0, `"unit"`, 1, 1)), finding, "no day"},
		"a share of no level":          {"test-report", set(0, testReport(30, "", 1, 1)), refused, "does not list"},
		"no level": {"test-report", func(l []string) []string {
			return slices.Delete(set(0, testReport(30, "", 1, 1))(l), 1, 2)
		}, unchecked, "names no level"},
		"a level with no share":        {"test-report", set(0, testReport(30, `"unit","e2e"`, 1, 1)), finding, "no share"},
		"a candidate with no why":      {"test-report", set(2, candidateLine("")), finding, "no why"},
		"a deletion with no reason":    {"test-report", set(3, deletedLine("")), finding, "no reason"},
		"an empty reason":              {"test-report", set(3, deletedLine(`,"reason":""`)), finding, "no reason"},
		"candidates miscounted":        {"test-report", drop(2), refused, "candidates is not"},
		"deletions miscounted":         {"test-report", drop(3), refused, "deleted is not"},
		"two seconds":                  {"edit-lint", set(0, editLint("oxlint", false, false, false, 2000)), finding, "2 seconds"},
		"types checked":                {"edit-lint", set(0, editLint("oxlint", false, false, true, 1)), finding, "checks types"},
		"an animation runs":            {"reduced-motion", set(1, motionLook(true, 1, 0, 0)), finding, "not marked essential"},
		"essential and long":           {"reduced-motion", set(1, motionLook(true, 0, 2, 3)), fine, ""},
		"motion not reduced":           {"reduced-motion", set(1, motionLook(false, 0, 0, 0)), refused, "less motion asked"},
		"a plant not seen":             {"reduced-motion", set(2, motionPlant(0)), unchecked, "cannot see"},
		"a state with no look":         {"reduced-motion", add(`{"item":"page-state","page":"q","state":"s"}`), unchecked, "a needed item is missing"},
		"data dropped":                 {"honest-refresh", set(1, failedRefresh("jobs", false, true, true)), finding, "drops the last data"},
		"not marked stale":             {"honest-refresh", set(1, failedRefresh("jobs", true, false, true)), finding, "not marked stale"},
		"no age":                       {"honest-refresh", set(1, failedRefresh("jobs", true, true, false)), finding, "shows no age"},
		"loss not shown":               {"honest-refresh", set(2, lostConnection("jobs", false, true, true, false)), finding, "is not shown"},
		"loss with no time":            {"honest-refresh", set(2, lostConnection("jobs", true, false, true, false)), finding, "has no time"},
		"loss with no status":          {"honest-refresh", set(2, lostConnection("jobs", true, true, false, false)), finding, "no status region"},
		"loss blanks the view":         {"honest-refresh", set(2, lostConnection("jobs", true, true, true, true)), finding, "view blank"},
		"unread drawn empty":           {"honest-refresh", set(3, unreadValue("jobs", "empty", true)), finding, "as if it was"},
		"unread drawn as a value":      {"honest-refresh", set(3, unreadValue("jobs", "value", true)), finding, "as if it was"},
		"unknown with no reason":       {"honest-refresh", set(3, unreadValue("jobs", "unknown", false)), finding, "no reason"},
		"no view":                      {"honest-refresh", func([]string) []string { return []string{liveList("", "")} }, unchecked, "names no view"},
		"nothing unread":               {"honest-refresh", func(l []string) []string { l[0] = liveList(`"jobs"`, ""); return l[:3] }, fine, ""},
		"an unread view not listed":    {"honest-refresh", set(0, liveList(`"jobs"`, `"jobs","runs"`)), refused, "not among the views"},
		"a view not listed":            {"honest-refresh", add(failedRefresh("runs", true, true, true)), refused, "does not name"},
		"an unread value not listed":   {"honest-refresh", set(0, liveList(`"jobs"`, "")), refused, "does not name"},
		"a view with no failure":       {"honest-refresh", set(0, liveList(`"jobs","runs"`, `"jobs"`)), unchecked, "a needed item is missing"},
		"an unread view with no value": {"honest-refresh", drop(3), unchecked, "a needed item is missing"},
		"slow and cold":                {"edit-lint", set(0, editLint("eslint", true, false, false, 1)), finding, "starts anew"},
	} {
		all := goodMusts()
		j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == c.judge })]
		j.good = c.with(j.good)
		v := judge(t, j, "test", "pass", j.good)
		if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v, want %d: %s", name, v, c.answer, c.why)
		}
	}
}

// TestCitedFilesTooLargeAreRefused: where the files a record names were not read for their size, no golden passes.
func TestCitedFilesTooLargeAreRefused(t *testing.T) {
	t.Parallel()
	all := goodMusts()
	j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "fixtures" })]
	j.facts = proof.RecordFacts{TooLarge: true}
	if v := judge(t, j, "test", "pass", j.good); !said(v, proof.RecordRefused, "over 64 MiB") {
		t.Errorf("got %+v", v)
	}
}

// TestMotionThatIsAllowedIsSaidBeside: what is marked essential and each long transition are counted, not found.
func TestMotionThatIsAllowedIsSaidBeside(t *testing.T) {
	t.Parallel()
	all := goodMusts()
	j := all[slices.IndexFunc(all, func(s side) bool { return s.judge == "reduced-motion" })]
	v := judge(t, j, "test", "pass", []string{listedState, motionLook(true, 0, 2, 3), motionPlant(1)})
	want := map[string]int64{"animations marked essential": 2, "transitions over 0.01 s": 3}
	for _, part := range v.Uncompared {
		if n, ok := want[part.Why]; ok && n == part.Count {
			delete(want, part.Why)
		}
	}
	if len(want) > 0 {
		t.Errorf("not said beside the answer: %v in %+v", want, v.Uncompared)
	}
}
