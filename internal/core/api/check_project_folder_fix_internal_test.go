package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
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
// there is mended by adding what its kind of source reads, and it is known so
// with a folder's name put on its file. Risk: a fix that says to set a key
// where a task or a rule file is wanted. Planted: one sentence for all.
func TestTheFixOfAMissingConfigSaysWhatToAdd(t *testing.T) {
	t.Parallel()
	waive := ", or add to the exemptions list of " + project.ExemptionsFile + " (create it as {\"exemptions\": [<the row>]} if the project has none) the row " +
		exemptionRow("go.a.1", "") + ", and one like it for each other rule the project does not take"
	f := audit.Finding{Rule: "go.a.1", Tool: "t", File: "svc/t.yml", Missing: "there is no t.yml: check looks for t.yml"}
	for kind, add := range map[string]string{
		audit.KindEntries:   "add svc/t.yml with the setting of each key the finding names",
		audit.KindTaskNames: "add svc/t.yml with each task the finding names",
		kindRuleFiles:       "add svc/t.yml whose ruleDirs names a folder, and in that folder the rulebook's rule file of each id the finding names",
	} {
		if got := toolFix(kind, f); got != add+waive {
			t.Errorf("%s: the fix = %q", kind, got)
		}
	}
}
