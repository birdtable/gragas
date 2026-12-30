package proof_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

func baseLine(planned, tip, more string) string {
	return fmt.Sprintf(`{"item":"base","ref":"main","planned":%q,"tip":%q%s}`, planned, tip, more)
}

// headedPlan is the plan of docs/checks.md, made for that commit.
func headedPlan(head string) string {
	return strings.Replace(planExample, `"hash"`, `"head":"`+head+`","hash"`, 1)
}

func rebasedLine(change, patch, judged string, again bool) string {
	return fmt.Sprintf(`{"item":"rebased","change":%q,"patch":%q,"judged":%q,"again":%t}`, change, patch, judged, again)
}

func editLine(before, edited, restored, named string) string {
	return fmt.Sprintf(`{"item":"managed-edit","file":"lint.yaml","before":%q,"edited":%q,"restored":%q,"named":[%s]}`, before, edited, restored, named)
}

func protectedLine(more string) string { return `{"item":"protected","what":"a.go"` + more + `}` }

func conflictLine(path, owner, by, more string) string {
	return fmt.Sprintf(`{"item":"conflict","path":%q,"owner":%q,"by":%q%s}`, path, owner, by, more)
}

const (
	rechecked = `,"rechecked":true`
	isScanned = `,"scanned":true`
	inBrowser = `,"browser":true`
)

func scanLine(artifact string, read bool, named int) string {
	return fmt.Sprintf(`{"item":"scan","artifact":%q,"read":%t,"named":%d}`, artifact, read, named)
}

// otherBytes is a scanned artifact of that name with another digest than artifactLine gives.
func otherBytes(name string) string {
	return strings.Replace(artifactLine(name, isScanned), "sha256:a", "sha256:b", 1)
}

func touchedLine(web string) string { return `{"item":"touched","web":[` + web + `]}` }

func servedLine(tree, built, build string, journeys int) string {
	return fmt.Sprintf(`{"item":"served","tree":%q,"built":%q,"build":%q,"journeys":%d}`, tree, built, build, journeys)
}

func namedCheckLine(check string, tests int, kept bool) string {
	return fmt.Sprintf(`{"item":"named-check","check":%q,"tests":%d,"kept":%t}`, check, tests, kept)
}

func purposeLine(tree, verdict string) string {
	return fmt.Sprintf(`{"item":"purpose","given":true,"is_title":false,"tree":%q,"verdict_tree":%q,"tests_first":true}`, tree, verdict)
}

func cleanStamp(tree string) string { return `,"tree":"` + tree + `","dirty":false` }

// goodLanded is one good side of each judge of what a land stands on: its plan, its builds, its reviews and its tests.
func goodLanded() []landSide {
	return []landSide{
		{judge: "plan-current", kind: "land", good: []string{baseLine("c1", "c1", `,"merge_base":"c1"`), headedPlan(madeAt())}},
		{judge: "clean-build", kind: "gate", good: []string{artifactLine("acme", cleanStamp(madeOf())), artifactLine("page", cleanStamp(madeOf()))}},
		{judge: "rebase-kept", kind: "land", good: []string{rebasedLine("a", "p1", "p1", false), rebasedLine("b", "p3", "p2", true)}},
		{judge: "edit-caught", kind: "test", good: []string{editLine("pass", "fail", "pass", `"lint.yaml"`)}},
		{judge: "protected-reviewed", kind: "land", good: []string{protectedLine(`,"reviewers":1`), reviewLine("")}},
		{judge: "conflict-sent", kind: "land", good: []string{
			conflictLine("a.json", "generator", "regenerated", rechecked), conflictLine("b.json", "generator", "regenerated", rechecked),
		}},
		{judge: "artifact-scanned", kind: "release", good: []string{artifactLine("acme", isScanned), scanLine("acme", true, 0)}},
		{judge: "browser-at-land", kind: "land", good: []string{touchedLine(`"web/a.ts"`), checkLine("page", "land", "pass", 3, inBrowser)}},
		{judge: "real-server", kind: "land", good: []string{servedLine(madeOf(), "b-1", "b-1", 4)}},
		{judge: "named-check-ran", kind: "land", good: []string{namedCheckLine("TestA", 1, true), namedCheckLine("TestB", 2, true)}},
		{judge: "purpose-given", kind: "land", good: []string{purposeLine(madeOf(), madeOf())}},
	}
}

// TestAJudgeOfALandedChangeIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a change that lands on a stale plan, a dirty build, another change's verdict or a check that ran no test.
func TestAJudgeOfALandedChangeIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	gone := "a needed item is missing"
	other := strings.Replace(reviewLine(""), madeAt(), madeOf(), 1)
	holdRows(t, map[string]landRow{
		"no base":                {"plan-current", drop(0), isFinding, "names no base"},
		"no plan at a base":      {"plan-current", drop(1), isFinding, "carries no plan"},
		"main moved on":          {"plan-current", set(0, baseLine("c0", "c1", `,"merge_base":"c1"`)), isFinding, "not made at the tip"},
		"no merge base":          {"plan-current", set(0, baseLine("c1", "c1", "")), isFinding, "does not stand on the tip"},
		"another merge base":     {"plan-current", set(0, baseLine("c1", "c1", `,"merge_base":"c0"`)), isFinding, "does not stand on the tip"},
		"a base of no name":      {"plan-current", set(0, baseLine("", "", `,"merge_base":""`)), isFinding, "does not stand on the tip"},
		"a plan of no commit":    {"plan-current", set(1, planExample), isFinding, "another commit"},
		"a plan of another head": {"plan-current", set(1, headedPlan(madeOf())), isFinding, "another commit"},

		"nothing built":            {"clean-build", only(filler3), isUnchecked, gone},
		"a build of no tree":       {"clean-build", set(0, artifactLine("acme", `,"dirty":false`)), isFinding, "names no tree"},
		"builds of two trees":      {"clean-build", set(1, artifactLine("page", cleanStamp(madeAt()))), isFinding, "another tree"},
		"a dirty build":            {"clean-build", swap(1, `"dirty":false`, `"dirty":true`), isFinding, "not shown to be made from a clean tree"},
		"a build silent on it":     {"clean-build", swap(1, `,"dirty":false`, ``), isFinding, "not shown to be made from a clean tree"},
		"a clean build, no stamps": {"clean-build", only(artifactLine("acme", cleanStamp(madeOf()))), isFine, ""},

		"nothing rebased":           {"rebase-kept", only(filler3), isUnchecked, gone},
		"the same patch once more":  {"rebase-kept", set(0, rebasedLine("a", "p1", "p1", true)), isFinding, "judged again"},
		"another patch, not judged": {"rebase-kept", set(1, rebasedLine("b", "p3", "p2", false)), isFinding, "another patch"},

		"no edit":                {"edit-caught", only(filler3), isFinding, "no managed file was edited"},
		"red before the edit":    {"edit-caught", set(0, editLine("fail", "fail", "pass", `"lint.yaml"`)), isFinding, "before the edit"},
		"not run before":         {"edit-caught", set(0, editLine("not-run", "fail", "pass", `"lint.yaml"`)), isFinding, "before the edit"},
		"an edit goes through":   {"edit-caught", set(0, editLine("pass", "pass", "pass", `"lint.yaml"`)), isFinding, "did not fail"},
		"an edit nobody checked": {"edit-caught", set(0, editLine("pass", "not-run", "pass", `"lint.yaml"`)), isFinding, "did not fail"},
		"red once restored":      {"edit-caught", set(0, editLine("pass", "fail", "fail", `"lint.yaml"`)), isFinding, "once the file was restored"},
		"never restored":         {"edit-caught", set(0, editLine("pass", "fail", "not-run", `"lint.yaml"`)), isFinding, "once the file was restored"},
		"no file named":          {"edit-caught", set(0, editLine("pass", "fail", "pass", "")), isFinding, "does not name the file"},
		"another file named":     {"edit-caught", set(0, editLine("pass", "fail", "pass", `"other.yaml"`)), isFinding, "does not name the file"},

		"nothing protected":         {"protected-reviewed", drop(0), isUnchecked, gone},
		"no reviewers said":         {"protected-reviewed", set(0, protectedLine("")), isFinding, "names no reviewer"},
		"no reviewer":               {"protected-reviewed", set(0, protectedLine(`,"reviewers":0`)), isFinding, "names no reviewer"},
		"a path not reviewed":       {"protected-reviewed", drop(1), isFinding, "no passing review"},
		"a review of other paths":   {"protected-reviewed", swap(1, `"a.go"`, `"b.go"`), isFinding, "no passing review"},
		"a review of another":       {"protected-reviewed", set(1, other), isFinding, "no passing review"},
		"a review that says no":     {"protected-reviewed", swap(1, `"pass"`, `"changes"`), isFinding, "no passing review"},
		"a second review says pass": {"protected-reviewed", add(other), isFine, ""},

		"no conflict":               {"conflict-sent", only(filler3), isUnchecked, gone},
		"landing mends by hand":     {"conflict-sent", add(conflictLine("a.go", "hand", "lander", "")), isFinding, "not sent to the builder"},
		"one by hand, all sent":     {"conflict-sent", only(conflictLine("a.go", "hand", "builder", ""), conflictLine("a.json", "generator", "builder", "")), isFine, ""},
		"one by hand, one made":     {"conflict-sent", only(conflictLine("a.go", "hand", "builder", ""), conflictLine("a.json", "generator", "regenerated", rechecked)), isFinding, "not sent to the builder"},
		"a generated one by a hand": {"conflict-sent", set(0, conflictLine("a.json", "generator", "lander", rechecked)), isFinding, "not made again"},
		"a generated one sent":      {"conflict-sent", set(0, conflictLine("a.json", "generator", "builder", rechecked)), isFinding, "not made again"},
		"made again, not checked":   {"conflict-sent", set(1, conflictLine("b.json", "generator", "regenerated", "")), isFinding, "not checked again"},
		"said not checked":          {"conflict-sent", set(1, conflictLine("b.json", "generator", "regenerated", `,"rechecked":false`)), isFinding, "not checked again"},

		"nothing shipped":            {"artifact-scanned", drop(0), isUnchecked, gone},
		"a scan not said":            {"artifact-scanned", set(0, artifactLine("acme", "")), isFinding, "was not scanned"},
		"said not scanned":           {"artifact-scanned", set(0, artifactLine("acme", `,"scanned":false`)), isFinding, "was not scanned"},
		"no scan shown":              {"artifact-scanned", drop(1), isFinding, "no scan of an artifact"},
		"a scan of another":          {"artifact-scanned", set(1, scanLine("page", true, 0)), isFinding, "no scan of an artifact"},
		"a text nobody read":         {"artifact-scanned", set(1, scanLine("acme", false, 0)), isFinding, "was not read"},
		"a scan names a fault":       {"artifact-scanned", set(1, scanLine("acme", true, 2)), isFinding, "names findings"},
		"a second scan's fault":      {"artifact-scanned", add(scanLine("acme", true, 1)), isFinding, "names findings"},
		"two of one name":            {"artifact-scanned", add(otherBytes("acme")), isFinding, "with another digest"},
		"two of one name, two scans": {"artifact-scanned", add(otherBytes("acme"), scanLine("acme", true, 0)), isFinding, "with another digest"},
		"one artifact twice":         {"artifact-scanned", add(artifactLine("acme", isScanned)), isFine, ""},
		"two names, two scans":       {"artifact-scanned", add(otherBytes("page"), scanLine("page", true, 0)), isFine, ""},

		"no paths said":              {"browser-at-land", drop(0), isFinding, "which web paths"},
		"no web path":                {"browser-at-land", only(touchedLine("")), isFine, ""},
		"no check at all of the web": {"browser-at-land", drop(1), isFinding, "no browser check passed"},
		"a check with no browser":    {"browser-at-land", set(1, checkLine("page", "land", "pass", 3, "")), isFinding, "no browser check passed"},
		"said to be no browser":      {"browser-at-land", set(1, checkLine("page", "land", "pass", 3, `,"browser":false`)), isFinding, "no browser check passed"},
		"a browser check fails":      {"browser-at-land", set(1, checkLine("page", "land", "fail", 3, inBrowser)), isFinding, "no browser check passed"},
		"a browser check of nothing": {"browser-at-land", set(1, checkLine("page", "land", "pass", 0, inBrowser)), isFinding, "no browser check passed"},
		"a browser check is skipped": {"browser-at-land", set(1, checkLine("page", "land", "skipped", 0, inBrowser)), isFinding, "no browser check passed"},

		"no server":             {"real-server", only(filler3), isFinding, "no server"},
		"another build":         {"real-server", set(0, servedLine(madeOf(), "b-1", "b-0", 4)), isFinding, "another build"},
		"two builds of no name": {"real-server", set(0, servedLine(madeOf(), "", "", 4)), isFinding, "names no build"},
		"the built one unnamed": {"real-server", set(0, servedLine(madeOf(), "", "b-1", 4)), isFinding, "names no build"},
		"the one that answers":  {"real-server", set(0, servedLine(madeOf(), "b-1", "", 4)), isFinding, "names no build"},
		"no journey":            {"real-server", set(0, servedLine(madeOf(), "b-1", "b-1", 0)), isFinding, "no journey"},
		"a server of no tree":   {"real-server", set(0, servedLine("", "b-1", "b-1", 4)), isFinding, "names no tree"},
		"servers of two trees":  {"real-server", add(servedLine(madeAt(), "b-1", "b-1", 4)), isFinding, "another tree"},

		"no check named":        {"named-check-ran", only(filler3), isFinding, "names no check"},
		"a check of no test":    {"named-check-ran", set(1, namedCheckLine("TestB", 0, true)), isFinding, "ran no test"},
		"a check not kept":      {"named-check-ran", set(1, namedCheckLine("TestB", 2, false)), isFinding, "was not kept"},
		"one named check alone": {"named-check-ran", drop(1), isFine, ""},

		"no purpose":              {"purpose-given", only(filler3), isFinding, "shows no purpose"},
		"none given":              {"purpose-given", swap(0, `"given":true`, `"given":false`), isFinding, "had no purpose"},
		"the title once more":     {"purpose-given", swap(0, `"is_title":false`, `"is_title":true`), isFinding, "only the title"},
		"a verdict of other work": {"purpose-given", set(0, purposeLine(madeOf(), madeAt())), isFinding, "verdict is of another tree"},
		"a verdict of no tree":    {"purpose-given", set(0, purposeLine(madeOf(), "")), isFinding, "verdict is of another tree"},
		"a purpose of no tree":    {"purpose-given", set(0, purposeLine("", "")), isFinding, "names no tree"},
		"purposes of two trees":   {"purpose-given", add(purposeLine(madeAt(), madeAt())), isFinding, "another tree"},
		"tests not first":         {"purpose-given", swap(0, `"tests_first":true`, `"tests_first":false`), isFinding, "tests were not listed first"},
	})
}

