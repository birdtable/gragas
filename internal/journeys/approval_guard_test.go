package journeys

import (
	"io/fs"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// startOf is the program at bin with args, not yet started, in a run whose
// environment is environ. Every journey's start of the binary
// comes through it.
func startOf(tb testing.TB, environ []string, bin string, args ...string) *exec.Cmd {
	tb.Helper()
	onRunnerAlone(tb, environ, args)
	return exec.CommandContext(tb.Context(), bin, args...) //nolint:gosec // the binary this suite built
}

// onRunnerAlone ends the test where args records a plugin approval and the run
// is not GitHub Actions', which sets GITHUB_ACTIONS to true on every step, as
// gragas-dev's members that approve plugins ask it. It never skips: a skip
// would be quiet on GitHub too.
func onRunnerAlone(tb testing.TB, environ, args []string) {
	tb.Helper()
	applies := slices.ContainsFunc(args, func(a string) bool { return a == "--apply" || strings.HasPrefix(a, "--apply=") })
	if applies && slices.Contains(args, "plugin") && slices.Contains(args, "approve") && !slices.Contains(environ, "GITHUB_ACTIONS=true") {
		tb.Fatalf("this journey approves a plugin, so it runs on a CI runner alone: %q", args)
	}
}

// scriptsOn holds every line of the scripts in dir as onRunnerAlone does.
func scriptsOn(tb testing.TB, environ []string, dir string) {
	tb.Helper()
	scripts := os.DirFS(dir)
	names, err := fs.Glob(scripts, "*")
	if err != nil || len(names) == 0 {
		tb.Fatalf("no script in %s: %v", dir, err)
	}
	for _, name := range names {
		body, err := fs.ReadFile(scripts, name)
		if err != nil {
			tb.Fatal(err)
		}
		for line := range strings.Lines(string(body)) {
			onRunnerAlone(tb, environ, strings.Fields(line))
		}
	}
}

// ended is a test that records its end instead of failing.
type ended struct {
	testing.TB
	said string
}

func (e *ended) Fatalf(format string, _ ...any) {
	e.said = format
	runtime.Goexit()
}

// TestAJourneyThatApprovesAPluginStartsOnACIRunnerAlone: off a runner an
// approving line ends before there is a command to start; on a runner it is
// made as any other; a line that approves nothing is made in both. No command
// here is started. Risk: a journey approves a plugin on a person's machine.
func TestAJourneyThatApprovesAPluginStartsOnACIRunnerAlone(t *testing.T) {
	t.Parallel()
	on := []string{"GITHUB_ACTIONS=true"}
	for _, tc := range []struct {
		name   string
		runner []string
		args   []string
		starts bool
	}{
		{"approving, off a runner", nil, []string{"plugin", "approve", "lint-a", "--apply"}, false},
		{"approving, the word is false", []string{"GITHUB_ACTIONS=false"}, []string{"plugin", "approve", "lint-a", "--apply"}, false},
		{"the flag with a value", nil, []string{"plugin", "approve", "lint-a", "--apply=true"}, false},
		{"the words apart", nil, []string{"--", "bin", "plugin", "-root", "x", "approve", "--apply"}, false},
		{"approving, on a runner", on, []string{"plugin", "approve", "lint-a", "--apply"}, true},
		{"the screen, off a runner", nil, []string{"plugin", "approve", "lint-a"}, true},
		{"another apply, off a runner", nil, []string{"init", "--apply"}, true},
	} {
		tb := &ended{TB: t}
		var made *exec.Cmd
		done := make(chan struct{})
		go func() {
			defer close(done)
			made = startOf(tb, tc.runner, "gragas", tc.args...)
		}()
		<-done
		if (made != nil) != tc.starts || (tb.said == "") != tc.starts {
			t.Errorf("%s: a command made %t, ended with %q, want a command %t", tc.name, made != nil, tb.said, tc.starts)
		}
	}
}
