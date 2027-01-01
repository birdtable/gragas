package proof_test

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// landSide is one judge of what a gate, a land or a release run leaves, with the good side of its pair.
type landSide struct {
	judge, kind string
	// dirty is a run that does not say it was made in a clean clone.
	dirty bool
	// network is what the run says of the network after the dependencies, "" where it says nothing.
	network string
	// began is when the run began, "b" where that is no matter.
	began string
	good  []string
	// facts is what the project says of its files, where a judge holds a digest to one.
	facts proof.RecordFacts
}

// planExample is the fixed example of docs/checks.md: its hash was worked out with shasum, not with gragas.
const planExample = `{"item":"plan","changes":["pr-12","pr-7 é"],` +
	`"rules":"sha256:1111111111111111111111111111111111111111111111111111111111111111","result":"land both",` +
	`"hash":"sha256:` + planHash + `"}`

const planHash = "6c44c0b860069222f16336febd9ffa46adaf7b7dda70fe4ca2c970b7cdb915e1"

func checkLine(id, tier, result string, inputs int, more string) string {
	return fmt.Sprintf(`{"item":"check","id":%q,"tier":%q,"scope":"whole","result":%q,"inputs":%d%s}`, id, tier, result, inputs, more)
}

func endedAt(at string) string { return `,"ended":"2030-01-02T03:04:` + at + `Z"` }

// selectedLine is a check of the tests a change selects, which ended at that second where it says so.
func selectedLine(result, at string) string {
	if at != "" {
		at = endedAt(at)
	}
	return strings.Replace(checkLine("tests", "land", result, 1, at), `"whole"`, `"selected"`, 1)
}

func helperLine(name string, found bool) string {
	return fmt.Sprintf(`{"item":"helper","name":%q,"found":%t}`, name, found)
}

func landedLine(change, at string) string {
	return fmt.Sprintf(`{"item":"landed","change":%q,"at":"2030-01-02T03:04:%sZ"}`, change, at)
}

func trainLine(members string) string {
	return `{"item":"train","members":[` + members + `],"tree":"` + madeOf() + `"}`
}

func tagLine() string { return `{"item":"tag","name":"v1","tree":"` + madeOf() + `","cites":"r-1"}` }

func registryLine(checks string) string { return `{"item":"registry","checks":[` + checks + `]}` }

// goodLand is one good side of each of these judges.
func goodLand() []landSide {
	return []landSide{
		{judge: "no-helper", kind: "gate", good: []string{helperLine("acme", false), checkLine("lint", "full", "pass", 3, "")}},
		{judge: "plan-hash", kind: "land", dirty: true, good: []string{planExample}},
		{judge: "red-no-tag", kind: "release", good: []string{tagLine(), checkLine("race", "release", "pass", 3, "")}},
		{judge: "train-gated", kind: "land", dirty: true, good: []string{
			trainLine(`"a","b"`), checkLine("lint", "land", "pass", 3, endedAt("05")), checkLine("types", "land", "pass", 3, endedAt("09")),
			landedLine("a", "09"), landedLine("b", "10"),
		}},
		{judge: "full-list", kind: "gate", dirty: true, good: []string{
			registryLine(`"lint","race","docs"`), checkLine("lint", "fast", "pass", 3, ""), checkLine("race", "full", "skipped", 0, ""),
			checkLine("docs", "fast", "not_applicable", 0, ""),
		}},
		{judge: "stated-system", kind: "gate", dirty: true, good: []string{
			checkLine("lint", "full", "pass", 3, `,"system":"linux"`), checkLine("menu", "full", "pass", 3, `,"system":"darwin","needs":"darwin"`),
			checkLine("pipe", "full", "skipped", 0, `,"needs":"windows"`),
		}},
	}
}

// landRecord is the side's record, of its own kind.
func landRecord(t *testing.T, s landSide) *proof.Record {
	t.Helper()
	where := `{"host":"local"`
	if !s.dirty {
		where += `,"clean_clone":true`
	}
	if s.network != "" {
		where += `,"network_after_deps":"` + s.network + `"`
	}
	where += "}"
	head := fmt.Sprintf(`{"form":1,"items":%d,"kind":%q,"id":"r","commit":%q,"began":%q,"ended":"e","result":"pass","where":%s}`,
		len(s.good), s.kind, madeAt(), cmp.Or(s.began, "b"), where)
	return readRun(t, head+"\n"+strings.Join(s.good, "\n")+"\n", nil)
}

