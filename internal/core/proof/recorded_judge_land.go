package proof

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/digest"
)

// landJudges is the judges of what a gate, a land or a release run leaves.
func landJudges() []RecordedJudge {
	return []RecordedJudge{
		{"no-helper", []string{"helper", "check"}, judgeNoHelper},
		{"plan-hash", []string{"plan"}, judgePlanHash},
		{"red-no-tag", []string{"tag", "check"}, judgeRedNoTag},
		{"train-gated", []string{"landed", "check"}, judgeTrainGated},
		{"full-list", []string{"registry", "check"}, judgeFullList},
		{"stated-system", []string{"check"}, judgeStatedSystem},
	}
}

// kindsRead is the kinds of record the judge of that name reads: a test's, unless it is one of a gate, a land or a
// release.
func kindsRead(judge string) []string {
	switch judge {
	case "no-helper":
		return []string{"gate"}
	case "reaches-named":
		return []string{"gate", "land"}
	case "old-way-blocked":
		return []string{"gate", "test"}
	case "plan-hash", "train-gated", "areas-reviewed", "moved-gated", "proof-bound", "plan-current", "rebase-kept",
		"protected-reviewed", "conflict-sent", "browser-at-land", "real-server", "named-check-ran", "purpose-given":
		return []string{"land"}
	case "red-no-tag", "tagged-together", "tag-cites-run", "tag-not-local":
		return []string{"release"}
	case "same-bytes", "artifact-scanned":
		return []string{"land", "release"}
	case "full-list", "stated-system", "offline-build":
		return []string{"gate", "land", "release"}
	case "stamped-build", "clean-build":
		return []string{"gate", "land", "release", "test"}
	}
	return []string{"test"}
}

// absent says as a fault that what the rule asks a run to leave is not in its record.
func (b *bench) absent(item, why string) {
	b.say(RecordPart{Answer: RecordFinding, Why: why, Item: item})
}

// inCleanClone finds a run that does not say it was made in a clean clone.
func (b *bench) inCleanClone() {
	if clean, _ := b.record.Where.Flag("clean_clone"); !clean {
		b.say(RecordPart{Answer: RecordFinding, Why: "the run was not made in a clean clone", Line: 1})
	}
}

// red is whether a check ran and did not pass.
func red(check RecordItem) bool {
	return slices.Contains([]string{"fail", "cancelled"}, check.Values.Text("result"))
}

func passed(check RecordItem) bool { return check.Values.Text("result") == "pass" }

func skipped(check RecordItem) bool { return check.Values.Text("result") == "skipped" }

func checkLabel(check RecordItem) []RecordLabel { return labelled("id", check.Values.Text("id")) }

// judgeNoHelper holds the gate to pass in a clean clone with each named helper not there.
func judgeNoHelper(b *bench) {
	b.inCleanClone()
	helpers, checks := b.each("helper"), b.all("check")
	if len(helpers) == 0 {
		b.absent("helper", "no helper is named, so none was shown to be away")
	}
	for _, it := range helpers {
		b.finds(yes(it, "found"), it, labelled("name", it.Values.Text("name")), "the helper was there while the gate ran", 0)
	}
	for _, it := range checks {
		b.finds(red(it), it, checkLabel(it), "a check did not pass without the helper", 0)
	}
	if len(checks) > 0 && !slices.ContainsFunc(checks, passed) {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no check passed", Item: "check"})
	}
}

// planDigest is the digest of a land's plan, over the lines docs/checks.md gives. The length before each free text
// keeps one text from passing for another line.
func planDigest(plan RecordItem) string {
	var s strings.Builder
	text := func(t string) { s.WriteString(strconv.Itoa(len(t)) + ":" + t + "\n") }
	changes := plan.Values.List("changes")
	s.WriteString("plan 1\nchanges " + strconv.Itoa(len(changes)) + "\n")
	for _, c := range changes {
		text(c)
	}
	s.WriteString("rules " + plan.Values.Text("rules") + "\nresult ")
	text(plan.Values.Text("result"))
	return digest.Prefixed([]byte(s.String()))
}

// judgePlanHash holds the plan a land carries to the hash beside it.
func judgePlanHash(b *bench) {
	plan, ok := b.held("plan")
	if !ok {
		b.absent("plan", "the land carries no plan")
		return
	}
	b.finds(plan.Values.Text("hash") != planDigest(plan), plan, nil, "the hash is not the one of this plan", 0)
}

// judgeRedNoTag holds a tag to a release tier that ran in a clean clone with no check of it red.
func judgeRedNoTag(b *bench) {
	tag, ok := b.one("tag")
	if !ok {
		return
	}
	b.inCleanClone()
	ran := false
	for _, it := range b.each("check") {
		if it.Values.Text("tier") != "release" {
			continue
		}
		ran = ran || red(it) || passed(it)
		b.finds(red(it), it, checkLabel(it), "a tag was made though a release check failed", 0)
	}
	b.finds(!ran, tag, nil, "a tag was made and no release check ran", 0)
}

