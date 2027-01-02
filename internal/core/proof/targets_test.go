package proof_test

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// boundAt is a case of rule with its examples at path, bound at target.
func boundAt(rule model.RuleID, target model.TargetType, path string) proof.Case {
	c := theCase(3, path)
	c.Rule, c.Binding.Target = rule, target
	return c
}

// TestOneAskOfATargetAnswersNoCaseOfAnother: one tool bound at two targets is
// read once a target and a side, and what one ask finds, on the good side or
// the bad, or that it did not run, is no other target's.
func TestOneAskOfATargetAnswersNoCaseOfAnother(t *testing.T) {
	t.Parallel()
	const a, b = "no-x src/a.go m\n", "no-x conf/b.txt m\n"
	const pass, fail, notRun = model.TruthPass, model.TruthFail, model.TruthNotRun
	for name, c := range map[string]struct {
		sides []string // what each folder's read finds, in the order run
		down  int      // the folder the tool does not run in, or 0
		want  [2]model.Truth
	}{
		"both flagged":                           {[]string{"", a, "", b}, 0, [2]model.Truth{pass, pass}},
		"code's bad ask flags config's example":  {[]string{"", a + b, "", ""}, 0, [2]model.Truth{pass, fail}},
		"config's bad ask flags code's example":  {[]string{"", "", "", a + b}, 0, [2]model.Truth{fail, pass}},
		"code's good ask flags config's example": {[]string{b, a, "", b}, 0, [2]model.Truth{pass, pass}},
		"config's good ask flags code's example": {[]string{"", a, a, b}, 0, [2]model.Truth{pass, pass}},
		// a good side that does not run ends its batch, so no bad side follows
		"code's ask does not run":   {[]string{"", "", b}, 1, [2]model.Truth{notRun, pass}},
		"config's ask does not run": {[]string{"", a, ""}, 3, [2]model.Truth{pass, notRun}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			for i, out := range c.sides {
				r.say(i+1, out)
			}
			if c.down > 0 {
				r.script(c.down, proof.Side{ToolVersion: lintVersion, Why: "it broke"}, nil)
			}
			req := r.request(model.Isolated, boundAt("go.x.1", "code", "src/a.go"), boundAt("go.x.2", "config", "conf/b.txt"))
			req.Failed = func(proof.Job, error) {}
			cells, err := proof.Run(t.Context(), r.w.Ports(), req)
			if err != nil || len(cells) != 2 || cells[0].Result != c.want[0] || cells[1].Result != c.want[1] {
				t.Fatalf("Run = %+v, %v, want %v", cells, err, c.want)
			}
			for _, got := range r.calls {
				if len(got.fixtures) != 1 {
					t.Errorf("a read was given %q, want one target's example", got.fixtures)
				}
			}
		})
	}
}

// TestAToolAtFaultAtOneTargetIsStillAskedForAnother: three examples that each
// fail as their batch did end the asks of their target alone.
func TestAToolAtFaultAtOneTargetIsStillAskedForAnother(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	// the code batch's good side, then that of each of the three alone
	for n := 1; n <= 4; n++ {
		r.script(n, proof.Side{ToolVersion: lintVersion, Why: "it broke"}, nil)
	}
	r.say(5, "")
	r.say(6, "no-x conf/b.txt m\n")
	req := r.request(model.Isolated, boundAt("go.x.1", "code", "src/a.go"), boundAt("go.x.2", "code", "src/c.go"),
		boundAt("go.x.3", "code", "src/d.go"), boundAt("go.x.4", "config", "conf/b.txt"))
	req.Failed = func(proof.Job, error) {}
	cells, err := proof.Run(t.Context(), r.w.Ports(), req)
	if err != nil || len(cells) != 4 || cells[3].Result != model.TruthPass {
		t.Fatalf("Run = %+v, %v, want the config case to pass", cells, err)
	}
}

// TestNarrowSharesNoFolderBetweenTargets: a case of a target that is not asked
// is left, since its target's examples are run by themselves.
func TestNarrowSharesNoFolderBetweenTargets(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	p := proof.Plan(r.request(model.Isolated, boundAt("go.x.1", "code", "src/a.go"), boundAt("go.x.2", "config", "conf/b.txt")).Jobs, nil, false)
	if _, err := proof.Narrow(nil, &p, nil, map[model.RuleID]bool{"go.x.2": true}, false); err != nil {
		t.Fatal(err)
	}
	if len(p.Jobs) != 1 || !p.Jobs[0].Cases[0].Left || p.Jobs[0].Cases[1].Left {
		t.Fatalf("Narrow = %+v, want the code case left", p.Jobs)
	}
}

// TestAOneTargetToolsCellInputsAreAsTheyWere: the digests are those a run wrote
// before targets were asked one at a time, so no stored cell goes stale.
func TestAOneTargetToolsCellInputsAreAsTheyWere(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	r.say(1, "")
	r.say(2, "no-x src/a.go m\nno-x src/c.go m\n")
	cells, err := r.run(model.Isolated, boundAt("go.x.1", "code", "src/a.go"), boundAt("go.x.2", "code", "src/c.go"))
	if err != nil {
		t.Fatal(err)
	}
	var got []model.Digest
	for _, c := range cells {
		got = append(got, c.Inputs)
	}
	want := []model.Digest{
		"sha256:649b4ac80ce26bcc7968d94db5d87d5df87ecbbae9209e2f74a73c054b6eef3d",
		"sha256:0e7c402d754fe72157fb2bf0648d112eb9db829aa8d0a41f44871fd19072b485",
	}
	if !slices.Equal(got, want) {
		t.Errorf("inputs = %q, want %q", got, want)
	}
}