func judgeLand(t *testing.T, s landSide) proof.RecordVerdict {
	t.Helper()
	v, ok := proof.JudgeRecorded(s.judge, landRecord(t, s), s.facts)
	if !ok {
		t.Fatalf("no judge %s", s.judge)
	}
	return v
}

// everySide is one good side of every judge of these five groups.
func everySide() []landSide {
	return slices.Concat(goodLand(), goodWork(), goodProven(), goodLanded(), goodAgent())
}

func landOf(judge string) landSide {
	all := everySide()
	s := all[slices.IndexFunc(all, func(s landSide) bool { return s.judge == judge })]
	s.good = slices.Clone(s.good)
	return s
}

// landRow is a good side of a judge changed at one place, and what the judge then says.
type landRow struct {
	judge  string
	with   func(*landSide)
	answer proof.RecordAnswer
	why    string
}

const (
	isFine      = proof.RecordNothingFound
	isFinding   = proof.RecordFinding
	isUnchecked = proof.RecordNotChecked
	isRefused   = proof.RecordRefused
)

func holdRows(t *testing.T, rows map[string]landRow) {
	t.Helper()
	for name, c := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := landOf(c.judge)
			c.with(&s)
			v := judgeLand(t, s)
			if v.Answer != c.answer || c.answer != isFine && !said(v, c.answer, c.why) || c.answer == isFine && len(v.Parts) > 0 {
				t.Errorf("got %+v", v)
			}
		})
	}
}

func set(at int, with string) func(*landSide) { return func(s *landSide) { s.good[at] = with } }

func drop(at int) func(*landSide) {
	return func(s *landSide) { s.good = slices.Delete(s.good, at, at+1) }
}

func only(with ...string) func(*landSide) { return func(s *landSide) { s.good = with } }

func add(with ...string) func(*landSide) {
	return func(s *landSide) { s.good = append(s.good, with...) }
}

func dirty(s *landSide) { s.dirty = true }

func swap(at int, from, to string) func(*landSide) {
	return func(s *landSide) {
		if !strings.Contains(s.good[at], from) {
			panic("nothing to change: " + from)
		}
		s.good[at] = strings.Replace(s.good[at], from, to, 1)
	}
}

// TestAJudgeOfALandReadsItsOwnKind: each good side is judged and shows nothing, and the same items in a record of a
// kind the judge does not read are not judged.
//
// Risk: a land run that no judge ever reads, or a test's record taken for a release's.
func TestAJudgeOfALandReadsItsOwnKind(t *testing.T) {
	t.Parallel()
	reads := map[string][]string{
		"no-helper": {"gate"}, "plan-hash": {"land"}, "train-gated": {"land"}, "red-no-tag": {"release"},
		"full-list": {"gate", "land", "release"}, "stated-system": {"gate", "land", "release"},
		"guards-applied": {"test"}, "reaches-named": {"gate", "land"}, "areas-reviewed": {"land"}, "anchors-resolved": {"test"},
		"fault-planted": {"test"}, "copies-fall": {"test"}, "moved-gated": {"land"}, "old-way-blocked": {"gate", "test"},
		"tagged-together": {"release"}, "proof-bound": {"land"}, "tag-cites-run": {"release"}, "tag-not-local": {"release"},
		"offline-build": {"gate", "land", "release"}, "same-bytes": {"land", "release"},
		"stamped-build": {"gate", "land", "release", "test"}, "clean-build": {"gate", "land", "release", "test"},
		"plan-current": {"land"}, "rebase-kept": {"land"}, "edit-caught": {"test"}, "protected-reviewed": {"land"},
		"conflict-sent": {"land"}, "artifact-scanned": {"land", "release"}, "browser-at-land": {"land"}, "real-server": {"land"},
		"named-check-ran": {"land"}, "purpose-given": {"land"},
		"read-first": {"test"}, "lens-planted": {"test"}, "claim-shown": {"test"},
	}
	alone := map[string]string{
		"helper": "gate", "landed": "land", "moved": "land", "area": "land", "member": "release", "guard": "test", "managed": "test",
		"mode": "test", "anchor": "test", "blockers": "test", "fault": "test", "step": "test",
		"rebased": "land", "managed-edit": "test", "touched": "land", "served": "land", "named-check": "land", "purpose": "land",
		"instructions-read": "test", "ticket-read": "test", "anchor-read": "test", "first-change": "test",
		"lens-prompt": "test", "lens-bad": "test", "lens-control": "test", "lens-run": "test",
		"done-claim": "test", "claim-artefact": "test",
	}
	for _, s := range everySide() {
		if v := judgeLand(t, s); v.Answer != proof.RecordNothingFound || len(v.Parts)+len(v.Own) > 0 {
			t.Errorf("%s: got %+v", s.judge, v)
		}
		for _, kind := range []string{"gate", "land", "release", "test"} {
			other := landOf(s.judge)
			other.kind = kind
			for item, only := range alone {
				if only != kind {
					other.good = slices.DeleteFunc(other.good, func(l string) bool { return strings.HasPrefix(l, `{"item":"`+item+`"`) })
				}
			}
			if len(other.good) == 0 {
				other.good = []string{filler3}
			}
			v := judgeLand(t, other)
			if want := !slices.Contains(reads[s.judge], kind); said(v, proof.RecordNotChecked, "another kind") != want {
				t.Errorf("%s of a %s: got %+v, want it unread: %t", s.judge, kind, v, want)
			}
		}
	}
}

