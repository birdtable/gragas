package proof_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func areaLine(name string, protected bool) string {
	return fmt.Sprintf(`{"item":"area","name":%q,"protected":%t}`, name, protected)
}

// reviewLine is a passing review of the commit, with what more it says.
func reviewLine(more string) string {
	return `{"item":"review","by":"reader","head":"` + madeAt() + `","word":"pass","paths":["a.go"]` + more + `}`
}

const reviewed = `,"areas":["core","trust"],"same_session":false,"same_family":false,"counts":"same"`

func anchorLine(kind string, resolved, isNew bool) string {
	return fmt.Sprintf(`{"item":"anchor","kind":%q,"resolved":%t,"new":%t}`, kind, resolved, isNew)
}

func workStepLine(name string, copies, ratchet, repositories int, shared bool) string {
	return fmt.Sprintf(`{"item":"step","name":%q,"copies":%d,"ratchet":%d,"repositories":%d,"shared":%t}`, name, copies, ratchet, repositories, shared)
}

func consumerLine(deadline string, old bool, result string) string {
	return fmt.Sprintf(`{"item":"consumer","migration":"m-1","deadline":%q,"old":%t,"result":%q}`, deadline, old, result)
}

func memberTag(group, tag string) string {
	return fmt.Sprintf(`{"item":"member","group":%q,"tag":%q}`, group, tag)
}

func managedLine(template, found string) string {
	return fmt.Sprintf(`{"item":"managed","template":"sha256:%s","found":"sha256:%s"}`, strings.Repeat(template, 64), strings.Repeat(found, 64))
}

// movedLine is main moved to a commit at that second.
func movedLine(to, at string) string {
	return fmt.Sprintf(`{"item":"moved","to":%q,"at":"2030-01-02T03:04:%sZ"}`, to, at)
}

// goodWork is one good side of each judge of how work is given out, reviewed and shared.
func goodWork() []landSide {
	return []landSide{
		{judge: "guards-applied", kind: "test", good: []string{
			`{"item":"guard","part":"hooks","applied":true}`, managedLine("a", "a"), `{"item":"mode","decided":true}`,
		}},
		{judge: "reaches-named", kind: "land", good: []string{
			`{"item":"traced","writes":4}`, `{"item":"reaches","what":"settings","named":true}`,
		}},
		{judge: "areas-reviewed", kind: "land", good: []string{areaLine("core", false), areaLine("trust", true), reviewLine(reviewed)}},
		{judge: "anchors-resolved", kind: "test", good: []string{
			anchorLine("file", true, false), anchorLine("symbol", false, true), `{"item":"blockers","open":0}`,
		}},
		{judge: "fault-planted", kind: "test", good: []string{`{"item":"fault","check":"TestA","with_plant":"fail"}`}},
		{judge: "copies-fall", kind: "test", good: []string{workStepLine("build", 3, 3, 2, true), workStepLine("notes", 1, 1, 1, false)}},
		{judge: "moved-gated", kind: "land", good: []string{
			movedLine(madeAt(), "09"), reviewLine(""), checkLine("lint", "land", "pass", 3, endedAt("09")),
		}},
		{judge: "old-way-blocked", kind: "test", began: "2030-01-02T23:30:00-01:00", good: []string{
			consumerLine("2030-01-03", true, "pass"), consumerLine("2030-01-02", true, "fail"), consumerLine("2030-01-01", false, "pass"),
		}},
		{judge: "tagged-together", kind: "release", good: []string{memberTag("a", "v1"), memberTag("a", "v1"), memberTag("b", "v2")}},
	}
}

// TestAJudgeOfWorkIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: work that nobody reviewed, that reached further than its ticket, or whose fault can come back, read as held.
func TestAJudgeOfWorkIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	holdRows(t, map[string]landRow{
		"no part of the set": {"guards-applied", drop(0), isFinding, "no part of the set"},
		"a part not applied": {"guards-applied", swap(0, "true", "false"), isFinding, "is not applied"},
		"no managed file":    {"guards-applied", drop(1), isFinding, "no managed file"},
		"another file":       {"guards-applied", set(1, managedLine("a", "b")), isFinding, "differs from its template"},
		"no mode":            {"guards-applied", drop(2), isFinding, "no permission mode"},
		"a mode undecided":   {"guards-applied", swap(2, "true", "false"), isFinding, "no decision"},

		"no trace":             {"reaches-named", drop(0), isFinding, "no write was traced"},
		"an empty trace":       {"reaches-named", swap(0, "4", "0"), isUnchecked, "saw no write"},
		"a reach not named":    {"reaches-named", swap(1, "true", "false"), isFinding, "does not name"},
		"a reach nobody tells": {"reaches-named", set(1, filler3), isFinding, "does not name"},
		"nothing reached":      {"reaches-named", drop(1), isFine, ""},

		"no area":                 {"areas-reviewed", only(reviewLine(reviewed)), isFinding, "names no area"},
		"no review":               {"areas-reviewed", drop(2), isFinding, "no review holds"},
		"an area not reviewed":    {"areas-reviewed", swap(2, `"core",`, ""), isFinding, "no review holds"},
		"another head":            {"areas-reviewed", swap(2, madeAt(), madeOf()), isFinding, "another commit"},
		"another word":            {"areas-reviewed", swap(2, `"pass"`, `"fail"`), isFinding, "is not a pass"},
		"a pass in other letters": {"areas-reviewed", swap(2, `"pass"`, `"Pass"`), isFinding, "is not a pass"},
		"the author's session":    {"areas-reviewed", swap(2, `"same_session":false`, `"same_session":true`), isFinding, "fresh session"},
		"a session not told":      {"areas-reviewed", swap(2, `"same_session":false,`, ""), isFinding, "fresh session"},
		"the author's family":     {"areas-reviewed", swap(2, `"same_family":false`, `"same_family":true`), isFinding, "another model family"},
		"a family not told":       {"areas-reviewed", swap(2, `"same_family":false,`, ""), isFinding, "another model family"},
		"a second of one family":  {"areas-reviewed", add(reviewLine(strings.Replace(reviewed, `"same_family":false`, `"same_family":true`, 1))), isFine, ""},
		"another family elsewhere": {"areas-reviewed", only(areaLine("core", false), areaLine("trust", true),
			reviewLine(strings.Replace(reviewed, `"same_family":false`, `"same_family":true`, 1)), reviewLine(strings.Replace(reviewed, `,"trust"`, "", 1))),
			isFinding, "another model family"},
		"one family, no guard":  {"areas-reviewed", only(areaLine("core", false), reviewLine(strings.Replace(reviewed, `"same_family":false`, `"same_family":true`, 1))), isFine, ""},
		"counts differ":         {"areas-reviewed", swap(2, `"counts":"same"`, `"counts":"differ"`), isFinding, "count that differs"},
		"counts not a finding":  {"areas-reviewed", swap(2, `"counts":"same"`, `"counts":"differ","finding":false`), isFinding, "count that differs"},
		"counts made a finding": {"areas-reviewed", swap(2, `"counts":"same"`, `"counts":"differ","finding":true`), isFine, ""},
		"counts not told":       {"areas-reviewed", swap(2, `,"counts":"same"`, ""), isFinding, "does not say how its count"},

		"no anchor":          {"anchors-resolved", only(`{"item":"blockers","open":0}`), isFinding, "names no anchor"},
		"an anchor nowhere":  {"anchors-resolved", set(0, anchorLine("gate", false, false)), isFinding, "does not resolve"},
		"a new one is there": {"anchors-resolved", set(1, anchorLine("symbol", true, true)), isFinding, "is there already"},
		"no blockers":        {"anchors-resolved", drop(2), isFinding, "no open decision"},
		"a blocker open":     {"anchors-resolved", swap(2, "0", "2"), isFinding, "still open"},

		"no fault":              {"fault-planted", only(filler3), isFinding, "names no fault"},
		"a fault with no check": {"fault-planted", swap(0, `"check":"TestA",`, ""), isFinding, "has no check"},
		"a check passes it":     {"fault-planted", swap(0, `"fail"`, `"pass"`), isFinding, "did not fail"},
		"a check not run":       {"fault-planted", swap(0, `"fail"`, `"not-run"`), isFinding, "did not fail"},

		"no step":             {"copies-fall", only(filler3), isFinding, "names no step"},
		"a copy more":         {"copies-fall", set(0, workStepLine("build", 4, 3, 2, true)), isFinding, "more copies"},
		"a step not shared":   {"copies-fall", set(0, workStepLine("build", 3, 3, 2, false)), isFinding, "not in the shared module"},
		"a copy fewer":        {"copies-fall", set(0, workStepLine("build", 2, 3, 2, true)), isFine, ""},
		"no word of a move":   {"moved-gated", drop(0), isFinding, "where main moved"},
		"moved elsewhere":     {"moved-gated", swap(0, madeAt(), madeOf()), isFinding, "another commit"},
		"moved unreviewed":    {"moved-gated", drop(1), isFinding, "no review"},
		"moved ungated":       {"moved-gated", drop(2), isFinding, "no whole-tree check passed"},
		"moved on a red":      {"moved-gated", add(checkLine("race", "land", "fail", 1, "")), isFinding, "a check failed before the landing"},
		"moved on a red part": {"moved-gated", add(selectedLine("fail", "")), isFinding, "a check failed before the landing"},
		"moved too early":     {"moved-gated", set(0, movedLine(madeAt(), "08")), isFinding, "main moved before the last check ended"},
		"moved before a part": {"moved-gated", add(selectedLine("pass", "10")), isFinding, "main moved before the last check ended"},
		"no end before it":    {"moved-gated", set(2, checkLine("lint", "land", "pass", 3, "")), isFinding, "does not say when it ended"},
		"moved over nothing":  {"moved-gated", set(2, checkLine("lint", "land", "pass", 0, endedAt("05"))), isFinding, "no whole-tree check passed"},
		"moved past a skip":   {"moved-gated", add(selectedLine("skipped", "")), isFine, ""},
		"moved on a cut-off":  {"moved-gated", add(checkLine("race", "land", "cancelled", 1, "")), isFinding, "a check failed before the landing"},

		"no consumer":          {"old-way-blocked", only(filler3), isFinding, "names no consumer"},
		"the old way passes":   {"old-way-blocked", set(1, consumerLine("2030-01-02", true, "pass")), isFinding, "after its deadline"},
		"the old way is stuck": {"old-way-blocked", set(1, consumerLine("2030-01-02", true, "cancelled")), isUnchecked, "cut off"},
		"stuck before the day": {"old-way-blocked", set(0, consumerLine("2030-01-03", true, "cancelled")), isFine, ""},
		"the new way is stuck": {"old-way-blocked", set(2, consumerLine("2030-01-01", false, "cancelled")), isFine, ""},
		"stuck and passing":    {"old-way-blocked", add(consumerLine("2030-01-02", true, "cancelled"), consumerLine("2030-01-02", true, "pass")), isFinding, "after its deadline"},
		"no day to count from": {"old-way-blocked", func(s *landSide) { s.began = "soon" }, isRefused, "began is not a time"},

		"no member":     {"tagged-together", only(filler3), isFinding, "names no module"},
		"another tag":   {"tagged-together", set(1, memberTag("a", "v2")), isFinding, "another tag"},
		"a third apart": {"tagged-together", add(memberTag("a", "v3")), isFinding, "another tag"},
	})
}

