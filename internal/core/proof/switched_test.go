package proof_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
		{"the other catches the fault too", true, []string{"", code, code, code, "", ""}, model.TruthFail, "[[strict] [strict a] [strict b] [b]]"},
		{"the fault stays with the other off alone", true, []string{"", code, code, code, "", code}, model.TruthPass, "[[strict] [strict a] [strict b] [b]]"},
		{"something new shows with the other off alone", true, []string{"", code, code, code, "", "TS9 src/a.go\n"}, model.TruthFail, "[[strict] [strict a] [strict b] [b]]"},
		{"a config refused with the other off alone", true, []string{"", code, code, code, "", refused}, model.TruthFail, "[[strict] [strict a] [strict b] [b]]"},
		{"no one other clears it", true, []string{"", code, code, code, code}, model.TruthFail, "[[strict] [strict a] [strict b]]"},
		{"the bad example drew nothing", true, []string{"", ""}, model.TruthFail, "[]"},
		{"the good example drew a code", true, []string{code, code}, model.TruthFail, "[]"},
		{"a value that is not on", "error", []string{"", code}, model.TruthFail, "[]"},
		{"a finding carries the key", true, []string{"", "strict src/a.go\n"}, model.TruthPass, "[]"},
		{"a config refused with the option off alone", true, []string{"", code, refused, code, "", code}, model.TruthPass, "[[strict] [strict a] [strict b] [b]]"},
		{"a false option that alone finds the fault", false, []string{"", code, ""}, model.TruthPass, "[[strict]]"},
		{"a false one not told apart from another", false, []string{"", code, code, code, "", ""}, model.TruthFail, "[[strict] [strict a] [strict b] [b]]"},
		{"a key bound with both values", true, []string{"", code}, model.TruthFail, "[]"},
		{"a config refused with a false one switched alone", false, []string{"", code, refused, code, "", code}, model.TruthPass, "[[strict] [strict a] [strict b] [b]]"},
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
			if c.name == "a key bound with both values" {
				req.Jobs[0].Switches, req.Jobs[0].Both = []string{"a", "b"}, []string{"strict"}
			}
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

// TestARunWithAnOptionOffThatJudgedNothingIsNotClean: a tool may refuse the
// config with an option off and say so at the config's own place, or at none,
// and check no source file. Risk: a binding called proven by a run that
// checked nothing.
func TestARunWithAnOptionOffThatJudgedNothingIsNotClean(t *testing.T) {
	t.Parallel()
	code := []plugin.Finding{words("TS1 src/a.go")[0]}
	atConfig := words("TS5052 tsconfig.json")
	cases := []struct {
		name     string
		switches []string
		exit     int
		// off is what the tool says with the option off alone; with is what
		// it says with one other off too.
		off, with []plugin.Finding
		want      model.Truth
	}{
		{"refused at the config, no other option", []string{"strict"}, 2, atConfig, nil, model.TruthNotRun},
		{"refused at the config, with another too", []string{"a", "strict"}, 2, atConfig, atConfig, model.TruthNotRun},
		{"refused at the config, another clears it", []string{"a", "strict"}, 2, atConfig, []plugin.Finding{}, model.TruthFail},
		{"a finding with no path at exit 0", []string{"strict"}, 0, []plugin.Finding{{Key: "TS5052"}}, nil, model.TruthNotRun},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.say(1, "")
			r.script(2, sideRan(2, code...), nil)
			r.script(3, sideRan(c.exit, c.off...), nil)
			runs := 3
			if c.with != nil {
				r.script(4, sideRan(0, c.with...), nil)
				runs = 4
				if len(c.with) == 0 {
					// the other off alone: nothing of the fault stays.
					r.script(5, sideRan(0), nil)
					runs = 5
				}
			}
			one := theCase(3, "src/a.go")
			one.Binding.Key, one.Binding.Value = "strict", true
			req := r.request(model.Isolated, one)
			req.Jobs[0].Switches = c.switches
			req.Switched = func(context.Context, proof.Job, []string) ([]model.File, error) { return nil, nil }
			req.Failed = func(proof.Job, error) {}
			got, err := proof.Run(context.Background(), r.w.Ports(), req)
			if err != nil || len(got) != 1 {
				t.Fatalf("Run = %v, %v, want one cell", got, err)
			}
			if got[0].Result != c.want {
				t.Errorf("result = %v, want %v", got[0].Result, c.want)
			}
			r.released(t, runs)
		})
	}
}