// TestAJudgeOfALandIsHeldToEachRow changes a good side of each judge at one place each.
//
// Risk: a change that landed, or a tag that was made, past a gate that did not hold it.
func TestAJudgeOfALandIsHeldToEachRow(t *testing.T) {
	t.Parallel()
	gone := "a needed item is missing"
	holdRows(t, map[string]landRow{
		"not a clean clone":     {"no-helper", dirty, isFinding, "clean clone"},
		"no helper named":       {"no-helper", drop(0), isFinding, "no helper is named"},
		"a helper found":        {"no-helper", add(helperLine("other", true)), isFinding, "helper was there"},
		"a check fails":         {"no-helper", add(checkLine("hook", "fast", "fail", 1, "")), isFinding, "without the helper"},
		"a check is cut off":    {"no-helper", add(checkLine("hook", "fast", "cancelled", 1, "")), isFinding, "without the helper"},
		"no check":              {"no-helper", drop(1), isUnchecked, gone},
		"each check is skipped": {"no-helper", set(1, checkLine("lint", "full", "skipped", 0, "")), isUnchecked, "no check passed"},

		"no plan":           {"plan-hash", only(filler3), isFinding, "no plan"},
		"a change more":     {"plan-hash", swap(0, `"pr-12"`, `"pr-12","pr-13"`), isFinding, "is not the one"},
		"another order":     {"plan-hash", swap(0, `"pr-12","pr-7 é"`, `"pr-7 é","pr-12"`), isFinding, "is not the one"},
		"other rules":       {"plan-hash", swap(0, "sha256:1", "sha256:2"), isFinding, "is not the one"},
		"another result":    {"plan-hash", swap(0, "land both", "land none"), isFinding, "is not the one"},
		"another hash":      {"plan-hash", swap(0, `"hash":"sha256:`+planHash[:1], `"hash":"sha256:`+otherDigit(planHash[:1])), isFinding, "is not the one"},
		"a cut moved":       {"plan-hash", swap(0, `"pr-12","pr-7 é"`, `"pr-1","2pr-7 é"`), isFinding, "is not the one"},
		"no change planned": {"plan-hash", swap(0, `"pr-12","pr-7 é"`, ``), isFinding, "is not the one"},

		"tagged on a red":      {"red-no-tag", add(checkLine("fuzz", "release", "fail", 1, "")), isFinding, "release check failed"},
		"tagged on a cut-off":  {"red-no-tag", add(checkLine("fuzz", "release", "cancelled", 1, "")), isFinding, "release check failed"},
		"tagged on nothing":    {"red-no-tag", drop(1), isFinding, "no release check ran"},
		"tagged on a skip":     {"red-no-tag", set(1, checkLine("race", "release", "skipped", 0, "")), isFinding, "no release check ran"},
		"tagged on no input":   {"red-no-tag", set(1, checkLine("race", "release", "not_applicable", 0, "")), isFinding, "no release check ran"},
		"tagged on a fast run": {"red-no-tag", set(1, checkLine("race", "fast", "pass", 3, "")), isFinding, "no release check ran"},
		"tagged from here":     {"red-no-tag", dirty, isFinding, "clean clone"},
		"a red fast check":     {"red-no-tag", add(checkLine("lint", "fast", "fail", 1, "")), isFine, ""},
		"no tag":               {"red-no-tag", drop(0), isUnchecked, gone},

		"no whole check": {"train-gated", only(trainLine(`"a"`), landedLine("a", "09")), isFinding, "no whole-tree check passed"},
		"a whole one of nothing": {"train-gated", only(trainLine(`"a"`), landedLine("a", "09"),
			checkLine("lint", "land", "pass", 0, endedAt("05"))), isFinding, "no whole-tree check passed"},
		"a selected one": {"train-gated", only(trainLine(`"a"`), landedLine("a", "09"),
			strings.Replace(checkLine("lint", "land", "pass", 3, endedAt("05")), "whole", "selected", 1)), isFinding, "no whole-tree check passed"},
		"a whole one fails":      {"train-gated", add(checkLine("race", "land", "fail", 3, endedAt("05"))), isFinding, "a check failed before the landing"},
		"a whole one is cut":     {"train-gated", add(checkLine("race", "land", "cancelled", 3, endedAt("05"))), isFinding, "a check failed before the landing"},
		"an end not said":        {"train-gated", add(checkLine("race", "land", "pass", 3, "")), isFinding, "does not say when it ended"},
		"a selected one fails":   {"train-gated", add(selectedLine("fail", "05")), isFinding, "a check failed before the landing"},
		"a selected one is cut":  {"train-gated", add(selectedLine("cancelled", "05")), isFinding, "a check failed before the landing"},
		"a selected one runs on": {"train-gated", add(selectedLine("pass", "11")), isFinding, "landed before"},
		"a selected end unsaid":  {"train-gated", add(selectedLine("pass", "")), isFinding, "does not say when it ended"},
		"a selected one passed":  {"train-gated", add(selectedLine("pass", "09")), isFine, ""},
		"a selected one skipped": {"train-gated", add(selectedLine("skipped", "")), isFine, ""},
		"a member not landed":    {"train-gated", drop(4), isFinding, "member has not landed"},
		"landed too early":       {"train-gated", set(3, landedLine("a", "08")), isFinding, "landed before"},
		"landed in between":      {"train-gated", set(4, landedLine("b", "07")), isFinding, "landed before"},
		"a stranger lands":       {"train-gated", add(landedLine("c", "10")), isRefused, "does not hold"},
		"an empty train":         {"train-gated", set(0, trainLine("")), isRefused, "holds no change"},
		"alone":                  {"train-gated", only(checkLine("lint", "land", "pass", 3, endedAt("05")), landedLine("a", "05")), isFine, ""},
		"alone too early":        {"train-gated", only(checkLine("lint", "land", "pass", 3, endedAt("05")), landedLine("a", "04")), isFinding, "landed before"},
		"two with no train":      {"train-gated", drop(0), isFinding, "no train"},
		"nothing landed":         {"train-gated", only(checkLine("lint", "land", "pass", 3, endedAt("05"))), isFinding, "no change is shown"},

		"no registry":          {"full-list", drop(0), isFinding, "no registry"},
		"a check with no line": {"full-list", drop(3), isFinding, "has no line"},
		"a line unlisted":      {"full-list", add(checkLine("extra", "fast", "pass", 1, "")), isFinding, "the registry lacks"},
		"inputs of nothing":    {"full-list", set(3, checkLine("docs", "fast", "not_applicable", 2, "")), isFinding, "not applicable and had inputs"},
		"a pass over nothing":  {"full-list", set(1, checkLine("lint", "fast", "pass", 0, "")), isFinding, "passed with no input"},
		"no skip named":        {"full-list", set(2, checkLine("race", "fast", "pass", 1, "")), isFinding, "names no check it skipped"},
		"each check skipped":   {"full-list", only(registryLine(`"race"`), checkLine("race", "full", "skipped", 0, "")), isUnchecked, "no check gave a result"},
		"the full tier":        {"full-list", set(2, checkLine("race", "full", "pass", 1, "")), isFine, ""},

		"no system":           {"stated-system", set(0, checkLine("lint", "full", "pass", 3, "")), isFinding, "names no system"},
		"no system of a red":  {"stated-system", set(0, checkLine("lint", "full", "fail", 3, "")), isFinding, "names no system"},
		"another's result":    {"stated-system", set(1, checkLine("menu", "full", "pass", 3, `,"system":"linux","needs":"darwin"`)), isFinding, "another system"},
		"no check at all":     {"stated-system", only(registryLine(`"lint"`)), isUnchecked, gone},
		"all of them skipped": {"stated-system", only(checkLine("pipe", "full", "skipped", 0, "")), isUnchecked, "no check gave a result"},
	})
}

