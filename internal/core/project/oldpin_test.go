package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAYAMLPinFillsTheInitLine: the refusal of a YAML pin takes the old
// form's files out and fills the init line from the pin, naming what init has
// no flag for; a pin that gives no whole line makes none, and says no value of
// it. Risk: a project moved on by a pasted pin with no lock, which cannot
// upgrade, or a source's secret shown on the screen.
func TestAYAMLPinFillsTheInitLine(t *testing.T) {
	t.Parallel()
	hash := "t2:" + strings.Repeat("a", 64)
	release := "rulebook: fixture-base\nsource: https://example.com/rules.git\nversion: 1.0.0\ncontent_hash: " + hash + "\nparts: [base, go]\nformat: 3\n"
	line := []string{"gragas", "init", "--kind", "project", "--rulebook", "fixture-base", "--from", "https://example.com/rules.git", "--version", "1.0.0", "--content-hash", hash, "--parts", "base,go"}
	const (
		again = "take it out, and lock.yaml and state.yaml beside it, then set the project up again with gragas init --kind project in the repository's root"
		key   = "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	)
	for _, row := range []struct {
		name, pin string
		init      []string
		says      string
	}{
		{"a release", release, line, again},
		{"with kinds", release + "kinds: [cli, library]\n", append(slices.Clone(line), "--kinds", "cli,library"), again},
		{"with a key", release + "key: " + key + "\n", line, again + "; init has no flag for key, which the line does not carry"},
		{"a folder of the repository", "rulebook: fixture-base\nsource: rulebook\nparts: [base]\nformat: 1\n", nil, "it names no version"},
		{"a secret in the source", strings.Replace(release, "https://", "https://user:hunter2@", 1), nil, "no line is filled from this file"},
		{"a part that is no string", strings.Replace(release, "[base, go]", "[base, 7]", 1), nil, "no line is filled from this file"},
		{"not a mapping", "- hunter2\n", nil, "no line is filled from this file"},
		{"not YAML", "parts: [\n", nil, "no line is filled from this file"},
	} {
		w := porttest.NewWorld(t)
		w.Seed(repoDir, git(map[string]string{".gragas/pin.yaml": row.pin, "src/a.go": "package a\n"}))
		_, err := project.Load(t.Context(), w.Ports().Tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
		var old *project.OldPin
		var pe *project.PinError
		if !errors.As(err, &old) || !errors.As(err, &pe) {
			t.Errorf("%s: Load = %v, want the YAML pin refused", row.name, err)
			continue
		}
		if !slices.Equal(old.Init, row.init) {
			t.Errorf("%s: the init line is %q, want %q", row.name, old.Init, row.init)
		}
		if !strings.Contains(err.Error(), row.says) || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%s: Load = %q, want it to say %q and no value", row.name, err, row.says)
		}
	}
}
