package proof

import "slices"

// mustJudges is the judges of the must rules that are shown by a run and by no other judge.
func mustJudges() []RecordedJudge {
	return []RecordedJudge{
		{"parity", []string{"old-rule", "parity-plant"}, judgeParity},
		{"module-suite", []string{"suite-module", "suite-emptied"}, judgeModuleSuite},
		{"ladder", []string{"admission", "ladder-step"}, judgeLadder},
		{"fixtures", []string{"fixture-set", "golden", "sampled-member", "platform-set", "changed-answer"}, judgeFixtures},
		{"tier-times", []string{"tier-time", "measured-release"}, judgeTierTimes},
		{"test-report", []string{"test-report"}, judgeTestReport},
		{"edit-lint", []string{"edit-lint"}, judgeEditLint},
		{"reduced-motion", []string{"page-state", "motion-look", "motion-plant"}, judgeReducedMotion},
		{"honest-refresh", []string{"live-list", "failed-refresh", "lost-connection", "unread-value"}, judgeHonestRefresh},
	}
}

// valuesOf is the value of key of each item.
func valuesOf(items []RecordItem, key string) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Values.Text(key)
	}
	return out
}

// judgeParity holds each rule of a replaced check to where it went, and each plant to still fire under the new one.
func judgeParity(b *bench) {
	rules, plants := b.all("old-rule"), b.each("parity-plant")
	dropped := map[string]bool{}
	for _, it := range rules {
		id := it.Values.Text("id")
		labels := labelled("id", id)
		to, out := it.Values.Text("to") != "", it.Values.Text("dropped") != ""
		b.finds(!to && !out, it, labels, "an old rule neither moved to another nor was dropped", 0)
		b.ran(!to || !out, it, labels, "an old rule both moved and was dropped")
		dropped[id] = out
	}
	planted, fired := map[string]bool{}, map[string]bool{}
	for _, it := range plants {
		rule := it.Values.Text("rule")
		labels := []RecordLabel{{"rule", rule}, {"plant", it.Values.Text("plant")}}
		out, known := dropped[rule]
		b.ran(known, it, labels, "a plant of a rule the old check does not list")
		planted[rule] = true
		if yes(it, "old") {
			fired[rule] = true
			b.finds(known && !out && !yes(it, "new"), it, labels, "a plant that fired the old rule does not fire the new one", 0)
		}
	}
	for _, it := range rules {
		id := it.Values.Text("id")
		switch {
		case dropped[id] || fired[id]:
		case !planted[id]:
			b.missing("parity-plant", labelled("id", id), "")
		default:
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "no plant fired the old rule", Item: it.Name, Line: it.Line, Labels: labelled("id", id),
			})
		}
	}
	b.judged(rules)
}

// judgeModuleSuite holds each module's own suite to reach and write its own alone, and to fail once emptied.
func judgeModuleSuite(b *bench) {
	modules, emptied := b.all("suite-module"), b.each("suite-emptied")
	names := valuesOf(modules, "module")
	for _, it := range modules {
		labels := labelled("module", it.Values.Text("module"))
		reached := beyond(it.Values.List("reached"), it.Values.List("allowed"))
		b.finds(len(reached) > 0, it, labels, "the suite reaches what it is not allowed to", int64(len(reached)))
		written := beyond(it.Values.List("writes"), it.Values.List("owns"))
		b.finds(len(written) > 0, it, labels, "the suite writes a table its module does not own", int64(len(written)))
		if !slices.Contains(valuesOf(emptied, "module"), it.Values.Text("module")) {
			b.missing("suite-emptied", labels, "")
		}
	}
	for _, it := range emptied {
		labels := labelled("module", it.Values.Text("module"))
		b.ran(slices.Contains(names, it.Values.Text("module")), it, labels, "a module the run does not list")
		b.ran(it.Values.Text("full") == "pass", it, labels, "the whole suite fails, so the emptied run shows nothing")
		b.finds(it.Values.Text("emptied") == "pass", it, labels, "the suite passes with its module emptied", 0)
	}
	b.judged(modules)
}

