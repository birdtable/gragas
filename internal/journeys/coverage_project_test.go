package journeys

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestCoverageInAProjectListsTheReleasesRulesAndTheToolsThatHoldThem: in a
// project that pins a book, coverage ends done, lists the rule of the pinned
// part and the entry that holds it as the table of a rulebook does, and under
// --json gives the document of kind coverage with the same rule and entry.
// rules_held counts the rules whose standing is enforced or reviewed, which
// no proof grid gives yet (a rulebook's coverage says the same of a rung 0
// binding), so it is 0 while the entry is listed.
// Risk: a project that is refused as no rulebook, a listing whose rule has no
// entry, or a document of another kind than a rulebook's.
func TestCoverageInAProjectListsTheReleasesRulesAndTheToolsThatHoldThem(t *testing.T) {
	t.Parallel()
	env, _ := folders(t)
	dir := projectRepo(t, "gate")
	r := run(t, dir, env, "coverage")
	if r.code != 0 {
		t.Fatalf("exit %d, want 0\n%s%s", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{"Rules to entries", "go.errors.1", "gate", "Entries to rules"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the listing lacks %q\n%s", want, r.stdout)
		}
	}
	j := run(t, dir, env, "coverage", "--json")
	var doc struct {
		Command   string
		Word      string
		RulesHeld int `json:"rules_held"`
		Rules     []struct {
			Rule    string
			Entries []string
		}
	}
	if err := json.Unmarshal([]byte(j.stdout), &doc); err != nil {
		t.Fatalf("the document does not read: %v\n%s", err, j.stdout)
	}
	if j.code != 0 || doc.Command != "coverage" || doc.Word != "done" || doc.RulesHeld != 0 || len(doc.Rules) != 1 || doc.Rules[0].Rule != "go.errors.1" || len(doc.Rules[0].Entries) != 1 {
		t.Errorf("exit %d, document %+v\n%s", j.code, doc, j.stdout)
	}
}
