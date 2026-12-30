package proof_test

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestACaseGragasCannotJudgeIsNotRun hands the run one case of a recorded run whose two sides are alike, so a judged one
// fails. Risk: a cell says how a pair was judged where nobody judged it.
func TestACaseGragasCannotJudgeIsNotRun(t *testing.T) {
	t.Parallel()
	at := slices.IndexFunc(everyGood(), func(j side) bool { return j.judge == "compare-write" })
	files := runFolder(t, "first", map[string]string{"record.jsonl": recordText(everyGood()[at])})
	var example []model.File
	for _, p := range slices.Sorted(maps.Keys(files)) {
		example = append(example, model.File{Path: p, Data: []byte(files[p])})
	}
	noLine := func(model.RuleID, string, []model.File) ([]proof.RecordedRow, error) { return nil, nil }
	for name, c := range map[string]struct {
		judging, key string
		value        any
		rows         proof.RecordedRows
		result       model.Truth
		reason       model.Reason
		why          string
	}{
		"judged":                          {proof.Judging, "record-a", "compare-write", noLine, model.TruthFail, "", ""},
		"another way of judging":          {"judging-1", "record-a", "compare-write", noLine, model.TruthNotRun, model.ReasonToolMissing, ""},
		"a binding no recorded run shows": {proof.Judging, "tracked-files", "compare-write", noLine, model.TruthNotRun, model.ReasonToolFailed, "no recorded run shows this binding"},
		"no judge":                        {proof.Judging, "record-a", nil, noLine, model.TruthNotRun, model.ReasonToolFailed, "the binding names no judge"},
		"a judge that is no text":         {proof.Judging, "record-a", 3, noLine, model.TruthNotRun, model.ReasonToolFailed, "the binding names no judge"},
		"nobody reads its line":           {proof.Judging, "record-a", "compare-write", nil, model.TruthNotRun, model.ReasonToolFailed, "nobody reads the line of an example"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("/book", map[string]string{"README.md": "a book\n"})
			var said []error
			cells, err := proof.RunHeld(t.Context(), w.Ports(), proof.Request{
				Root: root, Level: model.Isolated, Rows: c.rows,
				Failed: func(_ proof.Job, err error) { said = append(said, err) },
				Jobs: []proof.Job{{Tool: proof.Program, Version: c.judging, Engine: proof.Judging, Trees: true, Cases: []proof.Case{{
					Rule:    "go.errors.1",
					Binding: model.Binding{Tool: proof.Program, Key: c.key, Value: c.value, Pair: 1, PairPath: ".gragas/runs/first/record.jsonl"},
					Pair:    proof.Pair{Rule: "go.errors.1", Number: 1, Target: "config", Good: proof.Example{Files: example}, Bad: proof.Example{Files: example}},
				}}}},
			})
			if err != nil || len(cells) != 1 {
				t.Fatalf("cells %+v, %v", cells, err)
			}
			if cells[0].Result != c.result || c.reason != "" && cells[0].Reason != c.reason {
				t.Errorf("the cell is %q for %q, want %q for %q", cells[0].Result, cells[0].Reason, c.result, c.reason)
			}
			if got := errors.Join(said...); (got == nil) != (c.why == "") || got != nil && !strings.Contains(got.Error(), c.why) {
				t.Errorf("said %v, want %q", got, c.why)
			}
		})
	}
}
