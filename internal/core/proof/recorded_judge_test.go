package proof_test

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// judge reads the items as a record of kind and result, and judges them.
func judge(t *testing.T, j side, kind, result string, items []string) proof.RecordVerdict {
	t.Helper()
	at := strings.Repeat("a", 40)
	lines := append([]string{fmt.Sprintf(`{"form":1,"items":%d,"kind":%q,"id":"r","commit":%q,"began":"b",`+
		`"ended":"e","result":%q,"where":{"host":"local"}}`, len(items), kind, at, result)}, items...)
	text := strings.Join(lines, "\n") + "\n"
	for _, x := range []string{"1", "2", "3", "4", "a", "b", "c", "d"} {
		text = strings.ReplaceAll(text, "@"+x, `"`+digestOf(x)+`"`)
	}
	r := readRun(t, text, j.written)
	v, ok := proof.JudgeRecorded(j.judge, r, j.facts)
	if !ok {
		t.Fatalf("no judge %s", j.judge)
	}
	return v
}

// readRun is the record of text, with the files its run wrote beside it where there are any.
func readRun(t *testing.T, text string, written map[string]string) *proof.Record {
	t.Helper()
	if written == nil {
		r, err := proof.ReadRecord("record.jsonl", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	files := maps.Clone(written)
	files["record.jsonl"] = text
	runs, err := opened(t, joined(runFolder(t, "first", files)), nil)
	if err != nil || len(runs) != 1 || runs[0].Err != nil {
		t.Fatalf("got %+v and %v", runs, err)
	}
	return runs[0].Record
}

func said(v proof.RecordVerdict, answer proof.RecordAnswer, why string) bool {
	return v.Answer == answer && slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
		return p.Answer == answer && strings.Contains(p.Why, why)
	})
}

// notTheRunsLists is a value taken on the run's word other than one of its own lists, which no project names.
func notTheRunsLists(p proof.RecordPart) bool {
	return !slices.Contains([]string{
		"page-state", "overlay-list", "form-list", "action-list", "no copy-press was recorded",
		"statuses", "public", "identity_headers",
	}, p.Why)
}

// filler is an item no judge but migration-lock reads, so that a record with its judge's items gone can still be read.
const filler = `{"item":"session","lock_timeout":1,"statement_timeout":1}`

func TestARecordedJudgeGoodSides(t *testing.T) {
	t.Parallel()
	var tested, listed []string
	for _, j := range everyGood() {
		tested = append(tested, j.judge)
		if v := judge(t, j, "test", "pass", j.good); v.Answer != proof.RecordNothingFound || len(v.Parts) > 0 || slices.ContainsFunc(v.Own, notTheRunsLists) {
			t.Errorf("%s: %+v", j.judge, v)
		}
	}
	for _, s := range goodCommands() {
		tested = append(tested, s.judge) // TestARecordedCommandJudgeGoodSides judges them
	}
	for _, s := range goodSteps() {
		tested = append(tested, s.judge) // TestAJudgeOfStepsGoodSides judges them
	}
	for _, s := range goodSupply() {
		tested = append(tested, s.judge) // TestAJudgeOfSupplyGoodSides judges them
	}
	for _, s := range append(goodRegenerated(), goodFresh()...) {
		tested = append(tested, s.judge) // TestAJudgeOfACatalogueReadsWhatItsGeneratorWrote judges it
	}
	for _, s := range goodFaults() {
		tested = append(tested, s.judge) // TestAJudgeOfAPlantedFault judges it
	}
	tested = append(tested, goodAnswers()...) // each is judged beside its commands
	for _, s := range everySide() {
		tested = append(tested, s.judge) // TestAJudgeOfALandReadsItsOwnKind judges them
	}
	for _, row := range proof.RecordedJudges() {
		listed = append(listed, row.Name)
	}
	slices.Sort(tested)
	slices.Sort(listed)
	if !slices.Equal(tested, listed) {
		t.Errorf("judges %v, tested %v", listed, tested)
	}
}

func TestARecordedJudgeNeededItems(t *testing.T) {
	t.Parallel()
	for _, j := range everyGood() {
		rows := proof.RecordedJudges()
		needs := rows[slices.IndexFunc(rows, func(r proof.RecordedJudge) bool { return r.Name == j.judge })].Needs
		for _, name := range needs {
			left := slices.DeleteFunc(slices.Clone(j.good), func(l string) bool {
				return strings.HasPrefix(l, `{"item":"`+name+`"`)
			})
			if len(left) == 0 {
				left = []string{filler}
			}
			answer := proof.RecordNotChecked
			if j.judge == "schema" {
				answer = proof.RecordRefused
			}
			// Where other items cannot stand without the missing one they are refused: the rule's answer is the greater.
			whole := answer
			switch j.judge + " without " + name {
			case "hidden-stays-hidden without list", "declared-status without contract", "declared-status without declared",
				"parity without old-rule", "module-suite without suite-module", "surface-marks without surface":
				whole = proof.RecordRefused
			}
			if v := judge(t, j, "test", "pass", left); v.Answer != whole || !slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
				return p.Answer == answer && strings.Contains(p.Why, "a needed item is missing")
			}) {
				t.Errorf("%s without %s: %+v", j.judge, name, v)
			}
		}
	}
}

func TestARecordedJudgeBeforeAnyItem(t *testing.T) {
	t.Parallel()
	check := []string{`{"item":"check","id":"c","tier":"fast","scope":"whole","result":"pass","inputs":1}`}
	for _, j := range everyGood() {
		if v := judge(t, j, "gate", "pass", check); !said(v, proof.RecordNotChecked, "another kind") {
			t.Errorf("%s of a gate: %+v", j.judge, v)
		}
		if v := judge(t, j, "test", "fail", j.good); !said(v, proof.RecordRefused, "call itself passed") {
			t.Errorf("%s of a failed run: %+v", j.judge, v)
		}
		if v := judge(t, j, "test", "pass", []string{check[0]}); v.Answer == proof.RecordUnjudged {
			t.Errorf("%s answers nothing", j.judge)
		}
	}
	if _, ok := proof.JudgeRecorded("none", &proof.Record{Kind: "test", Result: "pass"}, proof.RecordFacts{}); ok {
		t.Error("a judge that is not there")
	}
}
