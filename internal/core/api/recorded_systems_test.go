package coreapi_test

import (
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// stepsFile is the place of the table of a run's steps in the embedded folder, and stepsTable that table as gragas
// ships it.
const stepsFile = "runs/steps.json"

func stepsTable(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../host/assets/" + stepsFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestARunOfCommandsNeedsItsTable: with no table, or one that can't be read, a check and a proof of a rule that is shown
// by a run's steps end with an error. A book with no such rule never asks for it.
//
// Risk: a rule passes, or is left out unsaid, since gragas could not read its own file.
func TestARunOfCommandsNeedsItsTable(t *testing.T) {
	t.Parallel()
	const ends = "read the table of a run's steps"
	twice := stepsRun(t, typedStep{"shelf index --apply", 0, ""}, typedStep{"shelf index --apply", 0, ""})
	example := with(twice, ".gragas/runs/steps/run.json", `,"tree":"`+strings.Repeat("e", 40)+`"`, "")
	whole := stepsTable(t)
	for name, c := range map[string]struct{ judge, table, ends string }{
		"none":                        {"done-twice", "", ends},
		"no JSON":                     {"done-twice", "{", ends},
		"no mask":                     {"done-twice", strings.Replace(whole, `"022"`, `"000"`, 1), ends},
		"none, and no judge of steps": {"compare-write", "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			seed := func(w *porttest.World, assets map[string]string) {
				delete(assets, stepsFile)
				if c.table != "" {
					assets[stepsFile] = c.table
				}
				w.SeedAssets(assets)
			}
			recordedCase{at: model.RunPush, none: true, judge: c.judge, beside: twice, ends: c.ends,
				ask: func(w *porttest.World, h *model.HeldCheck, _ *waived) {
					h.Command = "shelf index"
					seed(w, map[string]string{})
				}}.check(t)
			w, root, ports := recordedProof{judge: c.judge, tested: judgedBy(proof.Judging), at: ".gragas/runs/steps/2.out", good: example, bad: example}.seeded(t)
			seed(w, gridAssets(t))
			got, err := coreapi.Prove(t.Context(), ports, proveAsk(root, true))
			if (err != nil) != (c.ends != "") || err != nil && !strings.Contains(err.Error(), c.ends) {
				t.Errorf("the proof ended with %v and %+v, want %q", err, got.Cells, c.ends)
			}
		})
	}
}