// TestAFaultOfALandedChangeIsSaidOnce: what is not there is one fault, and not also a wrong one.
//
// Risk: a missing name read as a stale one, so the wrong thing is mended.
func TestAFaultOfALandedChangeIsSaidOnce(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]landRow{
		"no base":        {"plan-current", drop(0), isFinding, "names no base"},
		"a stale plan":   {"plan-current", set(0, baseLine("c0", "c1", `,"merge_base":"c1"`)), isFinding, "not made at the tip"},
		"no tree":        {"clean-build", set(1, artifactLine("page", `,"dirty":false`)), isFinding, "names no tree"},
		"no build named": {"real-server", set(0, servedLine(madeOf(), "b-1", "", 4)), isFinding, "names no build"},
		"no server tree": {"real-server", add(servedLine("", "b-1", "b-1", 4)), isFinding, "names no tree"},
		"no review":      {"areas-reviewed", only(areaLine("trust", true)), isFinding, "no review holds"},
		"no scan":        {"artifact-scanned", drop(1), isFinding, "no scan of an artifact"},
		"one name twice": {"artifact-scanned", add(otherBytes("acme")), isFinding, "with another digest"},
		"by a hand":      {"conflict-sent", add(conflictLine("a.go", "hand", "builder", "")), isFinding, "not sent to the builder"},
	} {
		s := landOf(c.judge)
		c.with(&s)
		want := 1
		if name == "by a hand" || name == "one name twice" {
			want = 2 // the two generated ones or the two artifacts, each once
		}
		if v := judgeLand(t, s); len(v.Parts) != want || !said(v, c.answer, c.why) {
			t.Errorf("%s: got %+v", name, v)
		}
	}
}