// judgeLadder holds each new test to have gone through every step, and to have failed once its code was broken.
func judgeLadder(b *bench) {
	admitted, ok := b.one("admission")
	steps := b.all("ladder-step")
	if !ok {
		return
	}
	tests := admitted.Values.List("tests")
	if len(tests) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the admission names no test", Item: admitted.Name, Line: admitted.Line})
		return
	}
	climbed := climb{tests: tests, done: map[[2]string]bool{}, seeds: map[string]map[int64]bool{}}
	for _, it := range steps {
		b.step(it, &climbed)
	}
	for _, test := range tests {
		for _, step := range ladderSteps() {
			if !climbed.done[[2]string{test, step}] {
				b.missing("ladder-step", []RecordLabel{{"test", test}, {"step", step}}, "")
			}
		}
		if climbed.done[[2]string{test, "shuffle"}] && len(climbed.seeds[test]) < 2 {
			b.say(RecordPart{
				Answer: RecordNotChecked, Why: "a test was shuffled with fewer than two seeds", Item: "ladder-step",
				Labels: labelled("test", test),
			})
		}
	}
	b.number("tests that nothing could break", "ladder-step", climbed.unbroken)
	b.judged(steps)
}

// climb is what the steps of the admitted tests have shown so far: the steps taken, the seeds each test was
// shuffled with and how many tests nothing could break.
type climb struct {
	tests    []string
	done     map[[2]string]bool
	seeds    map[string]map[int64]bool
	unbroken int64
}

// step holds one step of a test to what a step may say, and marks it taken.
func (b *bench) step(it RecordItem, c *climb) {
	test, step, result := it.Values.Text("test"), it.Values.Text("step"), it.Values.Text("result")
	labels := []RecordLabel{{"test", test}, {"step", step}}
	b.ran(slices.Contains(c.tests, test), it, labels, "a test the admission does not name")
	b.ran(result != "none" || step == "break", it, labels, "a step with no result that is not break")
	if seed, seeded := it.Values.Whole("seed"); step == "shuffle" {
		b.ran(seeded, it, labels, "a shuffle with no seed")
		if seeded {
			if c.seeds[test] == nil {
				c.seeds[test] = map[int64]bool{}
			}
			c.seeds[test][seed] = true
		}
	} else {
		b.ran(!c.done[[2]string{test, step}], it, labels, "a second item of a step that is taken once")
	}
	c.done[[2]string{test, step}] = true
	switch {
	case step == "break" && result == "none":
		c.unbroken++
	case step == "break":
		b.finds(result == "pass", it, labels, "the test passes with its code broken", 0)
	default:
		b.finds(result == "fail", it, labels, "a step of the test fails", 0)
	}
}

// judgeFixtures holds the goldens to what the code writes now, every member of a type to be sampled, each platform's
// set to be current and the tests to fail for an answer that changed.
func judgeFixtures(b *bench) {
	set, ok := b.one("fixture-set")
	goldens, members, platforms := b.all("golden"), b.each("sampled-member"), b.each("platform-set")
	answers := b.all("changed-answer")
	var unused int64
	for _, it := range goldens {
		labels := labelled("path", it.Values.Text("path"))
		b.cited(it)
		b.finds(it.Values.Text("digest") != it.Values.Text("now"), it, labels, "a golden is not what the code writes now", 0)
		if !yes(it, "used") {
			unused++
		}
	}
	for _, it := range members {
		labels := []RecordLabel{{"type", it.Values.Text("type")}, {"member", it.Values.Text("member")}}
		b.finds(!yes(it, "sampled"), it, labels, "a member of the type is in no sample", 0)
	}
	for _, it := range platforms {
		current := it.Values.Text("digest") != "" && it.Values.Text("digest") == it.Values.Text("now")
		b.finds(!current, it, labelled("platform", it.Values.Text("platform")), "a platform's set is missing or old", 0)
	}
	for _, it := range answers {
		b.finds(it.Values.Text("tests") == "pass", it, labelled("answer", it.Values.Text("answer")),
			"the tests pass with an answer changed", 0)
	}
	if ok {
		listed, held := set.Values.List("platforms"), valuesOf(platforms, "platform")
		for _, it := range platforms {
			platform := it.Values.Text("platform")
			b.ran(slices.Contains(listed, platform), it, labelled("platform", platform), "a platform the set does not list")
		}
		for _, platform := range beyond(listed, held) {
			b.missing("platform-set", labelled("platform", platform), "")
		}
		switch n, want := int64(len(members)), whole(set, "members"); {
		case n < want:
			b.missing("sampled-member", nil, "")
		case n > want:
			b.ran(false, set, nil, "more sampled members than the set says there are")
		}
	}
	b.number("goldens no test uses", "golden", unused)
	b.judged(goldens)
	b.judged(members)
	b.judged(platforms)
	b.judged(answers)
}

