package project_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestAHooksFirstLineEndsItAtTheFirstFailure: git starts a hook's file, so -e
// on its first line stops the push at a failing call with a line after it.
// Risk: such a hook reads as one that loses the failing, or one without -e as
// one that keeps it.
func TestAHooksFirstLineEndsItAtTheFirstFailure(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{"sh-e": true, "sh": false} {
		first := hookStart(t, name)
		got, why, _ := project.HookRuns(first+"\ntask pre-push\necho done\n", "task pre-push", project.HookWrappers{})
		if got != want {
			t.Errorf("%q: runs %v (%s), want %v", first, got, why, want)
		}
	}
}

// hookStart is the first line of a hook that testdata/hook-first-lines.txt
// states for name, where a line is a name, a space and the first line.
func hookStart(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "hook-first-lines.txt")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if first, ok := strings.CutPrefix(line, name+" "); ok {
			return first
		}
	}
	t.Fatalf("testdata/hook-first-lines.txt states no %s", name)
	return ""
}