// TestALandedTreeIsTheRuns: each tree a build, a server or a purpose names is the one the run was made on, and an
// example, which knows no tree, is held to one tree alone.
//
// Risk: yesterday's build, server or verdict under a check of today's tree.
func TestALandedTreeIsTheRuns(t *testing.T) {
	t.Parallel()
	for _, judge := range []string{"clean-build", "real-server", "purpose-given"} {
		s := landOf(judge)
		run, ask := heldLand(t, s)
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s on its own tree: got %+v", judge, v)
		}
		for i := range s.good {
			s.good[i] = strings.ReplaceAll(s.good[i], madeOf(), madeAt())
		}
		run, ask = heldLand(t, s)
		if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordFinding, "another tree") || len(v.Parts) != len(s.good) {
			t.Errorf("%s on another tree: got %+v", judge, v)
		}
		run.Run.Tree, ask.Tree, ask.Commit, ask.Beside, ask.Example = "", "", "", nil, true
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s as an example: got %+v", judge, v)
		}
	}
}

// TestALandedItemsAreReadByTheirForm: a patch has an id, a file is edited once, a change is rebased once, and an item
// of a land stands in no other kind of record.
//
// Risk: two patches with no id that read as one patch.
func TestALandedItemsAreReadByTheirForm(t *testing.T) {
	t.Parallel()
	edit := editLine("pass", "fail", "pass", `"lint.yaml"`)
	for name, c := range map[string]struct{ kind, line, want string }{
		"a patch of no id":     {"land", rebasedLine("a", "", "p1", true), "patch: not a label"},
		"a scan of no name":    {"release", scanLine("", true, 0), "artifact: empty"},
		"a check of no name":   {"land", namedCheckLine("", 1, true), "check: empty"},
		"an edit of no file":   {"test", strings.Replace(edit, `"file":"lint.yaml"`, `"file":""`, 1), "file: empty"},
		"a protected nowhere":  {"land", strings.Replace(protectedLine(""), "a.go", "", 1), "what: empty"},
		"a judged one of none": {"land", rebasedLine("a", "p1", "", true), "judged: not a label"},
		"a change twice":       {"land", rebasedLine("a", "p1", "p1", false) + "\n" + rebasedLine("a", "p2", "p2", false), "a second item where one may be"},
		"a file twice":         {"test", edit + "\n" + edit, "a second item where one may be"},
		"another word":         {"test", editLine("pass", "red", "pass", ""), "edited: not one of pass, fail, not-run"},
		"an edit in a land":    {"land", edit, "stands only in a record of kind test"},
		"paths said twice":     {"land", touchedLine("") + "\n" + touchedLine(`"a"`), "a second item where one may be"},
		"paths of a test":      {"test", touchedLine(""), "stands only in a record of kind land"},
		"a server of a test":   {"test", servedLine(madeOf(), "a", "a", 1), "stands only in a record of kind land"},
		"a check of a gate":    {"gate", namedCheckLine("TestA", 1, true), "stands only in a record of kind land"},
		"a purpose of a gate":  {"gate", purposeLine(madeOf(), madeOf()), "stands only in a record of kind land"},
		"a rebase in a gate":   {"gate", rebasedLine("a", "p1", "p1", false), "stands only in a record of kind land"},
	} {
		head := fmt.Sprintf(`{"form":1,"items":%d,"kind":%q,"id":"r","commit":%q,"began":"b","ended":"e","result":"pass","where":{"host":"local"}}`,
			1+strings.Count(c.line, "\n"), c.kind, madeAt())
		if _, err := proof.ReadRecord("record.jsonl", []byte(head+"\n"+c.line+"\n")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
}