// judgeTierTimes holds each tier to be timed by a run, with the load beside it, and each release to be measured.
func judgeTierTimes(b *bench) {
	times, releases := b.all("tier-time"), b.all("measured-release")
	for _, it := range times {
		labels := labelled("tier", it.Values.Text("tier"))
		_, timed := it.Values.Whole("millis")
		_, loaded := it.Values.Whole("load")
		_, used := it.Values.Whole("cpu_millis")
		b.finds(!timed, it, labels, "a tier's time is not there", 0)
		b.finds(!loaded && !used, it, labels, "a tier's time has neither the load nor the processor time", 0)
		b.finds(it.Values.Text("by") == "timer", it, labels, "a tier is timed by a timer of its own", 0)
	}
	for _, it := range releases {
		b.finds(!yes(it, "measured"), it, labelled("tag", it.Values.Text("tag")), "a release is not measured", 0)
	}
	b.judged(times)
	b.judged(releases)
}

// judgeTestReport holds the report on the tests to show each level's share and why a test may go or went.
func judgeTestReport(b *bench) {
	report, ok := b.one("test-report")
	if !ok {
		return
	}
	shares, candidates, deleted := b.each("level-share"), b.each("deletion-candidate"), b.each("deleted-test")
	levels := report.Values.List("levels")
	if len(levels) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the report names no level", Item: report.Name, Line: report.Line})
	}
	b.finds(whole(report, "window_days") == 0, report, nil, "the report looks at no day", 0)
	for _, level := range beyond(levels, valuesOf(shares, "level")) {
		b.finds(true, report, labelled("level", level), "a level has no share", 0)
	}
	for _, it := range shares {
		level := it.Values.Text("level")
		b.ran(slices.Contains(levels, level), it, labelled("level", level), "a level the report does not list")
	}
	b.ran(whole(report, "candidates") == int64(len(candidates)), report, nil, "candidates is not the number of its items")
	b.ran(whole(report, "deleted") == int64(len(deleted)), report, nil, "deleted is not the number of its items")
	for _, it := range candidates {
		b.finds(it.Values.Text("why") == "", it, labelled("test", it.Values.Text("test")), "a candidate says no why", 0)
	}
	for _, it := range deleted {
		b.finds(it.Values.Text("reason") == "", it, labelled("test", it.Values.Text("test")), "a deletion has no reason", 0)
	}
	b.judged(shares)
}

// editLintLimit is the milliseconds a lint of one edit stays under.
const editLintLimit = 2000

// judgeEditLint holds the lint of one edit to be quick, with no type check, and by a warm process where the run
// says that the engine is slow to start.
func judgeEditLint(b *bench) {
	lints := b.all("edit-lint")
	for _, it := range lints {
		engine := it.Values.Text("engine")
		labels := []RecordLabel{{"file", it.Values.Text("file")}, {"engine", engine}}
		b.finds(whole(it, "millis") >= editLintLimit, it, labels, "a lint of one edit takes 2 seconds or more", whole(it, "millis"))
		b.finds(yes(it, "typed"), it, labels, "a lint of one edit checks types", 0)
		b.finds(yes(it, "slow-start") && !yes(it, "warm"), it, labels, "an engine that is slow to start starts anew for one edit", 0)
	}
	b.judged(lints)
}