// filler3 is an item plan-hash does not read.
const filler3 = `{"item":"reaches","what":"api"}`

// otherDigit is another hex digit than d.
func otherDigit(d string) string {
	if d == "0" {
		return "1"
	}
	return "0"
}

// heldLand is a run of a side by the project's own command, and what a rule asks of it.
func heldLand(t *testing.T, s landSide) (proof.OpenedRun, proof.RecordedAsk) {
	t.Helper()
	run := &proof.RecordedRun{Tree: madeOf(), OS: "linux", Commands: []proof.RecordedCommand{
		wrote(0, "npm", []string{"run", "land"}, "record.jsonl"),
	}}
	return proof.OpenedRun{Name: "acme", Run: run, Record: landRecord(t, s)}, proof.RecordedAsk{
		Judge: s.judge, Words: []string{"npm", "run", "land"}, Commit: madeAt(), Tree: madeOf(), Beside: new(int),
	}
}

// TestATrainOrATagOfAnotherTreeIsRefused: a check of a run is one on the run's own tree, so what the train or the tag
// names has to be that tree. An example knows no tree and is held to none.
//
// Risk: checks that passed on one tree read as the gate of another.
func TestATrainOrATagOfAnotherTreeIsRefused(t *testing.T) {
	t.Parallel()
	for _, judge := range []string{"train-gated", "red-no-tag"} {
		s := landOf(judge)
		run, ask := heldLand(t, s)
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s on its own tree: got %+v", judge, v)
		}
		s.good[0] = strings.Replace(s.good[0], madeOf(), madeAt(), 1)
		run, ask = heldLand(t, s)
		if v := proof.HoldRecorded(run, ask); !said(v, proof.RecordRefused, "another tree") {
			t.Errorf("%s on another tree: got %+v", judge, v)
		}
		run.Run.Tree, ask.Tree, ask.Commit, ask.Beside, ask.Example = "", "", "", nil, true
		if v := proof.HoldRecorded(run, ask); v.Answer != proof.RecordNothingFound {
			t.Errorf("%s as an example: got %+v", judge, v)
		}
	}
}

