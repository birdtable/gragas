package proof

// selectJudges is the judges of how a project chooses the tests it runs.
func selectJudges() []RecordedJudge {
	return []RecordedJudge{
		{"tier-run", []string{"tier-run"}, judgeTierRun},
		{"planner-cases", []string{"planner-case"}, judgePlannerCases},
		{"run-once", []string{"run"}, judgeRunOnce},
		{"skips", []string{"skip"}, judgeSkips},
		{"oracle", []string{"oracle"}, judgeOracle},
		{"release-full", []string{"release-run"}, judgeReleaseFull},
		{"release-verdict", []string{"release"}, judgeReleaseVerdict},
		{"unseen-inputs", []string{"unseen-inputs"}, judgeUnseenInputs},
		{"selector-change", []string{"selector-change"}, judgeSelectorChange},
		{"cache-units", []string{"unit"}, judgeCacheUnits},
		{"page-receipts", []string{"receipt", "shared"}, judgePageReceipts},
		{"exit-class", []string{"attempt"}, judgeExitClass},
	}
}

// judgeCacheUnits holds each reused unit to a key that sees every input and computes again to the same, and each
// unit with a change planted where the cache cannot see to a run.
func judgeCacheUnits(b *bench) {
	items := b.all("unit")
	var reused []RecordItem
	planted := false
	for _, it := range items {
		if yes(it, "planted") {
			planted = true
			labels := labelled("unit", it.Values.Text("unit"))
			b.ran(whole(it, "unseen_inputs") > 0, it, labels, "a change is planted and no input is unseen")
			b.finds(yes(it, "reused"), it, labels, "a unit with a planted change was reused", 0)
		}
		if !yes(it, "reused") {
			continue
		}
		reused = append(reused, it)
		labels := labelled("unit", it.Values.Text("unit"))
		unseen := whole(it, "unseen_inputs")
		b.finds(unseen > 0, it, labels, "reused with inputs its key does not see", unseen)
		b.finds(it.Values.Text("key") != it.Values.Text("recomputed"), it, labels, "reused under a key that does not compute again", 0)
	}
	if len(items) > 0 && len(reused) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no unit was reused", Item: "unit"})
	}
	if len(items) > 0 && !planted {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no unit has a planted change", Item: "unit"})
	}
	b.judged(reused)
}

// judgePageReceipts holds each page's receipt to a check that passed and, where reused, to a closure that stands.
func judgePageReceipts(b *bench) {
	items := b.all("receipt")
	for _, it := range items {
		labels := append(labelled("page", it.Values.Text("page")), labelled("check", it.Values.Text("check"))...)
		moved := yes(it, "reused") && it.Values.Text("now") != it.Values.Text("closure")
		b.finds(moved, it, labels, "reused after what it covers moved", 0)
		b.finds(it.Values.Text("result") == "fail", it, labels, "the check failed", 0)
	}
	b.sharedSelects(items)
	b.judged(items)
}

// sharedSelects holds a change to a shared item to every page, and every page to a receipt of each check.
func (b *bench) sharedSelects(receipts []RecordItem) {
	held := map[[2]string]bool{}
	var checks []string
	for _, it := range receipts {
		check := it.Values.Text("check")
		held[[2]string{it.Values.Text("page"), check}] = true
		checks = append(checks, beyond([]string{check}, checks)...)
	}
	for _, it := range b.all("shared") {
		pages := it.Values.List("pages")
		labels := labelled("name", it.Values.Text("name"))
		b.ran(len(pages) > 0, it, labels, "it names no page")
		b.finds(!sameSet(it.Values.List("chosen"), pages), it, labels, "a shared item did not select every page", 0)
		for _, page := range pages {
			for _, check := range checks {
				b.finds(!held[[2]string{page, check}], it, append(labelled("page", page), labelled("check", check)...),
					"a page has no receipt of a check", 0)
			}
		}
	}
}