// judgeReducedMotion holds that nothing runs that is not marked essential, where the reader asked for less motion.
func judgeReducedMotion(b *bench) {
	b.looked("motion-look")
	if plant, ok := b.one("motion-plant"); ok {
		b.shows(whole(plant, "seen") > 0, plant, nil, "the run cannot see an animation")
	}
	looks := b.each("motion-look")
	var essential, long int64
	for _, it := range looks {
		b.ran(yes(it, "reduced"), it, stateOf(it).labels(), "the look was not made with less motion asked for")
		b.over(it, "running", "an animation runs that is not marked essential")
		essential += whole(it, "essential")
		long += whole(it, "long_transitions")
	}
	b.number("animations marked essential", "motion-look", essential)
	b.number("transitions over 0.01 s", "motion-look", long)
	b.judged(looks)
}

// judgeHonestRefresh holds each live view to keep and mark its data when a refresh fails, to show a lost connection
// and to draw a value it could not read as unknown, with the server's reason.
func judgeHonestRefresh(b *bench) {
	list, ok := b.one("live-list")
	failed, lost, unread := b.each("failed-refresh"), b.each("lost-connection"), b.each("unread-value")
	for _, it := range failed {
		labels := labelled("view", it.Values.Text("view"))
		b.finds(!yes(it, "kept"), it, labels, "a failed refresh drops the last data", 0)
		b.finds(!yes(it, "marked"), it, labels, "data that a failed refresh left is not marked stale", 0)
		b.finds(!yes(it, "age"), it, labels, "data that a failed refresh left shows no age", 0)
	}
	for _, it := range lost {
		labels := labelled("view", it.Values.Text("view"))
		b.finds(!yes(it, "shown"), it, labels, "a lost connection is not shown", 0)
		b.finds(!yes(it, "time"), it, labels, "a lost connection has no time", 0)
		b.finds(!yes(it, "status"), it, labels, "a lost connection has no status region", 0)
		b.finds(yes(it, "blank"), it, labels, "a lost connection leaves the view blank", 0)
	}
	for _, it := range unread {
		labels := []RecordLabel{{"view", it.Values.Text("view")}, {"value", it.Values.Text("value")}}
		drawn := it.Values.Text("drawn")
		b.finds(drawn != "unknown", it, labels, "a value that was not read is drawn as if it was", 0)
		b.finds(drawn == "unknown" && !yes(it, "reason"), it, labels, "an unknown value has no reason of the server's", 0)
	}
	if !ok {
		b.all("failed-refresh")
		b.all("lost-connection")
		return
	}
	views, unreads := list.Values.List("views"), list.Values.List("unread")
	if len(views) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "the list names no view", Item: list.Name, Line: list.Line})
	}
	b.ran(len(beyond(unreads, views)) == 0, list, nil, "a view with an unread value is not among the views")
	b.viewItems(views, failed, "failed-refresh")
	b.viewItems(views, lost, "lost-connection")
	b.viewItems(unreads, unread, "unread-value")
	if len(unreads) == 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{Why: "no view is listed with an unread value", Item: list.Name})
	}
	b.judged(failed)
	b.judged(lost)
	b.judged(unread)
}

// viewItems refuses an item of a view the list does not hold, and says each listed view that has no item.
func (b *bench) viewItems(views []string, items []RecordItem, name string) {
	for _, it := range items {
		view := it.Values.Text("view")
		b.ran(slices.Contains(views, view), it, labelled("view", view), "a view the list does not name")
	}
	for _, view := range beyond(views, valuesOf(items, "view")) {
		b.missing(name, labelled("view", view), "")
	}
}
