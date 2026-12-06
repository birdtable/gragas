package internal

import (
	"fmt"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

// modesEntry is the skip gate's one bridge entry, the clause of the test counts step's jq that
// excuses a skip whose reason, the last _test.go line it logged with its file and line taken off,
// is $modes word for word, on the Windows leg alone. go-testkit's Modes reason names no system,
// so the gate's "on <system> alone" rule cannot read it.
const modesEntry = `or ($os == "Windows" and (.Output | sub("^.*?_test\\.go:[0-9]+: "; "") | sub("\\s+$"; "")) == $modes)`

// skipGateProblems is what is wrong with the test counts step's bridge entry. MODES_SKIP must be
// go-testkit's NoModes, word for word, so the entry names that one reason. The jq must read it as
// $modes from MODES_SKIP and from nothing else. The one clause that reads $modes must be
// modesEntry: Windows alone, by equality, never as a pattern. A go-testkit pin whose Modes reason
// names its systems changes NoModes, and this turns red until the entry and MODES_SKIP go.
func skipGateProblems(s ciStep) []string {
	var out []string
	if got := s.Env["MODES_SKIP"]; got != testenv.NoModes {
		out = append(out, fmt.Sprintf("MODES_SKIP is %q, not go-testkit's Modes reason %q", got, testenv.NoModes))
	}
	if n := strings.Count(s.Run, `--arg modes "$MODES_SKIP"`); n != 1 || strings.Count(s.Run, "--arg modes ") != 1 {
		out = append(out, "the counts do not read $modes from MODES_SKIP alone, once")
	}
	if n := strings.Count(s.Run, "$modes"); n != 1 {
		out = append(out, fmt.Sprintf("the counts read $modes %d times, want once, in the bridge entry", n))
	}
	if !strings.Contains(s.Run, modesEntry) {
		out = append(out, "the counts do not excuse the Modes reason by equality on Windows alone: no "+modesEntry)
	}
	return out
}

// TestTheSkipGateExcusesTheModesReasonOnWindowsAloneByName holds skipGateProblems over test.yml's
// test counts step. Planted failures: MODES_SKIP cut to a prefix of the reason, the Windows term
// taken out, the reason matched as a pattern, and $modes read a second time. Risk: a bridge that
// excuses more than the one reason on the one system, so a skip that proves nothing passes a leg.
func TestTheSkipGateExcusesTheModesReasonOnWindowsAloneByName(t *testing.T) {
	t.Parallel()
	counts := stepOf(t, readTestWorkflow(t).Jobs["test"], "test counts")
	for _, p := range skipGateProblems(counts) {
		t.Error(p)
	}
	for _, c := range []struct{ what, from, to string }{
		{"a prefix of the reason", "", ""},
		{"no Windows term", `$os == "Windows" and `, ""},
		{"a pattern", `) == $modes)`, `| test($modes))`},
		{"a second read", `--arg modes "$MODES_SKIP"`, `--arg modes "$MODES_SKIP" --arg again "$modes"`},
	} {
		planted := counts
		planted.Env = ciTexts{"MODES_SKIP": counts.Env["MODES_SKIP"]}
		if c.from == "" {
			planted.Env["MODES_SKIP"] = strings.TrimSuffix(testenv.NoModes, ", and this test reads them")
		} else {
			planted.Run = strings.Replace(counts.Run, c.from, c.to, 1)
			if planted.Run == counts.Run {
				t.Fatalf("plant %s: no %q in the counts", c.what, c.from)
			}
		}
		if len(skipGateProblems(planted)) == 0 {
			t.Errorf("plant %s: the bridge entry is judged sound", c.what)
		}
	}
}
