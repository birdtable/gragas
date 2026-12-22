package internal

import (
	"os/exec"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestTheHomePathPlantsAreRed runs gate/home-paths-plants.sh: every form of a
// home path with an account name is red in gate/home-paths.sh, also when a later
// commit takes it out again, and a listed name is green.
func TestTheHomePathPlantsAreRed(t *testing.T) {
	t.Parallel()
	// The scripts and the list are read here so Go's test cache keys on them.
	for _, name := range []string{"gate/home-paths.sh", "gate/home-paths-plants.sh", "gate/public-text/patterns.json"} {
		read(t, name)
	}
	cmd := exec.CommandContext(t.Context(), "sh", "gate/home-paths-plants.sh")
	cmd.Dir = ".."
	cmd.Env = configtest.Inherited()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("gate/home-paths-plants.sh: %v\n%s", err, out)
	}
}
