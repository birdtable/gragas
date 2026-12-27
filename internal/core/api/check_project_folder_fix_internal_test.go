package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestTheFixOfSeveralRulesOffNamesNoKey: the one finding of an ignored folder
// is mended by taking the paths out, not by setting a key.
// Risk: a fix that says to set one rule's key. Planted: the fix of one setting.
func TestTheFixOfSeveralRulesOffNamesNoKey(t *testing.T) {
	t.Parallel()
	got := toolFix(audit.KindEntries, audit.Finding{Rule: "go.a.1", Tool: "t", File: "t.yml"})
	if !strings.HasPrefix(got, "take those paths out of what t is told to ignore or turn off in t.yml") {
		t.Errorf("the fix = %q", got)
	}
}

// TestAFindingOfNoKeyPrintsNoEmptyPlaceForIt: the one finding of several
// rules is printed with its tool alone. Risk: "(t )". Planted: the two words
// joined untrimmed.
func TestAFindingOfNoKeyPrintsNoEmptyPlaceForIt(t *testing.T) {
	t.Parallel()
	got := ConfigFinding{Rule: "go.a.1", Tool: "t", File: "t.yml", Missing: "m"}.String()
	if got != "t.yml: go.a.1 (t): m" {
		t.Errorf("the finding = %q", got)
	}
}
