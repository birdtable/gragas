package proof_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestASideWhoseToolPassedAFileOverIsNotCounted holds a plugin that says which
// files its tool read to all of them, on either side, and leaves a plugin that
// does not say counted as before.
func TestASideWhoseToolPassedAFileOverIsNotCounted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		side    int
		says    bool
		read    []string
		counted bool
	}{
		{"good side, nothing read", 1, true, []string{}, false},
		{"bad side, nothing read", 2, true, []string{}, false},
		{"good side, every file read", 1, true, nil, true},
		{"a plugin that does not say", 1, false, []string{}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.say(1, "")
			r.say(2, "no-x src/a.go\n")
			var out string
			if c.side == 2 {
				out = "no-x src/a.go\n"
			}
			s := sideRan(0, words(out)...)
			s.SaysRead, s.Read = c.says, c.read
			r.script(c.side, s, nil)
			if c.says && c.read == nil {
				scripted := r.read
				r.read = func(ctx context.Context, j proof.Job, sc model.Scratch, fixtures []string) (proof.Side, error) {
					side, err := scripted(ctx, j, sc, fixtures)
					side.SaysRead, side.Read = true, fixtures
					return side, err
				}
			}
			got, err := r.run(model.Isolated, theCase(3, "src/a.go"))
			if c.counted {
				if err != nil || got[0].Result != model.TruthPass {
					t.Errorf("Run = %+v, %v, want pass", got, err)
				}
				return
			}
			if !errors.Is(err, proof.ErrOutput) || !strings.Contains(err.Error(), "did not read") || got != nil {
				t.Errorf("Run = %+v, %v, want ErrOutput naming the file, and no cell", got, err)
			}
		})
	}
}

// TestThreeFilesPassedOverLeaveTheNextCaseItsVerdict: each refusal names its
// own file, so three cases passed over in one batch are not read as the tool
// at fault, and the case after them is judged.
func TestThreeFilesPassedOverLeaveTheNextCaseItsVerdict(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.read = func(_ context.Context, _ proof.Job, _ model.Scratch, fixtures []string) (proof.Side, error) {
		side := sideRan(0)
		side.SaysRead, side.Read = true, []string{}
		for _, f := range fixtures {
			if strings.HasPrefix(f, "d/") {
				side.Read = append(side.Read, f)
			}
		}
		return side, nil
	}
	at := []string{"a/x.go", "b/x.go", "c/x.go", "d/x.go"}
	var cases []proof.Case
	for _, p := range at {
		cases = append(cases, theCase(3, p))
	}
	req := r.request(model.Isolated, cases...)
	var said []string
	req.Failed = func(_ proof.Job, err error) { said = append(said, err.Error()) }
	got, err := proof.Run(t.Context(), r.w.Ports(), req)
	if err != nil || len(got) != len(at) {
		t.Fatalf("Run = %+v, %v, want a cell for each case", got, err)
	}
	for i, c := range got[:3] {
		if c.Result != model.TruthNotRun || c.Reason != model.ReasonToolFailed {
			t.Errorf("cell %d = %+v, want not run, tool failed", i, c)
		}
	}
	// the tool read d's file and found nothing in the bad example
	if got[3].Result != model.TruthFail {
		t.Errorf("the cell after them = %+v, want its verdict", got[3])
	}
	if len(said) != 3 {
		t.Fatalf("said %q, want one refusal a case", said)
	}
	for i, line := range said {
		if !strings.Contains(line, at[i]) {
			t.Errorf("refusal %d is %q, want it to name %s", i, line, at[i])
		}
	}
}
