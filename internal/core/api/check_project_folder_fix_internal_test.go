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

// TestTheFixOfAMissingConfigSaysWhatToAdd: the finding of a config that is not
// there is mended by adding the file. Risk: a fix that says to take paths out
// of a file that is not there. Planted: the fix of several rules off.
func TestTheFixOfAMissingConfigSaysWhatToAdd(t *testing.T) {
	t.Parallel()
	got := toolFix(audit.KindEntries, audit.Finding{Rule: "go.a.1", Tool: "t", File: "t.yml", Missing: "there is no t.yml: check looks for t.yml at the root of the repository, so 1 rule is not set: go.a.1 (a)"})
	if !strings.HasPrefix(got, "add t.yml there with the setting of each key the finding names") {
		t.Errorf("the fix = %q", got)
	}
}
