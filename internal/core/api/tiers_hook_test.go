package coreapi_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestThePrePushHookIsHeldOnlyWhereItRunsTheTier: the hook is held where its
// shell runs the pre-push task so that the task's failing fails the hook. The
// words anywhere in the file are no call.
func TestThePrePushHookIsHeldOnlyWhereItRunsTheTier(t *testing.T) {
	t.Parallel()
	taskfile, err := os.ReadFile(filepath.Join("testdata", "tiers", "clean", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := os.ReadFile(filepath.Join("..", "..", "..", "hooks", "pre-push"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		hook string
		held bool
	}{
		{"exec hatch hook pre-push --isolated --timeout=5m --keep A,B \"$@\" -- task pre-push\n", true},
		{"exec hatch hook pre-push \"--remote=$1\" --url=\"$2\" --keep 'A,B' -- task pre-push\n", true},
		{string(own), true},
		{"exec task pre-push\n", true},
		{"exec .tools/bin/task pre-push\n", true},
		{"exec env GOWORK=off hatch hook pre-push --tools .tools -- .tools/bin/task pre-push\n", true},
		{"exec go tool \"-modfile=tools.mod\" task pre-push\n", true},
		{"exec go tool task pre-push\n", true},
		{"exec task pre-push &\n", false},
		{"exec go tool -modfile=tools.mod task pre-push &\n", false},
		{"exec go run task pre-push\n", false},
		{"# task pre-push\n", false},
		{"set -e\nrun() {\nexec task pre-push\n}\n", false},
		{"set -e\nrun() {\ntask pre-push\n}\n", false},
		{"set -e\n(\ntask pre-push\n) || true\n", false},
		{"if false; then\nexec task pre-push\nfi\n", false},
		{"cat <<EOF\nexec task pre-push\nEOF\n", false},
		{"task pre-push || true\n", false},
		{"echo task pre-push\n", false},
		{"exit 0\ntask pre-push\n", false},
		{"exec true\ntask pre-push\n", false},
		{"exec echo -- task pre-push\n", false},
		{"exec env echo hatch hook pre-push -- task pre-push\n", false},
	} {
		got := tiersOfFiles(t, map[string]string{"Taskfile.yml": string(taskfile), "hooks/pre-push": "#!sh\n" + c.hook})
		found := slices.ContainsFunc(got, func(l string) bool { return strings.HasPrefix(l, "hooks/pre-push:") })
		if found == c.held {
			t.Errorf("the hook %q: held %v, want %v; findings %v", c.hook, !found, c.held, got)
		}
	}
	// a word of the wrapper that gragas does not know is not held, and is named
	for _, c := range []struct{ words, named string }{
		{"--dry-run", "--dry-run"},
		{"--allow-failure", "--allow-failure"},
		{"--isolated=false", "--isolated=false"},
		{"$EXTRA", "$EXTRA"},
		// a value outside quotes may bring in words nobody sees
		{"--keep $EXTRA", "$EXTRA"},
		{"--keep=$EXTRA", "--keep=$EXTRA"},
		{"--sources hooks/*", "hooks/*"},
	} {
		hook := "#!sh\nexec hatch hook pre-push " + c.words + " -- task pre-push\n"
		got := tiersOfFiles(t, map[string]string{"Taskfile.yml": string(taskfile), "hooks/pre-push": hook})
		if !slices.ContainsFunc(got, func(l string) bool { return strings.Contains(l, strconv.Quote(c.named)+" of the wrapper") }) {
			t.Errorf("the hook %q: want a finding that names %q; findings %v", hook, c.named, got)
		}
	}
}
