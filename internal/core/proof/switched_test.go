package proof_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// TestAnOptionIsProvenByTheBadExampleWithItSwitchedOff: a tool that reports
// under its own codes is asked again with the option off, and passes only when
// that alone leaves the bad example clean. Risk: a binding called proven by
// what another option found.
func TestAnOptionIsProvenByTheBadExampleWithItSwitchedOff(t *testing.T) {
	t.Parallel()
	const code, refused = "TS1 src/a.go\n", "refused"
	cases := []struct {
		name  string
		value any
		// read is what the tool finds in each folder, in order: the good
		// example, the bad one, then each run with options off.
		read []string
		want model.Truth
		offs string
	}{
		{"the option off leaves it clean", true, []string{"", code, ""}, model.TruthPass, "[[strict]]"},
		{"another option is needed with it", true, []string{"", code, code, code, ""}, model.TruthFail, "[[strict] [strict a] [strict b]]"},
		{"no one other clears it", true, []string{"", code, code, code, code}, model.TruthFail, "[[strict] [strict a] [strict b]]"},
		{"the bad example drew nothing", true, []string{"", ""}, model.TruthFail, "[]"},
		{"the good example drew a code", true, []string{code, code}, model.TruthFail, "[]"},
		{"a value that is not on", "error", []string{"", code}, model.TruthFail, "[]"},
		{"a finding carries the key", true, []string{"", "strict src/a.go\n"}, model.TruthPass, "[]"},
		{"a config refused with the option off alone", true, []string{"", code, refused, code, ""}, model.TruthFail, "[[strict] [strict a] [strict b]]"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			for i, out := range c.read {
				if out == refused {
					r.sayExit(i+1, 1, "")
					continue
				}
				r.say(i+1, out)
			}
			one := theCase(3, "src/a.go")
			one.Binding.Key, one.Binding.Value = "strict", c.value
			offs := [][]string{}
			req := r.request(model.Isolated, one)
			req.Jobs[0].Switches = []string{"a", "b", "strict"}
			req.Switched = func(_ context.Context, _ proof.Job, off []string) ([]model.File, error) {
				offs = append(offs, off)
				return nil, nil
			}
			got, err := proof.Run(context.Background(), r.w.Ports(), req)
			if err != nil || len(got) != 1 {
				t.Fatalf("Run = %v, %v, want one cell", got, err)
			}
			if got[0].Result != c.want || fmt.Sprint(offs) != c.offs {
				t.Errorf("result = %v with %v off, want %v with %s", got[0].Result, offs, c.want, c.offs)
			}
			r.released(t, len(c.read))
		})
	}
}