// judgeTrainGated holds every change of a land to have landed after the last check ended, none of them red and one on
// the whole tree passed. A land with no train is one of a change alone.
func judgeTrainGated(b *bench) {
	gated := b.gatedAt()
	train, coupled := b.held("train")
	landed := b.each("landed")
	members := train.Values.List("members")
	b.ran(!coupled || len(members) > 0, train, nil, "the train holds no change")
	if !coupled && len(landed) == 0 {
		b.absent("landed", "no change is shown to have landed")
	}
	for i, it := range landed {
		change := it.Values.Text("change")
		labels := labelled("change", change)
		b.ran(!coupled || slices.Contains(members, change), it, labels, "a change the train does not hold")
		b.finds(!coupled && i > 0, it, labels, "more than one change landed with no train", 0)
		b.finds(it.Values.Text("at") < gated, it, labels, "a change landed before the last check ended", 0)
	}
	for _, change := range beyond(members, valuesOf(landed, "change")) {
		b.finds(true, train, labelled("change", change), "a member has not landed", 0)
	}
}

// gatedAt is when the last check that ran ended, empty where none says so. It finds each that does not say when it
// ended, and what landChecks finds.
func (b *bench) gatedAt() string {
	last := ""
	for _, it := range b.landChecks() {
		ended := it.Values.Text("ended")
		b.finds(ended == "", it, checkLabel(it), "a check does not say when it ended", 0)
		last = max(last, ended)
	}
	return last
}

// landChecks is each check that ran, of the whole tree or of what a change selects. It finds each that is red, and a
// land where none on the whole tree passed over any input.
func (b *bench) landChecks() []RecordItem {
	var ran []RecordItem
	green := false
	for _, it := range b.each("check") {
		if !red(it) && !passed(it) {
			continue
		}
		green = green || passed(it) && it.Values.Text("scope") == "whole" && whole(it, "inputs") > 0
		b.finds(red(it), it, checkLabel(it), "a check failed before the landing", 0)
		ran = append(ran, it)
	}
	if !green {
		b.absent("check", "no whole-tree check passed before the landing")
	}
	return ran
}

// judgeFullList holds a gate to a line for each check of its registry, each with a result its inputs allow, and a run
// of the fast tier alone to name what it skipped.
func judgeFullList(b *bench) {
	registry, ok := b.held("registry")
	if !ok {
		b.absent("registry", "the run names no registry of its checks")
	}
	lines, names := b.all("check"), registry.Values.List("checks")
	fast, skips := false, false
	for _, it := range lines {
		result, inputs := it.Values.Text("result"), whole(it, "inputs")
		b.finds(ok && !slices.Contains(names, it.Values.Text("id")), it, checkLabel(it), "a line of a check the registry lacks", 0)
		b.finds(result == "not_applicable" && inputs != 0, it, checkLabel(it), "a check is not applicable and had inputs", inputs)
		b.finds(result == "pass" && inputs == 0, it, checkLabel(it), "a check passed with no input", 0)
		skips = skips || skipped(it)
		fast = fast || !skipped(it)
	}
	for _, name := range beyond(names, valuesOf(lines, "id")) {
		b.finds(true, registry, labelled("id", name), "a check of the registry has no line", 0)
	}
	for _, it := range lines {
		fast = fast && (skipped(it) || it.Values.Text("tier") == "fast")
	}
	if fast && !skips {
		b.absent("check", "a run of the fast tier names no check it skipped")
	}
	b.gaveResult(lines)
}

// judgeStatedSystem holds each check that gave a result to name its system, and to be on the one its row needs.
func judgeStatedSystem(b *bench) {
	checks := b.all("check")
	ran := b.gaveResult(checks)
	for _, it := range ran {
		system, needs := it.Values.Text("system"), it.Values.Text("needs")
		b.finds(system == "", it, checkLabel(it), "a check names no system", 0)
		b.finds(system != "" && needs != "" && needs != system, it, checkLabel(it), "a check that needs another system than it ran on", 0)
	}
	b.judged(ran)
}

// gaveResult is the checks that were not skipped. Where there are checks and each was skipped, the rule is not checked.
func (b *bench) gaveResult(checks []RecordItem) []RecordItem {
	ran := slices.DeleteFunc(slices.Clone(checks), skipped)
	if len(checks) > 0 && len(ran) == 0 {
		b.say(RecordPart{Answer: RecordNotChecked, Why: "no check gave a result", Item: "check"})
	}
	return ran
}
