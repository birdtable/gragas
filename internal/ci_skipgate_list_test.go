package internal

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
)

const (
	skipFilterStart = `elsewhere=$(jq -R -n --arg os "$RUNNER_OS" '`
	skipFilterEnd   = `' "$events"`
)

// skipFilter is the jq program of the test counts step that counts the skips excused for another
// system, cut out of the step's own text so the test runs what CI runs.
func skipFilter(run string) (string, bool) {
	_, rest, ok := strings.Cut(run, skipFilterStart)
	if !ok {
		return "", false
	}
	prog, _, ok := strings.Cut(rest, skipFilterEnd)
	return prog, ok
}

// skipEvents is the `go test -json` stream of one skipped test whose last logged line is reason.
func skipEvents(t *testing.T, reason string) string {
	t.Helper()
	var b strings.Builder
	for _, e := range []map[string]string{
		{"Action": "output", "Package": "p", "Test": "TestX", "Output": "    x_test.go:12: " + reason + "\n"},
		{"Action": "output", "Package": "p", "Test": "TestX", "Output": "--- SKIP: TestX (0.00s)\n"},
		{"Action": "skip", "Package": "p", "Test": "TestX"},
	} {
		line, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteString("\n")
	}
	return b.String()
}

// excusedSkips runs prog over one skipped test on the system os and returns how many skips it excuses.
func excusedSkips(t *testing.T, prog, runnerOS, reason string) int {
	t.Helper()
	// $os is bound at the top of the program file, which jq reads from the folder it runs
	// in, so the command line is constant (gosec G204).
	dir := t.TempDir()
	bind := func(v string) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	program := bind(runnerOS) + " as $os | " + prog
	for name, text := range map[string]string{"prog.jq": program, "go-test.json": skipEvents(t, reason)} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(t.Context(), "jq", "-R", "-n", "-f", "prog.jq", "go-test.json")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("jq on the counts step's filter: %v\n%s", err, out)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Fatalf("the filter printed %q, not a count", out)
	}
	return n
}

type skipListCase struct {
	what, os, reason string
	want             int
}

// skipListCases are the planted skips. want is how many of the one skip the filter must excuse on os.
func skipListCases() []skipListCase {
	return []skipListCase{
		{"a list, on a system outside it", "Windows", "needs POSIX modes, on Linux, macOS and FreeBSD alone", 1},
		{"a list, on a system in it (first)", "Linux", "needs POSIX modes, on Linux, macOS and FreeBSD alone", 0},
		{"a list, on a system in it (middle)", "macOS", "needs POSIX modes, on Linux, macOS and FreeBSD alone", 0},
		{"a list of two, on a system outside it", "Windows", "needs POSIX modes, on Linux and macOS alone", 1},
		{"a list of two, on a system in it", "macOS", "needs POSIX modes, on Linux and macOS alone", 0},
		{"a list with a serial and, on a system in it", "Windows", "needs a case-sensitive disk, on Linux, macOS, and Windows alone", 0},
		{"one system, on another", "Windows", "needs a mount namespace, on Linux alone", 1},
		{"one system, on that system", "Linux", "needs a mount namespace, on Linux alone", 0},
		{"a list that names a system the gate does not know", "Windows", "needs POSIX modes, on Linux and OpenBSD alone", 0},
		{"a reason that does not end alone", "Windows", "needs POSIX modes, on Linux, macOS and FreeBSD", 0},
		{"go-testkit's Modes reason, on a system outside its list", "Windows", testenv.NoModes, 1},
		{"go-testkit's Modes reason, on a system in its list", "Linux", testenv.NoModes, 0},
		{"no system named", "Windows", "needs a thing that is not here", 0},
	}
}

// skipListProblems runs prog over each planted skip and names each one it judges wrongly.
func skipListProblems(t *testing.T, prog string) []string {
	t.Helper()
	var out []string
	for _, c := range skipListCases() {
		if got := excusedSkips(t, prog, c.os, c.reason); got != c.want {
			out = append(out, c.what+" on "+c.os+": "+strconv.Itoa(got)+" skip(s) excused, want "+strconv.Itoa(c.want))
		}
	}
	return out
}

// TestTheSkipGateReadsAListOfSystems runs the test counts step's own jq over planted skips: a skip
// whose reason ends "on <system>, <system> and <system> alone" is excused on a system outside the
// list and refused, so the run is red, on a system in it; the one-system reason does as it did. Planted
// failures: the one-system pattern the gate had, which reads no list, and a list read as excusing a skip
// when any one named system is not the runner's. Risk: a skip that proves nothing on a leg, such as one
// whose reason names the running system, passes the leg.
func TestTheSkipGateReadsAListOfSystems(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("jq"); err != nil {
		t.Fatalf("the test counts step runs jq, and so does this test: %v", err)
	}
	prog, ok := skipFilter(stepOf(t, readTestWorkflow(t).Jobs["test"], "test counts").Run)
	if !ok {
		t.Fatalf("the test counts step has no %q ... %q", skipFilterStart, skipFilterEnd)
	}
	for _, p := range skipListProblems(t, prog) {
		t.Error(p)
	}
	oneSystem := `[capture("\\bon (?<l>(?:Linux|macOS|Windows|FreeBSD)(?:(?:, and |, | and )(?:Linux|macOS|Windows|FreeBSD))*) alone\\s*$")] | any(.l | [scan("Linux|macOS|Windows|FreeBSD")] | all(. != $os))`
	for _, c := range []struct{ what, to string }{
		{"the one-system pattern", `[capture("\\bon (?<l>Linux|macOS|Windows) alone\\s*$")] | any(.l != $os)`},
		{"any named system that is not the runner's", strings.Replace(oneSystem, "all(. != $os)", "any(. != $os)", 1)},
	} {
		if !strings.Contains(prog, oneSystem) {
			t.Fatalf("plant %s: the counts step's capture is not the one this test plants over", c.what)
		}
		if len(skipListProblems(t, strings.Replace(prog, oneSystem, c.to, 1))) == 0 {
			t.Errorf("plant %s: the skip gate is judged sound", c.what)
		}
	}
}
