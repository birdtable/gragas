package internal

import (
	"slices"
	"strings"
	"testing"
)

// pseudoStep is the tidy member's last command: the hold on pseudo-versions
// (cmd/gragas-dev/pseudo.go, supply.health.2).
const pseudoStep = "      - cmd: \"{{.GATE}} pseudo-versions\"\n"

// pseudoWiringProblems holds of the text of tidy and commit-checks that the
// commit tier runs the hold: commit-checks calls tidy, and tidy runs the hold
// after go mod tidy's diff of the three modules, which keeps the // indirect marks
// the hold leaves out the ones go writes.
func pseudoWiringProblems(tidy, checks string) []string {
	var bad []string
	if !slices.Contains(callsIn(checks), "tidy") {
		bad = append(bad, "commit-checks does not call tidy")
	}
	at := strings.Index(tidy, pseudoStep)
	if at < 0 {
		return append(bad, "tidy does not run gragas-dev pseudo-versions")
	}
	for _, diff := range []string{"      - cmd: go mod tidy -diff\n", "      - cmd: cd tools && go mod tidy -diff\n", "      - cmd: cd store && go mod tidy -diff\n"} {
		if i := strings.Index(tidy, diff); i < 0 || i > at {
			bad = append(bad, "tidy does not run "+strings.TrimSpace(strings.TrimPrefix(diff, "      - cmd:"))+" ahead of the hold")
		}
	}
	return bad
}

// TestTheCommitHoldsEachModuleToATagOnItsDirectRequires: the commit tier's
// tidy member ends on gragas-dev pseudo-versions, after go mod tidy's diff.
// Planted: the step dropped, and the step moved ahead of a diff, are red.
func TestTheCommitHoldsEachModuleToATagOnItsDirectRequires(t *testing.T) {
	t.Parallel()
	tidy, checks := taskSection(t, "tidy"), taskSection(t, "commit-checks")
	if bad := pseudoWiringProblems(tidy, checks); len(bad) != 0 {
		t.Errorf("the commit's hold on pseudo-versions: %v", bad)
	}
	dropped := strings.Replace(tidy, pseudoStep+"        timeout: 1m\n", "", 1)
	if dropped == tidy || len(pseudoWiringProblems(dropped, checks)) == 0 {
		t.Error("tidy with the hold dropped is not red")
	}
	first := strings.Replace(dropped, "    cmds:\n", "    cmds:\n"+pseudoStep+"        timeout: 1m\n", 1)
	if len(pseudoWiringProblems(first, checks)) == 0 {
		t.Error("the hold ahead of go mod tidy's diff is not red")
	}
	noStore := strings.Replace(tidy, "      - cmd: cd store && go mod tidy -diff\n        timeout: 2m\n", "", 1)
	if noStore == tidy || len(pseudoWiringProblems(noStore, checks)) == 0 {
		t.Error("tidy without the store module's diff is not red")
	}
	noTidy := strings.Replace(checks, "      - task: tidy\n", "", 1)
	if len(pseudoWiringProblems(tidy, noTidy)) == 0 {
		t.Error("commit-checks without tidy is not red")
	}
}
