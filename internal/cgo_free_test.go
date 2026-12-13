package internal

// gate/cgo-free.sh computes the packages the cgo-off and cross legs take in
// place of ./...; a go list that fails must fail the script, or the list ends
// empty and every one of those legs is green over nothing.

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCgoFreeFailsWhenGoListFails runs the script with a flag in GOFLAGS that
// go does not know, so that its go list exits non-zero: the script must exit
// non-zero and print no package.
// Planted failure: the go list in a pipe again, whose status the pipe drops.
func TestCgoFreeFailsWhenGoListFails(t *testing.T) {
	t.Parallel()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "sh", "gate/cgo-free.sh")
	cmd.Dir = ".."
	cmd.Env = []string{"PATH=" + filepath.Dir(goBin) + ":/usr/bin:/bin", "GOFLAGS=-nosuchflag"}
	out, err := cmd.Output()
	if err == nil {
		t.Fatalf("the script ended green with a failed go list, printing %q", out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Errorf("the script printed %q with a failed go list, want nothing", out)
	}
}