// judgeExitClass holds a run that failed with every test passing to the class infrastructure, given before anything
// is run again. The order is the record's.
func judgeExitClass(b *bench) {
	var green, unclassed RecordItem
	shown, waiting, open := false, false, false
	given := func(classed bool) {
		b.finds(waiting && !classed, green, nil, "it is not classed infrastructure", 0)
		waiting = false
	}
	b.all("attempt")
	for _, it := range b.record.Items {
		switch it.Name {
		case "classed":
			infrastructure := it.Values.Text("class") == "infrastructure"
			given(infrastructure)
			open = open && !infrastructure
		case "rerun":
			given(false)
			unclassed = it
			b.finds(open, unclassed, nil, "run again before the class infrastructure was given", 0)
		case "attempt":
			given(false)
			if whole(it, "passed") > 0 && whole(it, "failed") == 0 && whole(it, "exit") != 0 {
				green, shown, waiting, open = it, true, true, true
			}
		}
	}
	given(false)
	if len(b.each("attempt")) > 0 && !shown {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no attempt failed with every test passing", Item: "attempt"})
	}
}

// judgeUnseenInputs wants every unit whose input the planner does not see to run after a change elsewhere, and one
// such unit shown.
func judgeUnseenInputs(b *bench) {
	items := b.all("unseen-inputs")
	shown := false
	for _, it := range items {
		unseen, changed := it.Values.List("unseen"), it.Values.List("changed")
		b.ran(len(changed) > 0, it, nil, "nothing changed")
		if len(unseen) == 0 {
			continue
		}
		shown = true
		files := it.Values.List("files")
		b.ran(len(files) > 0, it, nil, "it names no file of the unseen units")
		b.ran(len(beyond(files, changed)) == len(beyond(files, nil)), it, nil, "a file of an unseen unit changed")
		b.finds(len(beyond(unseen, it.Values.List("ran"))) > 0, it, nil, "a unit with an unseen input did not run", 0)
	}
	if len(items) > 0 && !shown {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no unit with an unseen input is named", Item: "unseen-inputs"})
	}
}

// judgeSelectorChange holds a change to each part of the selector to a run of every test.
func judgeSelectorChange(b *bench) {
	items := b.all("selector-change")
	seen := map[string]bool{}
	for _, it := range items {
		part := it.Values.Text("part")
		seen[part] = true
		labels := labelled("part", part)
		chosen, all := it.Values.List("chosen"), it.Values.List("all")
		b.ran(len(all) > 0, it, labels, "no test to choose from")
		b.ran(len(it.Values.List("changed")) > 0, it, labels, "nothing changed")
		b.ran(len(beyond(chosen, all)) == 0, it, labels, "a chosen test is not among all")
		b.finds(!sameSet(chosen, all), it, labels, "a change to the selector did not choose everything", 0)
	}
	for _, part := range selectorParts() {
		if len(items) > 0 && !seen[part] {
			b.missing("selector-change", nil, "part "+part)
		}
	}
}

// judgeOracle holds the selector as it is now to a judging that deleted something and missed nothing.
func judgeOracle(b *bench) {
	for _, it := range b.all("oracle") {
		corpus, misses := whole(it, "corpus"), whole(it, "misses")
		b.ran(corpus > 0, it, nil, "nothing was deleted, so nothing was shown")
		b.finds(it.Values.Text("judged") != it.Values.Text("selector"), it, nil, "the selector as it is now was not judged", 0)
		b.finds(misses > 0, it, nil, "the oracle counted a miss", misses)
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "the size of the corpus", Item: it.Name, Line: it.Line, Count: corpus,
		})
	}
}

// judgeReleaseFull wants a full run among any three releases in a row, in the record's order.
func judgeReleaseFull(b *bench) {
	items := b.all("release-run")
	if len(items) == 0 {
		return
	}
	selected, full := 0, false
	seen := map[string]bool{}
	for _, it := range items {
		tag := it.Values.Text("tag")
		b.ran(tag != "", it, nil, "it names no tag")
		b.ran(!seen[tag], it, labelled("tag", tag), "a tag stands twice")
		seen[tag] = true
		if yes(it, "full") {
			selected, full = 0, true
			continue
		}
		selected++
		b.finds(selected == 3, it, labelled("tag", it.Values.Text("tag")), "three releases in a row ran no full run", 0)
	}
	if !full && len(items) < 3 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "fewer than three releases and none ran in full", Item: "release-run"})
	}
	b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
		Why: "the releases are the run's own word, not git's tags", Item: "release-run",
	})
}

