package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestClearTargetRemovesAFileAndRenamesAsideOneItCannotRemove: a tool that fails its pins is cleared before its build. A file that
// removes is gone; one that is not there is cleared; one whose removal fails (Windows, for the running release task.exe) is
// renamed to name.old, an old one of an earlier run being removed first; a rename that fails too is the error, with the removal's.
// Risk: a removal that fails names the tool as unbuildable, and the nightly's prepare is red on Windows. Planted failures: each
// case is checked against what is left in the folder.
func TestClearTargetRemovesAFileAndRenamesAsideOneItCannotRemove(t *testing.T) {
	t.Parallel()
	refuse := func(string) error { return errors.New("Access is denied.") }
	write := func(t *testing.T, path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(path string) bool { _, err := os.Stat(path); return err == nil }

	t.Run("a file that removes", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "task")
		write(t, target, "release")
		if err := clearTarget(target, os.Remove); err != nil || exists(target) || exists(target+".old") {
			t.Errorf("err %v, target %v, aside %v: want it removed and nothing aside", err, exists(target), exists(target+".old"))
		}
	})
	t.Run("a file that is not there", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "task")
		if err := clearTarget(target, os.Remove); err != nil {
			t.Errorf("err %v, want none for a target that is not there", err)
		}
	})
	t.Run("a file whose removal fails is renamed aside", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "task.exe")
		write(t, target, "running")
		if err := clearTarget(target, refuse); err != nil {
			t.Fatalf("err %v, want the file renamed aside", err)
		}
		if got, err := os.ReadFile(target + ".old"); err != nil || string(got) != "running" || exists(target) {
			t.Errorf("aside %q (%v), target there %v: want the file's bytes at .old and nothing at the target", got, err, exists(target))
		}
	})
	t.Run("an older aside is replaced", func(t *testing.T) {
		target := filepath.Join(t.TempDir(), "task.exe")
		write(t, target, "new")
		write(t, target+".old", "older")
		removed := func(p string) error {
			if strings.HasSuffix(p, ".old") {
				return os.Remove(p)
			}
			return errors.New("Access is denied.")
		}
		if err := clearTarget(target, removed); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(target + ".old"); string(got) != "new" {
			t.Errorf("aside holds %q, want the newer file", got)
		}
	})
	t.Run("a rename that fails is the error", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "task.exe")
		write(t, target, "running")
		write(t, target+".old", "held")
		// a directory at .old cannot be replaced by a rename of a file, and refuse leaves it there
		if err := os.Remove(target + ".old"); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(target+".old", "keep"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := clearTarget(target, refuse)
		if err == nil || !strings.Contains(err.Error(), "Access is denied.") || !strings.Contains(err.Error(), "cannot be renamed aside") {
			t.Errorf("err %v, want the removal's refusal and that the rename failed", err)
		}
	})
}
