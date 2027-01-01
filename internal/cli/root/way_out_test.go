package root

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestTheLineForARuleWithNoWayOutParses: the line a refused count prints is
// one the command takes, once each <word> is filled in. Risk: a flag renamed
// in the command and not in the line.
func TestTheLineForARuleWithNoWayOutParses(t *testing.T) {
	t.Parallel()
	line := strings.NewReplacer("<report>", "report.json", "<who>", "ana", "<owner/repo#N>", "acme/app#1", "<day or stage>", "v1").Replace(coreapi.WayOutCommand)
	c, rest, err := (&session{rec: &recorder{}}).newRoot(t.Context()).Find(strings.Fields(line)[1:])
	if err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	if err := c.ParseFlags(rest); err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	if err := c.ValidateArgs(c.Flags().Args()); err != nil {
		t.Errorf("%q: %v", line, err)
	}
	if err := c.ValidateFlagGroups(); err != nil {
		t.Errorf("%q: %v", line, err)
	}
}