// judgeReleaseVerdict holds a release that did not run everything to a full verdict of its own tree.
func judgeReleaseVerdict(b *bench) {
	it, ok := b.one("release")
	if !ok {
		return
	}
	tree := it.Values.Text("tree")
	labels := labelled("tag", it.Values.Text("tag"))
	b.ran(it.Values.Text("tag") != "", it, nil, "it names no tag")
	b.ran(tree != "", it, labels, "it names no tree")
	if yes(it, "full") {
		return
	}
	b.finds(it.Values.Text("verdict_tree") != tree, it, labels, "no verdict of the released tree", 0)
	b.finds(!yes(it, "verdict_full"), it, labels, "the verdict is not of a full run", 0)
	if it.Values.Text("plan") == "" {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "no plan since the last tag is recorded", Item: it.Name, Line: it.Line,
		})
	}
}

// all is every item of a name; where there is none, the rule is not checked.
func (b *bench) all(name string) []RecordItem {
	items := b.each(name)
	if len(items) == 0 {
		b.missing(name, nil, "")
	}
	return items
}

// judged says beside the answer how many items were judged, so that one does not read as a whole run.
func (b *bench) judged(items []RecordItem) {
	if len(items) > 0 {
		b.verdict.Uncompared = append(b.verdict.Uncompared, RecordPart{
			Why: "items judged", Item: items[0].Name, Count: int64(len(items)),
		})
	}
}

// judgeTierRun holds what each tier ran to what the planner chose, or to every test there is.
func judgeTierRun(b *bench) {
	for _, it := range b.all("tier-run") {
		chosen, all, ran := it.Values.List("chosen"), it.Values.List("all"), it.Values.List("ran")
		labels := labelled("tier", it.Values.Text("tier"))
		b.ran(len(all) > 0, it, labels, "no test to choose from")
		b.ran(len(beyond(chosen, all)) == 0, it, labels, "a chosen test is not among all")
		b.ran(len(beyond(ran, all)) == 0, it, labels, "a test that ran is not among all")
		if len(ran) == 0 {
			b.say(RecordPart{Answer: RecordNotChecked, Why: "no test ran", Item: it.Name, Line: it.Line, Labels: labels})
			continue
		}
		b.finds(!sameSet(ran, chosen) && !sameSet(ran, all), it, labels, "ran neither what was chosen nor everything", 0)
	}
}

// judgePlannerCases holds each planted condition to a full run that says why, and wants every condition planted.
func judgePlannerCases(b *bench) {
	items := b.all("planner-case")
	if len(items) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, it := range items {
		condition := it.Values.Text("condition")
		seen[condition] = true
		labels := labelled("condition", condition)
		b.finds(!yes(it, "full"), it, labels, "not everything ran", 0)
		b.finds(it.Values.Text("why") == "", it, labels, "it does not say why", 0)
	}
	for _, condition := range plannerConditions() {
		if !seen[condition] {
			b.missing("planner-case", nil, "condition "+condition)
		}
	}
}

// judgeRunOnce holds each unit to one run on one tree and one system, runs for admission not counted.
func judgeRunOnce(b *bench) {
	type once struct{ unit, tree, system string }
	seen := map[once]bool{}
	items := b.all("run")
	var counted []RecordItem
	for _, it := range items {
		at := once{it.Values.Text("unit"), it.Values.Text("tree"), it.Values.Text("system")}
		labels := labelled("unit", at.unit)
		b.ran(at.tree != "", it, labels, "it names no tree")
		if yes(it, "admission") {
			continue
		}
		b.finds(seen[at], it, labels, "ran twice on the same tree and system", 0)
		seen[at] = true
		counted = append(counted, it)
	}
	if len(items) > 0 && len(counted) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "every run is one for admission", Item: "run"})
	}
	b.judged(counted)
}

// judgeSkips holds each skipped unit to a tree, a reason and, where it did not change, the inputs compared.
func judgeSkips(b *bench) {
	items := b.all("skip")
	for _, it := range items {
		why := it.Values.Text("why")
		labels := labelled("unit", it.Values.Text("unit"))
		b.ran(it.Values.Text("tree") != "", it, labels, "it names no tree")
		b.finds(why == "", it, labels, "skipped with no reason", 0)
		b.finds(why == "unchanged" && len(it.Values.List("inputs")) == 0, it, labels,
			"skipped as unchanged with no inputs compared", 0)
	}
	b.judged(items)
}
