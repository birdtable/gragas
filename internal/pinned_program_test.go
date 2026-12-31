package internal

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// pinnedProgram is the .tools/bin copy of a tool task tools places, held to
// tools.yaml's pin: by the sha256 of its program when it is a downloaded release
// program, and by its build info against its sum file in tools, as task tools-check holds
// it, when it is built from source (a source build matches no release sha).
// It puts .tools/bin first on
// PATH for the test, so a command built by name after it is the pinned program.
// It returns the program's path and what tools.yaml says its version run
// prints.
func pinnedProgram(t *testing.T, id string) (bin, says string) {
	t.Helper()
	says, sums, err := toolPin(lintDoc(t, "tools.yaml"), id)
	if err != nil {
		t.Fatal(err)
	}
	bin = pinnedPath(t, id)
	dir := filepath.Dir(bin)
	hold := func() error { return sumPinned(bin, sums) }
	if len(sums) == 0 { // toolPin gives no sums only for a tool built from source
		hold = func() error { return builtPinned(bin) }
	}
	if err := hold(); err != nil {
		t.Fatal(err)
	}
	path := dir
	for _, kv := range configtest.Inherited() {
		if rest, ok := strings.CutPrefix(kv, "PATH="); ok && rest != "" {
			path += string(filepath.ListSeparator) + rest
		}
	}
	t.Setenv("PATH", path)
	return bin, says
}

// runIn runs cmd in dir with the inherited environment and returns its
// combined output. A program built by name must be the one at want, so the
// pinned tool is never a copy found elsewhere on PATH; want "" holds no one.
func runIn(t *testing.T, want, dir string, cmd *exec.Cmd) (string, error) {
	t.Helper()
	if cmd.Err != nil || (want != "" && cmd.Path != want) {
		t.Fatalf("%v is %s, not the pinned %s: %v", cmd.Args, cmd.Path, want, cmd.Err)
	}
	cmd.Dir = dir
	cmd.Env = configtest.Inherited()
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// saysItsPin holds a tool's version run to what tools.yaml says.
func saysItsPin(t *testing.T, bin, says string, version *exec.Cmd) {
	t.Helper()
	out, err := runIn(t, bin, "", version)
	if err != nil {
		t.Fatalf("%s does not run:\n%s", bin, out)
	}
	if !strings.Contains(out, says) {
		t.Fatalf("%s does not say tools.yaml's %q:\n%s", bin, says, out)
	}
}
