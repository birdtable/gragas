package plugin

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// plantedClock answers its planted instants in turn, and fails the test when
// it is read once more than planted.
type plantedClock struct {
	t  *testing.T
	at []time.Time
}

func (c *plantedClock) Now() time.Time {
	if len(c.at) == 0 {
		c.t.Fatal("the clock was read with no instant planted")
	}
	now := c.at[0]
	c.at = c.at[1:]
	return now
}

// TestACallIsTimedByTheInjectedClockOnlyWhenAsked: with CallDone set, a call
// is timed by the Config's Clock, the wait for its module apart from its own
// run, whatever it answered, and done is told of the call with both; a module
// that is refused runs nothing and tells nothing; with no CallDone, the clock
// is never read and the call is never described. Risk: a CI run's slowest call
// is misnamed or mistimed, or the product reads a clock it was never meant to
// (arch.ports.1). The row with no CallDone is the in-test
// control: its clock has no instant planted, so a read fails it.
func TestACallIsTimedByTheInjectedClockOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 4, 5, 0, 0, 0, time.UTC)
	failed := errors.New("the call's own error")
	ready := func() error { return nil }
	for _, row := range []struct {
		name string
		err  error
	}{{"an answer", nil}, {"an error", failed}} {
		var got []Call
		clock := &plantedClock{t: t, at: []time.Time{start, start.Add(2 * time.Second), start.Add(9 * time.Second)}}
		out, err := timed(clock, func(c Call) { got = append(got, c) }, func() Call { return Call{Plugin: "slowpoke", Op: plugin.OpPlan} },
			ready, func() ([]byte, error) { return []byte("answer"), row.err })
		if string(out) != "answer" || !errors.Is(err, row.err) {
			t.Errorf("%s: timed answered %q, %v; want the call's own", row.name, out, err)
		}
		if want := (Call{Plugin: "slowpoke", Op: plugin.OpPlan, Module: 2 * time.Second, Took: 7 * time.Second}); !slices.Equal(got, []Call{want}) {
			t.Errorf("%s: done was told %+v; want %+v once", row.name, got, want)
		}
	}
	out, err := timed(&plantedClock{t: t, at: []time.Time{start}}, func(c Call) { t.Errorf("done was told %+v of a module that was refused", c) }, nil,
		func() error { return failed }, nil)
	if out != nil || !errors.Is(err, failed) {
		t.Errorf("with a module refused, timed answered %q, %v; want the refusal", out, err)
	}
	out, err = timed(&plantedClock{t: t}, nil, nil, ready, func() ([]byte, error) { return []byte("answer"), nil })
	if string(out) != "answer" || err != nil {
		t.Errorf("with no CallDone, timed answered %q, %v; want the call's own", out, err)
	}
}

// jsonRequests is the rows' codec with a request in canonical form, as the
// engine's codec writes it.
type jsonRequests struct{ *codec }

func (jsonRequests) EncodeRequest(r plugin.Request) ([]byte, error) {
	return canon.Encode(r.ToCanon(), canon.Canonical)
}

// TestCallDoneIsToldOfTheRequest: a call through the host is told with the
// plugin, the operation, the request's target and round, its bytes and its
// digest, which is of the bytes the module read; the same plan in another
// scratch folder has the same digest, another round another; and an operation
// with no target and no round says so. Risk: two calls that ask the same are
// not seen to, or a call is laid to another target.
func TestCallDoneIsToldOfTheRequest(t *testing.T) {
	t.Parallel()
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	var got []Call
	r.host.cfg.Codec, r.host.cfg.Clock = jsonRequests{r.codec}, stoppedClock{}
	r.host.cfg.CallDone = func(c Call) { got = append(got, c) }
	p, err := r.open(t)
	if err != nil {
		t.Fatal(err)
	}
	for _, scratch := range []string{"scratch-one", "scratch-two"} {
		for round := range 2 {
			have := []plugin.Result{{Round: 0, Step: 0, Stdout: &plugin.Bytes{Text: new("read " + scratch + "/x")}}}
			if _, err := p.Plan(t.Context(), plugin.PlanRequest{Scratch: &scratch, Target: plugin.TargetConfig, Round: round, Have: have}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := p.Build(t.Context(), plugin.BuildRequest{}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("five calls told %d; want each once", len(got))
	}
	for i, c := range got[:4] {
		if c.Plugin != "standin" || c.Op != plugin.OpPlan || c.Target != "config" || c.Round != i%2 || c.Bytes != len(r.codec.answers[i]) {
			t.Errorf("plan %d was told %+v; want standin's plan of config, round %d, %d bytes", i, c, i%2, len(r.codec.answers[i]))
		}
	}
	if got[0].Request != got[2].Request || got[1].Request != got[3].Request || got[0].Request == got[1].Request || got[0].Request == "" {
		t.Errorf("the plans' digests are %s, %s, %s and %s; want one for each round, whatever the scratch folder", got[0].Request, got[1].Request, got[2].Request, got[3].Request)
	}
	sent, err := canon.Decode(r.codec.answers[4])
	if err != nil {
		t.Fatal(err)
	}
	digest, err := canon.DigestOf(sent)
	if c := got[4]; err != nil || c.Op != plugin.OpBuild || c.Target != "" || c.Round != -1 || c.Request != digest.String() {
		t.Errorf("the build was told %+v, %v; want no target, no round and the digest %s", c, err, digest)
	}
}
