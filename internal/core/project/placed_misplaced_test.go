package project_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestMisplacedIsBelowPresetsAndInNoToolsFolder. Risk: a file at the project's
// root that gragas placed is said to be in the wrong place, or one below
// .gragas/presets/ is not.
func TestMisplacedIsBelowPresetsAndInNoToolsFolder(t *testing.T) {
	t.Parallel()
	for at, want := range map[string]bool{
		".gragas/presets/x.sh":             true,
		".gragas/presets/eslint/.Git/x.sh": true,
		".gragas/presets/eslint/x.sh":      false,
		"eslint.config.mjs":                false,
		".gragas/hooks/pre-commit":         false,
	} {
		if got := project.Misplaced(at); got != want {
			t.Errorf("Misplaced(%q) = %t, want %t", at, got, want)
		}
	}
}
