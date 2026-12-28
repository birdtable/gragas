package coreapi_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestThePrintedFormatRowIsRedOnAnUnformattedFile: the row is run as it is
// printed, in a folder with no config of any tool.
//
// Risk: a pasted row that formats by nothing and stays green.
func TestThePrintedFormatRowIsRedOnAnUnformattedFile(t *testing.T) {
	t.Parallel()
	entries := coreapi.TierEntries(coreapi.LoadTiers(embedded(t).Ports().Assets), "pre-commit format")
	if len(entries) != 1 {
		t.Fatalf("want one entry: %q", entries)
	}
	for name, c := range map[string]struct {
		source string
		red    bool
	}{
		"formatted":   {"package a\n\nfunc a() {}\n", false},
		"unformatted": {"package a\nfunc   a( ){ }\n", true},
		"no parse":    {"package a\nfunc {\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(c.source), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "sh", "-c", entries[0][len("- "):]) //nolint:gosec // the row the embedded table prints, run as a user would run it
			cmd.Dir = dir
			if err := cmd.Run(); (err != nil) != c.red {
				t.Errorf("%s: %v, want red %t", entries[0], err, c.red)
			}
		})
	}
}
