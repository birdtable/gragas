package proof_test

import (
	"fmt"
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
	r, err := proof.ReadRecord("record.jsonl", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := proof.JudgeRecorded(j.judge, r, j.facts)
	if !ok {
		t.Fatalf("no judge %s", j.judge)
	}
	return v
}

func said(v proof.RecordVerdict, answer proof.RecordAnswer, why string) bool {
	return v.Answer == answer && slices.ContainsFunc(v.Parts, func(p proof.RecordPart) bool {
		return p.Answer == answer && strings.Contains(p.Why, why)
	})
}

// filler is an item no judge but migration-lock reads, so that a record with its judge's items gone can still be read.
const filler = `{"item":"session","lock_timeout":1,"statement_timeout":1}`

func TestARecordedJudgeGoodSides(t *testing.T) {
	t.Parallel()
	var tested, listed []string
	for _, j := range everyGood() {
		tested = append(tested, j.judge)
		if v := judge(t, j, "test", "pass", j.good); v.Answer != proof.RecordNothingFound || len(v.Parts)+len(v.Own) > 0 {
			t.Errorf("%s: %+v", j.judge, v)
		}
	}
	for _, s := range goodCommands() {
		tested = append(tested, s.judge) // TestARecordedCommandJudgeGoodSides judges them
	}
	for _, s := range goodSteps() {
		tested = append(tested, s.judge) // TestAJudgeOfStepsGoodSides judges them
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
			if v := judge(t, j, "test", "pass", left); !said(v, answer, "a needed item is missing") {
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