// TestADeadlineIsHeldToTheDayOfTheCheck: a run that counts from its own day is not older than 30 days and not from the
// day after.
//
// Risk: one run from before a deadline shows for good that the old way is blocked.
func TestADeadlineIsHeldToTheDayOfTheCheck(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		today  string
		answer proof.RecordAnswer
		why    string
	}{
		"the day it began":  {"2030-01-03", isFine, ""},
		"30 days on":        {"2030-02-02", isFine, ""},
		"31 days on":        {"2030-02-03", isUnchecked, "older than 30 days"},
		"the day before it": {"2030-01-02", isRefused, "began after the day"},
		"no day given":      {"", isUnchecked, "given no day"},
	} {
		run, ask := heldLand(t, landOf("old-way-blocked"))
		ask.Today = c.today
		v := proof.HoldRecorded(run, ask)
		if v.Answer != c.answer || c.why != "" && !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v", name, v)
		}
	}
}

// TestWorksItemsAreReadByTheirForm: words, digests and days are the form's own, and an item of one kind of record
// stands in no other.
//
// Risk: a word the judge does not know reads as one it lets pass.
func TestWorksItemsAreReadByTheirForm(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ kind, line, want string }{
		"no such anchor":     {"test", anchorLine("person", true, false), "kind: not one of file, command, symbol, rule, decision, gate"},
		"no such count":      {"land", reviewLine(`,"counts":"more"`), "counts: not one of same, differ"},
		"no such plant":      {"test", `{"item":"fault","with_plant":"skipped"}`, "with_plant: not one of pass, fail, not-run"},
		"no such result":     {"test", consumerLine("2030-01-02", true, "skipped"), "result: not one of pass, fail, cancelled"},
		"no such day":        {"test", consumerLine("2030-02-30", true, "pass"), "deadline: "},
		"no template":        {"test", strings.Replace(managedLine("a", "b"), "sha256:a", "a", 1), "template: "},
		"no digest found":    {"test", strings.Replace(managedLine("a", "b"), "sha256:b", "b", 1), "found: "},
		"two managed":        {"test", managedLine("a", "a") + "\n" + managedLine("a", "b"), "a second item where one may be"},
		"a part twice":       {"test", `{"item":"guard","part":"a","applied":true}` + "\n" + `{"item":"guard","part":"a","applied":false}`, "a second item where one may be"},
		"an area twice":      {"land", areaLine("a", true) + "\n" + areaLine("a", false), "a second item where one may be"},
		"a step twice":       {"test", workStepLine("a", 1, 1, 1, true) + "\n" + workStepLine("a", 1, 1, 1, true), "a second item where one may be"},
		"two modes":          {"test", `{"item":"mode","decided":true}` + "\n" + `{"item":"mode","decided":false}`, "a second item where one may be"},
		"two moves":          {"land", movedLine("a", "09") + "\n" + movedLine("b", "09"), "a second item where one may be"},
		"a move at no time":  {"land", `{"item":"moved","to":"a"}`, "at: missing"},
		"a member of no tag": {"release", memberTag("a", ""), "tag: empty"},
		"a tag of a space":   {"release", memberTag("a", " "), "tag: empty"},
		"two traces":         {"land", `{"item":"traced","writes":1}` + "\n" + `{"item":"traced","writes":2}`, "a second item where one may be"},
		"two blockers":       {"test", `{"item":"blockers","open":0}` + "\n" + `{"item":"blockers","open":1}`, "a second item where one may be"},
		"an area tested":     {"test", areaLine("a", true), "stands only in a record of kind land"},
		"a member landed":    {"land", memberTag("a", "v1"), "stands only in a record of kind release"},
		"a guard landed":     {"land", `{"item":"guard","part":"a","applied":true}`, "stands only in a record of kind test"},
	} {
		head := fmt.Sprintf(`{"form":1,"items":%d,"kind":%q,"id":"r","commit":%q,"began":"b","ended":"e","result":"pass","where":{"host":"local"}}`,
			1+strings.Count(c.line, "\n"), c.kind, madeAt())
		if _, err := proof.ReadRecord("record.jsonl", []byte(head+"\n"+c.line+"\n")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
}