// TestALandsItemsAreReadByTheirForm: a time is one moment in UTC to the second, a registry holds each check once, and
// an item of a land or a gate stands in no other kind of record.
//
// Risk: two times that compare as text and not as moments, so a change that landed early reads as late.
func TestALandsItemsAreReadByTheirForm(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ kind, line, want string }{
		"a line in a plan":   {"land", strings.Replace(planExample, `pr-12","`, `pr-12`+`\`+`n8:`, 1), "changes[0]: a control character"},
		"a line in a result": {"land", strings.Replace(planExample, "land both", `land`+`\`+`nboth`, 1), "result: a control character"},
		"another zone":       {"land", strings.Replace(landedLine("a", "09"), "Z", "+01:00", 1), "at: not a time in UTC"},
		"a part of one":      {"land", landedLine("a", "09.5"), "at: not a time in UTC"},
		"a day alone":        {"land", `{"item":"landed","change":"a","at":"2030-01-02"}`, "at: not a time in UTC"},
		"no such day":        {"land", `{"item":"landed","change":"a","at":"2030-02-30T03:04:05Z"}`, "at: not a time in UTC"},
		"a check's end":      {"land", checkLine("lint", "land", "pass", 1, `,"ended":"soon"`), "ended: not a time in UTC"},
		"a change twice":     {"land", landedLine("a", "09") + "\n" + landedLine("a", "10"), "a second item where one may be"},
		"landed in a run":    {"test", landedLine("a", "09"), "stands only in a record of kind land"},
		"a helper landed":    {"land", helperLine("acme", false), "stands only in a record of kind gate"},
		"a helper twice":     {"gate", helperLine("acme", false) + "\n" + helperLine("acme", true), "a second item where one may be"},
		"an empty list":      {"gate", registryLine(""), "checks: holds fewer than 1"},
		"a check twice":      {"gate", registryLine(`"a","a"`), "an entry that is there already"},
		"two registries":     {"gate", registryLine(`"a"`) + "\n" + registryLine(`"b"`), "a second item where one may be"},
		"a tag of no run":    {"release", strings.Replace(tagLine(), `"r-1"`, `""`, 1), "cites: empty"},
		"a run of no name":   {"release", citedLine("", madeOf(), "pass", "local"), "id: empty"},
		"a build nowhere":    {"release", buildLine("", "a"), "dir: empty"},
		"no such system":     {"gate", checkLine("lint", "full", "pass", 1, `,"needs":"plan9"`), "needs: not one of linux, darwin, windows"},
	} {
		head := fmt.Sprintf(`{"form":1,"items":%d,"kind":%q,"id":"r","commit":%q,"began":"b","ended":"e","result":"pass","where":{"host":"local"}}`,
			1+strings.Count(c.line, "\n"), c.kind, madeAt())
		if _, err := proof.ReadRecord("record.jsonl", []byte(head+"\n"+c.line+"\n")); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %s", name, err, c.want)
		}
	}
}
