package lifecycle_test

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/lifecycle"
)

// restartLine is a restart entry numbered number, after previous ("" for
// none), naming restarts as the last entry it replaced.
func restartLine(t testing.TB, number int, previous, restarts string) (line []byte, digest string) {
	t.Helper()
	o := canon.Object{
		"format": canon.Int(3), "number": canon.Int(number), "kind": canon.String(lifecycle.RestartKind),
		"entity": canon.String("history:history.jsonl"), "who": canon.String("ada"),
		"when": canon.String("2026-02-01T00:00:00Z"), "plan": canon.String(plan(99)),
		"decision": canon.String("go-public"), "restarts": canon.String(restarts),
		"tree": canon.String(fmt.Sprintf("sha256:%064x", 7)), "ids_lock": canon.String(fmt.Sprintf("sha256:%064x", 8)),
		"engine": canon.String("v1.0.0"), "reason": canon.String("the book goes public"),
	}
	if previous != "" {
		o["previous"] = canon.String(previous)
	}
	b, err := canon.Encode(o, canon.Canonical)
	if err != nil {
		t.Fatal(err)
	}
	d, err := canon.DigestOf(o)
	if err != nil {
		t.Fatal(err)
	}
	return b, d.String()
}

// TestARestartBeginsAChainThatGoesOnFromIt (gragas#2603): a restart is the
// first entry of a fresh history: it has no after, names the old last entry
// and nothing else of it, and the entries after it chain to it with no finding.
// Risk: a public history cannot start without the private one's content.
func TestARestartBeginsAChainThatGoesOnFromIt(t *testing.T) {
	t.Parallel()
	old := fmt.Sprintf("sha256:%064x", 5)
	r, rd := restartLine(t, 1, "", old)
	next, _ := write(t, spec{number: 2, second: 2, entity: "rule:a.b.1", previous: rd})

	c := lifecycle.ReadHistory([][]byte{r, next})

	if len(c.Skipped) != 0 || len(c.Findings) != 0 {
		t.Fatalf("skipped %v, findings %v, want none", c.Skipped, c.Findings)
	}
	got, ok := c.Restart()
	if !ok || string(got.Restarts) != old || got.Reason != "the book goes public" || got.Engine != "v1.0.0" || got.Tree == "" || got.IDsLock == "" {
		t.Errorf("Restart() = %+v, %v, want the restart naming %s", got.HistoryEntry, ok, old)
	}
	if c.Last() == "" || string(c.Last()) == rd {
		t.Errorf("Last() = %s, want the entry after the restart", c.Last())
	}
}

// TestARestartThatDoesNotNameWhatItReplacedIsSkipped (gragas#2603): a restart
// line with no restarts, tree, ids_lock or reason is not an entry.
// Risk: a restart that names nothing cannot be checked against the old chain.
func TestARestartThatDoesNotNameWhatItReplacedIsSkipped(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"restarts", "tree", "ids_lock", "reason"} {
		line, _ := restartLine(t, 1, "", fmt.Sprintf("sha256:%064x", 5))
		v, err := canon.Decode(line)
		if err != nil {
			t.Fatal(err)
		}
		o := v.(canon.Object)
		delete(o, key)
		b, err := canon.Encode(o, canon.Canonical)
		if err != nil {
			t.Fatal(err)
		}
		if c := lifecycle.ReadHistory([][]byte{b}); len(c.Skipped) != 1 || len(c.Entries) != 0 {
			t.Errorf("a restart with no %s: skipped %v, entries %d, want it skipped", key, c.Skipped, len(c.Entries))
		}
	}
}

// TestARestartAppendedToAHistoryIsRefused (gragas#2603): a restart anywhere
// but first, as a hand-made second restart is, is a finding of its own, and a
// chain with no restart first has none.
// Risk: a second restart hides the entries before it from the gate.
func TestARestartAppendedToAHistoryIsRefused(t *testing.T) {
	t.Parallel()
	lines, digests := chain(t, 2)
	r, _ := restartLine(t, 3, digests[1], digests[1])

	c := lifecycle.ReadHistory(append(lines, r))

	if len(c.Findings) != 1 || c.Findings[0].Kind != lifecycle.RestartNotFirst || c.Findings[0].Number != 3 {
		t.Fatalf("findings %+v, want one restart-not-first at entry 3", c.Findings)
	}
	if _, ok := c.Restart(); ok {
		t.Error("a chain whose first entry is no restart answers a restart")
	}

	first, fd := restartLine(t, 1, "", digests[1])
	second, _ := restartLine(t, 2, fd, fd)
	c = lifecycle.ReadHistory([][]byte{first, second})
	if len(c.Findings) != 1 || c.Findings[0].Kind != lifecycle.RestartNotFirst || c.Findings[0].Number != 2 {
		t.Errorf("a second restart after the first: findings %+v, want one restart-not-first at entry 2", c.Findings)
	}
}
