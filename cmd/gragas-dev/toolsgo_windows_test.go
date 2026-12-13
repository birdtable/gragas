//go:build windows

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestToolsGoReplacesARunningExeOnWindows: the release task.exe in the shared tools folder is running while tools-go clears it
// for its rebuild, and Windows refuses to delete a running exe. Here a copy of this test binary runs from the folder, held by
// a pipe until the end, and clearTarget with os.Remove must leave nothing at its name and the exe at name.old.
// Risk: the nightly's Windows prepare is red with "Access is denied". Planted failure: a plain os.Remove of the running exe
// fails here, which is checked first, so the test cannot pass on a machine that lets a running exe go.
func TestToolsGoReplacesARunningExeOnWindows(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "task.exe")
	src, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, src); err != nil {
		t.Fatal(err)
	}
	if err := dst.Close(); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(target, "-test.run=^TestRunningExeHelper$", "-test.timeout=2m")
	cmd.Env = append(os.Environ(), "GRAGAS_DEV_RUNNING_EXE=1")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { in.Close(); _ = cmd.Wait() })
	time.Sleep(time.Second) // the process has the image mapped by the time it reads its stdin

	if err := os.Remove(target); err == nil {
		t.Skip("this Windows lets a running exe be deleted, so there is nothing to rename aside")
	}
	if err := clearTarget(target, os.Remove); err != nil {
		t.Fatalf("clearTarget of a running exe: %v", err)
	}
	if _, err := os.Stat(target); err == nil {
		t.Errorf("%s is still there after clearTarget", target)
	}
	if _, err := os.Stat(target + ".old"); err != nil {
		t.Errorf("the running exe is not at %s.old: %v", target, err)
	}
}

// TestRunningExeHelper holds the copy of the test binary alive until its stdin closes; it is no test of its own.
func TestRunningExeHelper(t *testing.T) {
	if os.Getenv("GRAGAS_DEV_RUNNING_EXE") == "" {
		t.Skip("run by TestToolsGoReplacesARunningExeOnWindows")
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
}
