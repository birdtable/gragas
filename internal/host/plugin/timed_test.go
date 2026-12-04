package plugin

import (
	"errors"
	"testing"
	"time"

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
// is timed by the Config's Clock, start to end, whatever it answered, and done
// is told the plugin's name, the operation and the planted time; with none,
// the clock is never read. New refuses a CallDone with no Clock. Risk: a CI
// run's slowest call is misnamed or mistimed, or the product reads a clock it
// was never meant to (arch.ports.1). The row with no CallDone is the in-test
// control: its clock has no instant planted, so a read fails it.
func TestACallIsTimedByTheInjectedClockOnlyWhenAsked(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 12, 4, 5, 0, 0, 0, time.UTC)
	failed := errors.New("the call's own error")
	for _, row := range []struct {
		name string
		err  error
	}{{"an answer", nil}, {"an error", failed}} {
		var told []string
		var took time.Duration
		clock := &plantedClock{t: t, at: []time.Time{start, start.Add(7 * time.Second)}}
		out, err := timed(clock, func(name string, op plugin.Op, d time.Duration) {
			told, took = append(told, name, string(op)), d
		}, "slowpoke", plugin.OpPlan, func() ([]byte, error) { return []byte("answer"), row.err })
		if string(out) != "answer" || !errors.Is(err, row.err) {
			t.Errorf("%s: timed answered %q, %v; want the call's own", row.name, out, err)
		}
		if len(told) != 2 || told[0] != "slowpoke" || told[1] != string(plugin.OpPlan) || took != 7*time.Second {
			t.Errorf("%s: done was told %q, %s; want slowpoke, plan and 7s", row.name, told, took)
		}
	}
	out, err := timed(&plantedClock{t: t}, nil, "slowpoke", plugin.OpPlan, func() ([]byte, error) { return []byte("answer"), nil })
	if string(out) != "answer" || err != nil {
		t.Errorf("with no CallDone, timed answered %q, %v; want the call's own", out, err)
	}
	if _, err := New(Config{
		Judge:    func(plugin.Manifest) error { return nil },
		Codec:    &codec{},
		Reserved: reservedOfTheRows(),
		CallDone: func(string, plugin.Op, time.Duration) {},
	}); err == nil {
		t.Error("New took a CallDone with no Clock; want it refused")
	}
}
